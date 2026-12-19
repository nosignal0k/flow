package service_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/service"
)

func TestM3SessionMessagesConcurrentAnyRaceRecallAndAgentRateLimit(t *testing.T) {
	ctx := context.Background()
	f := setupM2Fixture(t, "Asia/Shanghai", time.Date(2026, 12, 19, 2, 0, 0, 0, time.UTC))
	meta := service.RequestMeta{IPAddress: "127.0.0.1"}

	// Create task: Alice (Creator), Bob (Owner), Carol (Observer), Agent (not yet on card, but in project!)
	bobID := f.bobP.Account.ID
	detail, err := f.svc.CreateTask(ctx, f.aliceP, service.CreateTaskInput{
		ProjectID:      f.project.ID,
		Title:          "M3 Race & Chat Task",
		Priority:       "P1",
		OwnerID:        &bobID,
		ObserverIDs:    []uuid.UUID{f.carolP.Account.ID},
		PlannedDueDate: model.MustParseDate("2026-12-25"),
		Goal:           "Verify chat, any-mode race, recall, and agent rate limit",
	}, meta)
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	taskID := detail.Summary.Bundle.Task.ID

	// 1. Link protocol validation: reject javascript: & data:, allow https:// & mailto:
	_, err = f.svc.SendSessionMessage(ctx, f.aliceP, taskID, service.SendMessageInput{
		Content: "Bad link",
		Links:   []string{"javascript:alert(1)"},
	})
	assertAppErrCode(t, err, http.StatusUnprocessableEntity, service.CodeValidationError)

	// Observer cannot post messages -> 403
	_, err = f.svc.SendSessionMessage(ctx, f.carolP, taskID, service.SendMessageInput{Content: "Observer msg"})
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)

	// 2. Creator @-mentions Carol (Observer -> auto-promoted to Participant!) and Agent (project member -> auto-added!)
	//    with reply_mode = "any"
	qMsg, err := f.svc.SendSessionMessage(ctx, f.aliceP, taskID, service.SendMessageInput{
		Content:    "Who can verify the deployment?",
		Links:      []string{"https://example.com/deploy", "mailto:ops@example.com"},
		MentionIDs: []uuid.UUID{f.carolP.Account.ID, f.agentP.Account.ID},
		ReplyMode:  "any",
	})
	if err != nil {
		t.Fatalf("SendSessionMessage any-mode: %v", err)
	}
	if qMsg.Message.Kind != model.MessageKindQuestion || qMsg.Message.ReplyMode != model.ReplyModeAny || !qMsg.RecallableBySender {
		t.Fatalf("unexpected question message: %+v", qMsg)
	}

	// Verify Carol and Agent both received pending reply Inbox items
	carolInbox, err := f.svc.ListInbox(ctx, f.carolP, "ddl", nil, nil)
	if err != nil || carolInbox.TotalPending != 1 {
		t.Fatalf("expected 1 pending item for Carol, got %+v err=%v", carolInbox, err)
	}
	agentInbox, err := f.svc.ListInbox(ctx, f.agentP, "ddl", nil, nil)
	if err != nil || agentInbox.TotalPending != 1 {
		t.Fatalf("expected 1 pending item for Agent, got %+v err=%v", agentInbox, err)
	}
	carolItemID := carolInbox.Sessions[0].Items[0].Item.ID
	agentItemID := agentInbox.Sessions[0].Items[0].Item.ID

	// 3. CONCURRENT RACE TEST: Carol and Agent reply simultaneously to the SAME any-mode question!
	var wg sync.WaitGroup
	results := make([]service.ReplyInboxItemResult, 2)
	errs := make([]error, 2)
	startGate := make(chan struct{})

	wg.Add(2)
	go func() {
		defer wg.Done()
		<-startGate
		results[0], errs[0] = f.svc.ReplyInboxItem(ctx, f.carolP, carolItemID, "Carol verified it", nil)
	}()
	go func() {
		defer wg.Done()
		<-startGate
		results[1], errs[1] = f.svc.ReplyInboxItem(ctx, f.agentP, agentItemID, "Agent verified it", nil)
	}()
	close(startGate)
	wg.Wait()

	if errs[0] != nil || errs[1] != nil {
		t.Fatalf("neither concurrent reply should fail! errs=%v", errs)
	}
	winners, downgraded := 0, 0
	for _, r := range results {
		if r.DowngradedFromRace {
			downgraded++
			if r.Message.Message.Kind != model.MessageKindArchivedLateReply || r.ResolvedByName == nil || *r.ResolvedByName == "" {
				t.Fatalf("expected archived_late_reply with winner name, got %+v", r)
			}
		} else {
			winners++
			if r.Message.Message.Kind != model.MessageKindReply {
				t.Fatalf("expected reply kind for winner, got %+v", r)
			}
		}
	}
	if winners != 1 || downgraded != 1 {
		t.Fatalf("expected exactly 1 winner and 1 graceful downgrade, got winners=%d downgraded=%d", winners, downgraded)
	}

	// Winner retrying/double-submitting their already-completed item MUST return 409 INBOX_ITEM_CLOSED (never duplicate archived_late_reply!)
	winnerPrincipal := f.carolP
	winnerItemID := carolItemID
	if results[0].DowngradedFromRace {
		winnerPrincipal = f.agentP
		winnerItemID = agentItemID
	}
	_, err = f.svc.ReplyInboxItem(ctx, winnerPrincipal, winnerItemID, "Duplicate retry", nil)
	assertAppErrCode(t, err, http.StatusConflict, service.CodeInboxItemClosed)

	// Alice (question sender) cannot recall qMsg anymore because it was already answered -> 409 RECALL_BLOCKED!
	_, err = f.svc.RecallSessionMessage(ctx, f.aliceP, qMsg.Message.ID)
	assertAppErrCode(t, err, http.StatusConflict, service.CodeRecallBlocked)

	// Alice received 1 acknowledge item for the winning reply -> acknowledge clears it
	aliceInbox, err := f.svc.ListInbox(ctx, f.aliceP, "ddl", nil, nil)
	if err != nil || aliceInbox.TotalPending != 1 || aliceInbox.Sessions[0].Items[0].Item.ActionType != model.InboxActionAcknowledge {
		t.Fatalf("expected 1 acknowledge item for Alice, got %+v err=%v", aliceInbox, err)
	}
	if _, err := f.svc.AcknowledgeInboxItem(ctx, f.aliceP, aliceInbox.Sessions[0].Items[0].Item.ID); err != nil {
		t.Fatalf("AcknowledgeInboxItem: %v", err)
	}

	// 4. Soft-recall on plain message & unhandled @ question
	plainMsg, err := f.svc.SendSessionMessage(ctx, f.aliceP, taskID, service.SendMessageInput{
		Content: "Secret draft note",
		Links:   []string{"https://example.com/secret"},
	})
	if err != nil {
		t.Fatalf("SendSessionMessage plain: %v", err)
	}
	recalledPlain, err := f.svc.RecallSessionMessage(ctx, f.aliceP, plainMsg.Message.ID)
	if err != nil || recalledPlain.Message.RecalledAt == nil {
		t.Fatalf("RecallSessionMessage plain failed: %+v err=%v", recalledPlain, err)
	}
	// DB retains original content permanently (audit invariant!)
	if recalledPlain.Message.Content != "Secret draft note" {
		t.Fatalf("expected underlying model to keep DB content, got %q", recalledPlain.Message.Content)
	}

	unhandledQ, err := f.svc.SendSessionMessage(ctx, f.aliceP, taskID, service.SendMessageInput{
		Content:    "Nevermind question",
		MentionIDs: []uuid.UUID{f.bobP.Account.ID},
	})
	if err != nil {
		t.Fatalf("SendSessionMessage unhandledQ: %v", err)
	}
	bobInBeforeRecall, _ := f.svc.ListInbox(ctx, f.bobP, "ddl", nil, nil)
	var recalledTargetItemID uuid.UUID
	for _, s := range bobInBeforeRecall.Sessions {
		for _, it := range s.Items {
			if it.Item.MessageID == unhandledQ.Message.ID {
				recalledTargetItemID = it.Item.ID
			}
		}
	}
	if _, err := f.svc.RecallSessionMessage(ctx, f.aliceP, unhandledQ.Message.ID); err != nil {
		t.Fatalf("expected unhandled @ question to recall cleanly: %v", err)
	}
	if recalledTargetItemID != uuid.Nil {
		_, err = f.svc.ReplyInboxItem(ctx, f.bobP, recalledTargetItemID, "Reply after recall", nil)
		assertAppErrCode(t, err, http.StatusConflict, service.CodeInboxItemClosed)
	}

	// 5. Agent-to-Agent @ loop rate limit
	f.svc.SetAgentMentionLimit(2, time.Minute)
	for i := 0; i < 2; i++ {
		if _, err := f.svc.SendSessionMessage(ctx, f.agentP, taskID, service.SendMessageInput{
			Content:    "Ping",
			MentionIDs: []uuid.UUID{f.bobP.Account.ID},
		}); err != nil {
			t.Fatalf("agent mention %d expected ok, got %v", i+1, err)
		}
	}
	_, err = f.svc.SendSessionMessage(ctx, f.agentP, taskID, service.SendMessageInput{
		Content:    "Ping loop 3",
		MentionIDs: []uuid.UUID{f.bobP.Account.ID},
	})
	assertAppErrCode(t, err, http.StatusTooManyRequests, service.CodeAgentMentionRateLimited)
	// Plain non-@ message from Agent is NOT blocked by @ loop limiter
	if _, err := f.svc.SendSessionMessage(ctx, f.agentP, taskID, service.SendMessageInput{Content: "Status update"}); err != nil {
		t.Fatalf("agent plain message should not be blocked by @ mention limiter: %v", err)
	}
}

