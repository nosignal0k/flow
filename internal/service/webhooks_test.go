package service_test

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/store/memstore"
	"github.com/nosignal0k/flow/internal/webhook"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestM4WebhookOwnershipSSRFSecretRotationAndStrictAudienceDelivery(t *testing.T) {
	ctx := context.Background()
	st := memstore.New()
	cfg := config.Config{
		DefaultTimezone:     "Asia/Shanghai",
		SessionCookieName:   "flow_session",
		SessionTTL:          24 * time.Hour,
		StateSigningSecret:  []byte("test-webhook-secret-32-bytes-key"),
		WebhookAllowPrivate: false,
	}
	now := time.Date(2026, 12, 19, 4, 0, 0, 0, time.UTC)
	svc := service.New(st, cfg, nil)
	svc.SetClock(func() time.Time { return now })
	meta := service.RequestMeta{IPAddress: "203.0.113.10", UserAgent: "test-agent"}

	// Bootstrap admin + Alice (Team Admin) + Bob + Carol + Outsider + Alice's Agent
	initRes, err := svc.InitializeInstance(ctx, service.SetupInitInput{
		Username:        "root",
		DisplayName:     "Global Admin",
		Password:        "AdminPass123!",
		DefaultTimezone: "Asia/Shanghai",
	}, meta)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	adminP, _ := svc.AuthenticateSession(ctx, initRes.SessionToken)

	register := func(user, name string) service.Principal {
		inv, err := svc.CreateInvite(ctx, adminP, name, nil, meta)
		if err != nil {
			t.Fatalf("invite %s: %v", user, err)
		}
		_, tok, err := svc.RegisterByInvite(ctx, service.RegisterByInviteInput{
			Token:       inv.Token,
			Username:    user,
			DisplayName: name,
			Password:    "MemberPass123!",
		}, meta)
		if err != nil {
			t.Fatalf("register %s: %v", user, err)
		}
		p, _ := svc.AuthenticateSession(ctx, tok)
		return p
	}

	aliceP := register("alice", "Alice")
	bobP := register("bob", "Bob")
	carolP := register("carol", "Carol")
	outsiderP := register("outsider", "Outsider")

	aliceID := aliceP.Account.ID
	team, err := svc.CreateTeam(ctx, adminP, service.CreateTeamInput{
		Name:           "Platform",
		Timezone:       "Asia/Shanghai",
		AdminAccountID: &aliceID,
	}, meta)
	if err != nil {
		t.Fatalf("CreateTeam: %v", err)
	}
	for _, u := range []uuid.UUID{bobP.Account.ID, carolP.Account.ID} {
		if _, err := svc.AddTeamMember(ctx, aliceP, team.ID, u, meta); err != nil {
			t.Fatalf("AddTeamMember: %v", err)
		}
	}
	proj, err := svc.CreateProject(ctx, aliceP, team.ID, service.CreateProjectInput{Name: "API"}, meta)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	for _, u := range []uuid.UUID{bobP.Account.ID, carolP.Account.ID} {
		if _, err := svc.AddProjectMember(ctx, aliceP, proj.ID, u, meta); err != nil {
			t.Fatalf("AddProjectMember: %v", err)
		}
	}
	agentRec, err := svc.CreateAgent(ctx, aliceP, service.CreateAgentInput{
		Username:    "agent_bot",
		DisplayName: "Agent Bot",
		TeamIDs:     []uuid.UUID{team.ID},
		ProjectIDs:  []uuid.UUID{proj.ID},
	}, meta)
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}
	agentP := service.Principal{Account: agentRec.Account, AuthMethod: "bearer"}

	// 1. SSRF URL blocking when WebhookAllowPrivate=false
	for _, badURL := range []string{
		"http://hooks.example.com/insecure",
		"https://127.0.0.1/hook",
		"https://169.254.169.254/latest/meta-data",
		"https://10.0.0.5/internal",
		"https://[::ffff:127.0.0.1]/mapped",
		"https://localhost/hook",
	} {
		_, err := svc.CreateWebhook(ctx, aliceP, service.CreateWebhookInput{
			URL:    badURL,
			Events: []string{"task.created"},
		}, meta)
		assertAppErrCode(t, err, http.StatusUnprocessableEntity, service.CodeWebhookURLBlocked)
	}

	// 2. Ownership enforcement: Bob CANNOT create/manage webhooks for Alice or Alice's Agent
	agentID := agentP.Account.ID
	_, err = svc.CreateWebhook(ctx, bobP, service.CreateWebhookInput{
		AccountID: &agentID,
		URL:       "https://bob.example.com/steal",
		Events:    []string{"task.created"},
	}, meta)
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)

	// Alice CAN create a webhook for her owned Agent
	agentWhRes, err := svc.CreateWebhook(ctx, aliceP, service.CreateWebhookInput{
		AccountID: &agentID,
		URL:       "https://agent.example.com/events",
		Events:    model.SupportedWebhookEvents,
	}, meta)
	if err != nil {
		t.Fatalf("CreateWebhook for owned agent: %v", err)
	}
	if agentWhRes.PlaintextSecret == nil || !strings.HasPrefix(*agentWhRes.PlaintextSecret, "whsec_") {
		t.Fatalf("expected whsec_ plaintext secret on creation, got %v", agentWhRes.PlaintextSecret)
	}
	origSecret := *agentWhRes.PlaintextSecret

	// Outsider subscribes to ALL 10 events on their own account
	outsiderWhRes, err := svc.CreateWebhook(ctx, outsiderP, service.CreateWebhookInput{
		URL:    "https://outsider.example.com/spy",
		Events: model.SupportedWebhookEvents,
	}, meta)
	if err != nil {
		t.Fatalf("CreateWebhook outsider: %v", err)
	}

	// Carol subscribes to task.offboarding_succession & task.member_changed
	carolWhRes, err := svc.CreateWebhook(ctx, carolP, service.CreateWebhookInput{
		URL:    "https://carol.example.com/events",
		Events: []string{"task.offboarding_succession", "task.member_changed", "inbox.item_created"},
	}, meta)
	if err != nil {
		t.Fatalf("CreateWebhook carol: %v", err)
	}

	// Bob cannot view/update/delete Alice's Agent's webhook
	_, err = svc.ListWebhookDeliveries(ctx, bobP, agentWhRes.Webhook.ID, 20)
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)
	err = svc.DeleteWebhook(ctx, bobP, agentWhRes.Webhook.ID, meta)
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)

	// Global Admin sees ALL 3 webhooks; Alice sees only self + owned Agent (1)
	allWh, err := svc.ListWebhooks(ctx, adminP, nil)
	if err != nil || len(allWh) != 3 {
		t.Fatalf("admin ListWebhooks expected 3, got %d err=%v", len(allWh), err)
	}
	aliceWh, err := svc.ListWebhooks(ctx, aliceP, nil)
	if err != nil || len(aliceWh) != 1 || aliceWh[0].ID != agentWhRes.Webhook.ID {
		t.Fatalf("alice ListWebhooks unexpected: %+v err=%v", aliceWh, err)
	}

	// 3. Secret rotation
	updNoRotate, err := svc.UpdateWebhook(ctx, aliceP, agentWhRes.Webhook.ID, service.UpdateWebhookInput{
		Events: model.SupportedWebhookEvents,
	}, meta)
	if err != nil || updNoRotate.PlaintextSecret != nil {
		t.Fatalf("update without rotate should not return secret: %+v err=%v", updNoRotate, err)
	}
	updRotate, err := svc.UpdateWebhook(ctx, aliceP, agentWhRes.Webhook.ID, service.UpdateWebhookInput{
		RotateSecret: true,
	}, meta)
	if err != nil || updRotate.PlaintextSecret == nil || *updRotate.PlaintextSecret == origSecret {
		t.Fatalf("update with rotate should return fresh secret: %+v err=%v", updRotate, err)
	}
	activeSecret := *updRotate.PlaintextSecret

	// 4. Drive full task + session + review + handover + offboarding lifecycle and verify Outbox audience!
	detail, err := svc.CreateTask(ctx, aliceP, service.CreateTaskInput{
		ProjectID:          proj.ID,
		Title:              "Webhook Audited Task",
		Priority:           "P1",
		OwnerID:            &agentID,
		ParticipantIDs:     []uuid.UUID{bobP.Account.ID},
		PlannedDueDate:     model.MustParseDate("2026-12-25"),
		Goal:               "Verify every webhook event type & strict audience",
		AcceptanceCriteria: "All 10 webhook events delivered and HMAC-verified",
	}, meta)
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	taskID := detail.Summary.Bundle.Task.ID

	// Add Carol as participant -> task.member_changed
	if _, err := svc.AddTaskMember(ctx, aliceP, taskID, carolP.Account.ID, model.CardRoleParticipant); err != nil {
		t.Fatalf("AddTaskMember carol: %v", err)
	}
	// Send @ message mentioning Agent -> session.message_created + inbox.item_created
	msgView, err := svc.SendSessionMessage(ctx, aliceP, taskID, service.SendMessageInput{
		Content:    "Please check webhook delivery",
		MentionIDs: []uuid.UUID{agentID},
		ReplyMode:  "all",
	})
	if err != nil {
		t.Fatalf("SendSessionMessage: %v", err)
	}
	// Recall plain message -> session.message_recalled
	plainMsg, err := svc.SendSessionMessage(ctx, aliceP, taskID, service.SendMessageInput{Content: "typo"})
	if err != nil {
		t.Fatalf("SendSessionMessage plain: %v", err)
	}
	if _, err := svc.RecallSessionMessage(ctx, aliceP, plainMsg.Message.ID); err != nil {
		t.Fatalf("RecallSessionMessage: %v", err)
	}
	_ = msgView

	// Request review -> task.status_changed + task.review_requested
	if _, err := svc.RequestReview(ctx, agentP, taskID, "Delivered PR", nil); err != nil {
		t.Fatalf("RequestReview: %v", err)
	}
	// Reject review -> task.status_changed + task.review_rejected + inbox.item_created (to agent)
	if _, err := svc.RejectReviewByTask(ctx, aliceP, taskID, "Add unit tests"); err != nil {
		t.Fatalf("RejectReviewByTask: %v", err)
	}
	// Request handover to Carol -> task.handover_requested + inbox.item_created (to Carol, NOT agent!)
	if _, err := svc.RequestHandover(ctx, agentP, taskID, carolP.Account.ID, "Please take over"); err != nil {
		t.Fatalf("RequestHandover: %v", err)
	}
	// Remove Bob from project -> triggers task.offboarding_succession!
	if err := svc.RemoveProjectMember(ctx, aliceP, proj.ID, bobP.Account.ID, meta); err != nil {
		t.Fatalf("RemoveProjectMember bob: %v", err)
	}

	// STRICT AUTHORIZATION CHECK: Outsider MUST have ZERO deliveries!
	outsiderDelivs, err := svc.ListWebhookDeliveries(ctx, outsiderP, outsiderWhRes.Webhook.ID, 50)
	if err != nil {
		t.Fatalf("ListWebhookDeliveries outsider: %v", err)
	}
	if len(outsiderDelivs) != 0 {
		t.Fatalf("SECURITY VIOLATION: outsider received %d unauthorized webhook deliveries: %+v", len(outsiderDelivs), outsiderDelivs)
	}

	// Agent's webhook should have all 10 supported event types enqueued!
	agentDelivs, err := svc.ListWebhookDeliveries(ctx, aliceP, agentWhRes.Webhook.ID, 100)
	if err != nil {
		t.Fatalf("ListWebhookDeliveries agent: %v", err)
	}
	seenEvents := map[string]bool{}
	for _, d := range agentDelivs {
		seenEvents[d.EventType] = true
	}
	for _, ev := range model.SupportedWebhookEvents {
		if !seenEvents[ev] {
			t.Errorf("agent webhook missing expected event %q (got events: %v)", ev, seenEvents)
		}
	}

	// Carol received task.offboarding_succession & handover inbox.item_created
	carolDelivs, err := svc.ListWebhookDeliveries(ctx, carolP, carolWhRes.Webhook.ID, 50)
	if err != nil {
		t.Fatalf("ListWebhookDeliveries carol: %v", err)
	}
	carolSeen := map[string]bool{}
	for _, d := range carolDelivs {
		carolSeen[d.EventType] = true
	}
	if !carolSeen["task.offboarding_succession"] || !carolSeen["inbox.item_created"] {
		t.Fatalf("carol missing expected webhook events: %v", carolSeen)
	}

	// 5. Run Webhook Outbox Worker with mock RoundTripper and verify HMAC signatures!
	var mu sync.Mutex
	verifiedCount := 0
	worker := webhook.NewWorker(st, false, nil)
	worker.SetClock(func() time.Time { return now })
	worker.SetHTTPClient(&http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			rawBody, _ := io.ReadAll(req.Body)
			if req.URL.Host == "agent.example.com" {
				ts, err := strconv.ParseInt(req.Header.Get("X-Flow-Timestamp"), 10, 64)
				if err != nil {
					t.Errorf("bad timestamp header: %v", err)
				}
				sig := req.Header.Get("X-Flow-Signature")
				if !webhook.Verify(activeSecret, ts, rawBody, sig) {
					t.Errorf("HMAC signature verification failed for event %s", req.Header.Get("X-Flow-Event"))
				}
				mu.Lock()
				verifiedCount++
				mu.Unlock()
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(strings.NewReader("ok")),
				Header:     make(http.Header),
			}, nil
		}),
	})
	// Process batches until drained
	for {
		n, err := worker.ProcessBatch(ctx)
		if err != nil {
			t.Fatalf("ProcessBatch: %v", err)
		}
		if n == 0 {
			break
		}
	}
	if verifiedCount == 0 {
		t.Fatalf("expected agent webhook deliveries to be executed and HMAC-verified")
	}
	afterDelivs, _ := svc.ListWebhookDeliveries(ctx, aliceP, agentWhRes.Webhook.ID, 100)
	for _, d := range afterDelivs {
		if d.Status != model.WebhookDeliveryDelivered || d.LastHTTPStatus == nil || *d.LastHTTPStatus != 200 || d.DeliveredAt == nil {
			t.Fatalf("expected delivered status=200 for %s, got %+v", d.EventType, d)
		}
	}

	// 6. TestWebhook + DeleteWebhook + Security Audit Log check
	testDeliv, err := svc.TestWebhook(ctx, aliceP, agentWhRes.Webhook.ID, meta)
	if err != nil || testDeliv.EventType != "webhook.test" {
		t.Fatalf("TestWebhook failed: %+v err=%v", testDeliv, err)
	}
	if err := svc.DeleteWebhook(ctx, aliceP, agentWhRes.Webhook.ID, meta); err != nil {
		t.Fatalf("DeleteWebhook: %v", err)
	}

	logs, err := svc.ListAuditLogs(ctx, adminP, 100, 0)
	if err != nil {
		t.Fatalf("ListAuditLogs: %v", err)
	}
	auditEvents := map[string]bool{}
	for _, l := range logs {
		auditEvents[l.EventType] = true
	}
	for _, want := range []string{"webhook.created", "webhook.updated", "webhook.tested", "webhook.deleted"} {
		if !auditEvents[want] {
			t.Errorf("missing security_audit_log entry %q", want)
		}
	}
}