func TestM3ReviewHandoverOffboardingSuccessionAndInboxSort(t *testing.T) {
	ctx := context.Background()
	f := setupM2Fixture(t, "Asia/Shanghai", time.Date(2026, 12, 19, 2, 0, 0, 0, time.UTC))
	meta := service.RequestMeta{IPAddress: "127.0.0.1"}

	// --- Review & Handover ---
	bobID := f.bobP.Account.ID
	d1, err := f.svc.CreateTask(ctx, f.aliceP, service.CreateTaskInput{
		ProjectID:      f.project.ID,
		Title:          "Review & Handover Card",
		Priority:       "P2",
		OwnerID:        &bobID,
		ParticipantIDs: []uuid.UUID{f.carolP.Account.ID},
		PlannedDueDate: model.MustParseDate("2026-12-22"),
		Goal:           "Complete M3",
	}, meta)
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	t1ID := d1.Summary.Bundle.Task.ID

	// Request review fails without acceptance_criteria -> 422
	_, err = f.svc.RequestReview(ctx, f.bobP, t1ID, "Done!", nil)
	assertAppErrCode(t, err, http.StatusUnprocessableEntity, service.CodeValidationError)

	// Alice sets acceptance_criteria -> Bob requests review -> Alice rejects -> Bob re-requests -> Alice approves
	ac := "All M3 tests pass"
	if _, err := f.svc.UpdateTask(ctx, f.aliceP, t1ID, service.UpdateTaskInput{AcceptanceCriteria: &ac}); err != nil {
		t.Fatalf("set AC: %v", err)
	}
	rev, err := f.svc.RequestReview(ctx, f.bobP, t1ID, "Ready for review", []string{"https://example.com/pr/1"})
	if err != nil || rev.Summary.Bundle.Task.Status != model.TaskStatusPendingReview {
		t.Fatalf("RequestReview failed: %+v err=%v", rev, err)
	}
	// Reject requires reason
	_, err = f.svc.RejectReviewByTask(ctx, f.aliceP, t1ID, "   ")
	assertAppErrCode(t, err, http.StatusUnprocessableEntity, service.CodeValidationError)

	rej, err := f.svc.RejectReviewByTask(ctx, f.aliceP, t1ID, "Add handover test")
	if err != nil || rej.Summary.Bundle.Task.Status != model.TaskStatusInProgress {
		t.Fatalf("RejectReview failed: %+v err=%v", rej, err)
	}

	// Owner Handover: Bob (Owner) -> Carol (Participant); duplicate pending handover -> 409 HANDOVER_PENDING
	if _, err := f.svc.RequestHandover(ctx, f.bobP, t1ID, f.carolP.Account.ID, "Please take over"); err != nil {
		t.Fatalf("RequestHandover: %v", err)
	}
	_, err = f.svc.RequestHandover(ctx, f.bobP, t1ID, f.carolP.Account.ID, "Duplicate")
	assertAppErrCode(t, err, http.StatusConflict, service.CodeHandoverPending)

	carolIn, _ := f.svc.ListInbox(ctx, f.carolP, "ddl", nil, nil)
	handoverItemID := carolIn.Sessions[0].Items[0].Item.ID
	accepted, err := f.svc.AcceptHandoverByItem(ctx, f.carolP, handoverItemID)
	if err != nil || accepted.Summary.Bundle.Task.OwnerID != f.carolP.Account.ID {
		t.Fatalf("AcceptHandover failed: %+v err=%v", accepted, err)
	}

	// Carol (new Owner) requests review -> Alice approves -> completed!
	if _, err := f.svc.RequestReview(ctx, f.carolP, t1ID, "Handover test added", nil); err != nil {
		t.Fatalf("Carol RequestReview: %v", err)
	}
	approved, err := f.svc.ApproveReviewByTask(ctx, f.aliceP, t1ID, "LGTM")
	if err != nil || approved.Summary.Bundle.Task.Status != model.TaskStatusCompleted {
		t.Fatalf("ApproveReview failed: %+v err=%v", approved, err)
	}

	// --- Dual Sort (ddl vs priority) ---
	// Create 2 tasks assigning Alice as owner: Task A (P3, due Dec 20) and Task B (P0, due Dec 28)
	aliceID := f.aliceP.Account.ID
	tA, _ := f.svc.CreateTask(ctx, f.bobP, service.CreateTaskInput{
		ProjectID: f.project.ID, Title: "Soon Low Prio", Priority: "P3", OwnerID: &aliceID,
		PlannedDueDate: model.MustParseDate("2026-12-20"), Goal: "A",
	}, meta)
	tB, _ := f.svc.CreateTask(ctx, f.bobP, service.CreateTaskInput{
		ProjectID: f.project.ID, Title: "Later Critical", Priority: "P0", OwnerID: &aliceID,
		PlannedDueDate: model.MustParseDate("2026-12-28"), Goal: "B",
	}, meta)

	ddlIn, err := f.svc.ListInbox(ctx, f.aliceP, "ddl", nil, nil)
	if err != nil || len(ddlIn.Sessions) < 2 || ddlIn.Sessions[0].Task.Bundle.Task.ID != tA.Summary.Bundle.Task.ID {
		t.Fatalf("ddl sort expected Soon Low Prio first, got %+v err=%v", ddlIn, err)
	}
	prioIn, err := f.svc.ListInbox(ctx, f.aliceP, "priority", nil, nil)
	if err != nil || len(prioIn.Sessions) < 2 || prioIn.Sessions[0].Task.Bundle.Task.ID != tB.Summary.Bundle.Task.ID {
		t.Fatalf("priority sort expected Later Critical first, got %+v err=%v", prioIn, err)
	}

	// --- ALL 4 Offboarding Automatic Succession Cases ---
	// Create 4 fresh tasks before offboarding Bob (not project admin — Alice is Project Admin):
	// Case 1: Bob = Creator, Carol = Owner -> Bob leaves -> Carol auto-inherits Creator!
	carolID := f.carolP.Account.ID
	c1, _ := f.svc.CreateTask(ctx, f.bobP, service.CreateTaskInput{
		ProjectID: f.project.ID, Title: "Case 1 Creator Leaves", OwnerID: &carolID,
		PlannedDueDate: model.MustParseDate("2026-12-26"), Goal: "C1",
	}, meta)
	// Case 2: Carol = Creator, Bob = Owner -> Bob leaves -> Carol auto-inherits Owner!
	c2, _ := f.svc.CreateTask(ctx, f.carolP, service.CreateTaskInput{
		ProjectID: f.project.ID, Title: "Case 2 Owner Leaves", OwnerID: &bobID,
		PlannedDueDate: model.MustParseDate("2026-12-26"), Goal: "C2",
	}, meta)
	// Case 3: Bob = Self-Assigned Creator+Owner -> Bob leaves -> Project Admin (Alice) inherits BOTH!
	c3, _ := f.svc.CreateTask(ctx, f.bobP, service.CreateTaskInput{
		ProjectID: f.project.ID, Title: "Case 3 Self-Assigned Leaves", OwnerID: &bobID,
		PlannedDueDate: model.MustParseDate("2026-12-26"), Goal: "C3",
	}, meta)
	// Case 4: Alice = Creator+Owner, Bob = Participant who posted a message -> Bob leaves -> access revoked, message kept with frozen snapshot!
	c4, _ := f.svc.CreateTask(ctx, f.aliceP, service.CreateTaskInput{
		ProjectID: f.project.ID, Title: "Case 4 Participant Leaves", ParticipantIDs: []uuid.UUID{bobID},
		PlannedDueDate: model.MustParseDate("2026-12-26"), Goal: "C4",
	}, meta)
	if _, err := f.svc.SendSessionMessage(ctx, f.bobP, c4.Summary.Bundle.Task.ID, service.SendMessageInput{Content: "Bob historical note"}); err != nil {
		t.Fatalf("Bob historical note: %v", err)
	}

	// Attach recording SSE publisher before removing Bob from project to verify task.access_revoked & task.updated emissions!
	type pubRecord struct {
		recipients []uuid.UUID
		eventType  string
		payload    map[string]any
	}
	var pubMu sync.Mutex
	var published []pubRecord
	f.svc.SetEventPublisher(pubFunc(func(ids []uuid.UUID, ev string, payload map[string]any) {
		pubMu.Lock()
		defer pubMu.Unlock()
		published = append(published, pubRecord{recipients: ids, eventType: ev, payload: payload})
	}))

	// Remove Bob from project -> triggers atomic offboarding succession on all 4 tasks!
	if err := f.svc.RemoveProjectMember(ctx, f.aliceP, f.project.ID, bobID, meta); err != nil {
		t.Fatalf("RemoveProjectMember bob: %v", err)
	}

	// Verify SSE offboarding events: Bob received task.access_revoked for c4, and Alice received task.updated for c3!
	gotRevokedC4 := false
	gotUpdatedC3 := false
	for _, rec := range published {
		if rec.eventType == "task.access_revoked" && rec.payload["task_id"] == c4.Summary.Bundle.Task.ID.String() {
			for _, id := range rec.recipients {
				if id == bobID {
					gotRevokedC4 = true
				}
			}
		}
		if rec.eventType == "task.updated" && rec.payload["task_id"] == c3.Summary.Bundle.Task.ID.String() {
			for _, id := range rec.recipients {
				if id == aliceID {
					gotUpdatedC3 = true
				}
			}
		}
	}
	if !gotRevokedC4 || !gotUpdatedC3 {
		t.Fatalf("missing offboarding SSE events: revokedC4=%v updatedC3=%v", gotRevokedC4, gotUpdatedC3)
	}

	// Verify Case 1: Carol is now Creator & Owner
	c1After, err := f.svc.GetTaskDetail(ctx, f.carolP, c1.Summary.Bundle.Task.ID)
	if err != nil || c1After.Summary.Bundle.Task.CreatorID != carolID || c1After.Summary.Bundle.Task.OwnerID != carolID {
		t.Fatalf("Case 1 failed: creator=%s owner=%s err=%v", c1After.Summary.Bundle.Task.CreatorID, c1After.Summary.Bundle.Task.OwnerID, err)
	}
	// Verify Case 2: Carol is now Creator & Owner
	c2After, err := f.svc.GetTaskDetail(ctx, f.carolP, c2.Summary.Bundle.Task.ID)
	if err != nil || c2After.Summary.Bundle.Task.CreatorID != carolID || c2After.Summary.Bundle.Task.OwnerID != carolID {
		t.Fatalf("Case 2 failed: creator=%s owner=%s err=%v", c2After.Summary.Bundle.Task.CreatorID, c2After.Summary.Bundle.Task.OwnerID, err)
	}
	// Verify Case 3: Project Admin (Alice) inherited BOTH Creator & Owner!
	c3After, err := f.svc.GetTaskDetail(ctx, f.aliceP, c3.Summary.Bundle.Task.ID)
	if err != nil || c3After.Summary.Bundle.Task.CreatorID != aliceID || c3After.Summary.Bundle.Task.OwnerID != aliceID || c3After.Summary.ViewerRole != "owner" || !c3After.Summary.DualBadge {
		t.Fatalf("Case 3 failed: creator=%s owner=%s role=%s dual=%v err=%v",
			c3After.Summary.Bundle.Task.CreatorID, c3After.Summary.Bundle.Task.OwnerID, c3After.Summary.ViewerRole, c3After.Summary.DualBadge, err)
	}
	// Verify Case 4: Bob immediately gets 404, historical message preserved with frozen snapshot "Bob" + "participant"
	_, err = f.svc.GetTaskDetail(ctx, f.bobP, c4.Summary.Bundle.Task.ID)
	assertAppErrCode(t, err, http.StatusNotFound, service.CodeNotFound)
	c4Msgs, _ := f.svc.ListTaskMessages(ctx, f.aliceP, c4.Summary.Bundle.Task.ID, 0, 50)
	foundBobHist := false
	for _, m := range c4Msgs {
		if m.Content == "Bob historical note" && m.SenderNameSnapshot == "Bob" && m.SenderRoleSnapshot == model.SenderRoleParticipant {
			foundBobHist = true
		}
	}
	if !foundBobHist {
		t.Fatalf("Case 4 failed: Bob's historical message with frozen snapshot was lost")
	}
}

type pubFunc func(ids []uuid.UUID, eventType string, payload map[string]any)

func (f pubFunc) Publish(ids []uuid.UUID, eventType string, payload map[string]any) {
	f(ids, eventType, payload)
}