func TestM4WebhookAllowPrivateOptIn(t *testing.T) {
	ctx := context.Background()
	st := memstore.New()
	cfg := config.Config{
		DefaultTimezone:     "UTC",
		SessionCookieName:   "flow_session",
		SessionTTL:          24 * time.Hour,
		StateSigningSecret:  []byte("test-webhook-private-32-bytes-ky"),
		WebhookAllowPrivate: true,
	}
	svc := service.New(st, cfg, nil)
	meta := service.RequestMeta{IPAddress: "127.0.0.1"}

	initRes, err := svc.InitializeInstance(ctx, service.SetupInitInput{
		Username:        "root",
		DisplayName:     "Admin",
		Password:        "AdminPass123!",
		DefaultTimezone: "UTC",
	}, meta)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	adminP, _ := svc.AuthenticateSession(ctx, initRes.SessionToken)

	res, err := svc.CreateWebhook(ctx, adminP, service.CreateWebhookInput{
		URL:    "http://127.0.0.1:9999/local-agent",
		Events: []string{"inbox.item_created"},
	}, meta)
	if err != nil {
		t.Fatalf("expected private URL allowed when WebhookAllowPrivate=true, got err=%v", err)
	}
	if res.Webhook.URL != "http://127.0.0.1:9999/local-agent" {
		t.Fatalf("unexpected URL: %s", res.Webhook.URL)
	}
}
