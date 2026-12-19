package service_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/domain/schedule"
	"github.com/nosignal0k/flow/internal/service"
)

type m2Fixture struct {
	svc      *service.Service
	now      time.Time
	adminP   service.Principal
	aliceP   service.Principal // Team Admin & Project Member
	bobP     service.Principal // Project Member
	carolP   service.Principal // Project Member (Observer/Participant)
	outsideP service.Principal // Outsider (not in team/project)
	agentP   service.Principal // Agent owned by Alice, member of project
	team     model.Team
	project  model.Project
}

func setupM2Fixture(t *testing.T, tz string, startNow time.Time) *m2Fixture {
	t.Helper()
	ctx := context.Background()
	svc, _ := newTestService(t)
	f := &m2Fixture{svc: svc, now: startNow}
	svc.SetClock(func() time.Time { return f.now })
	meta := service.RequestMeta{IPAddress: "127.0.0.1"}

	initRes, err := svc.InitializeInstance(ctx, service.SetupInitInput{
		Username:        "root",
		DisplayName:     "Global Admin",
		Password:        "AdminPass123!",
		DefaultTimezone: tz,
	}, meta)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	f.adminP, _ = svc.AuthenticateSession(ctx, initRes.SessionToken)

	register := func(user, name string) service.Principal {
		inv, err := svc.CreateInvite(ctx, f.adminP, name, nil, meta)
		if err != nil {
			t.Fatalf("CreateInvite %s: %v", user, err)
		}
		_, tok, err := svc.RegisterByInvite(ctx, service.RegisterByInviteInput{
			Token:       inv.Token,
			Username:    user,
			DisplayName: name,
			Password:    "MemberPass123!",
		}, meta)
		if err != nil {
			t.Fatalf("RegisterByInvite %s: %v", user, err)
		}
		p, err := svc.AuthenticateSession(ctx, tok)
		if err != nil {
			t.Fatalf("AuthenticateSession %s: %v", user, err)
		}
		return p
	}

	f.aliceP = register("alice", "Alice")
	f.bobP = register("bob", "Bob")
	f.carolP = register("carol", "Carol")
	f.outsideP = register("outsider", "Outsider")

	aliceID := f.aliceP.Account.ID
	team, err := svc.CreateTeam(ctx, f.adminP, service.CreateTeamInput{
		Name:           "Core",
		Timezone:       tz,
		AdminAccountID: &aliceID,
	}, meta)
	if err != nil {
		t.Fatalf("CreateTeam: %v", err)
	}
	f.team = team

	for _, uid := range []model.Account{f.bobP.Account, f.carolP.Account} {
		if _, err := svc.AddTeamMember(ctx, f.aliceP, team.ID, uid.ID, meta); err != nil {
			t.Fatalf("AddTeamMember %s: %v", uid.Username, err)
		}
	}

	proj, err := svc.CreateProject(ctx, f.aliceP, team.ID, service.CreateProjectInput{
		Name:           "Flow M2",
		AdminAccountID: &aliceID,
	}, meta)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	f.project = proj

	for _, uid := range []model.Account{f.bobP.Account, f.carolP.Account} {
		if _, err := svc.AddProjectMember(ctx, f.aliceP, proj.ID, uid.ID, meta); err != nil {
			t.Fatalf("AddProjectMember %s: %v", uid.Username, err)
		}
	}

	// Create Agent owned by Alice and add to team + project
	agentRec, err := svc.CreateAgent(ctx, f.aliceP, service.CreateAgentInput{
		Username:    "coder_bot",
		DisplayName: "Coder Bot",
		TeamIDs:     []uuid.UUID{team.ID},
		ProjectIDs:  []uuid.UUID{proj.ID},
	}, meta)
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}
	_, plainTok, err := svc.CreateAgentToken(ctx, f.aliceP, agentRec.Account.ID, "M2", nil, meta)
	if err != nil {
		t.Fatalf("CreateAgentToken: %v", err)
	}
	f.agentP, err = svc.AuthenticateBearer(ctx, plainTok)
	if err != nil {
		t.Fatalf("AuthenticateBearer: %v", err)
	}

	return f
}

func TestTaskLifecyclePermissionsAuditSnapshotsAndTimeline(t *testing.T) {
	ctx := context.Background()
	// 2026-12-10 10:00 in Asia/Shanghai (02:00 UTC)
	baseTime := time.Date(2026, 12, 10, 2, 0, 0, 0, time.UTC)
	f := setupM2Fixture(t, "Asia/Shanghai", baseTime)
	meta := service.RequestMeta{IPAddress: "127.0.0.1"}

	// Global Admin is NOT a project member -> cannot create task (grey-card read-only scope!)
	_, err := f.svc.CreateTask(ctx, f.adminP, service.CreateTaskInput{
		ProjectID:      f.project.ID,
		Title:          "Should fail",
		PlannedDueDate: model.MustParseDate("2026-12-15"),
		Goal:           "Test",
	}, meta)
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)

	// Alice creates a future task assigned to Agent (coder_bot) with Carol as Observer
	futureStart := model.MustParseDate("2026-12-12")
	dueDate := model.MustParseDate("2026-12-16")
	agentID := f.agentP.Account.ID
	detail, err := f.svc.CreateTask(ctx, f.aliceP, service.CreateTaskInput{
		ProjectID:        f.project.ID,
		Title:            "Build Gantt Chart",
		Priority:         "P1",
		OwnerID:          &agentID,
		ObserverIDs:      []uuid.UUID{f.carolP.Account.ID},
		PlannedStartDate: &futureStart,
		PlannedDueDate:   dueDate,
		Goal:             "Implement lightweight SVG Gantt view",
		Checklist:        []string{"Design layout"},
		CustomFields:     []model.CustomField{{Key: "Module", Value: "Tasks"}},
	}, meta)
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	taskID := detail.Summary.Bundle.Task.ID
	if detail.Summary.Bundle.Task.Status != model.TaskStatusUnstarted || detail.Summary.Bundle.Task.StartLocked {
		t.Fatalf("expected unstarted unlocked task, got status=%s locked=%v", detail.Summary.Bundle.Task.Status, detail.Summary.Bundle.Task.StartLocked)
	}
	if detail.Summary.ViewerRole != "creator" || detail.Summary.CardColor != model.CardColorGreen {
		t.Fatalf("creator view mismatch: role=%s color=%s", detail.Summary.ViewerRole, detail.Summary.CardColor)
	}
	if !detail.AllowedActions.EditCore || !detail.AllowedActions.EditStartDateAny || !detail.AllowedActions.Pause {
		t.Fatalf("creator allowed_actions missing expected flags: %+v", detail.AllowedActions)
	}

	// Verify initial assignment_notice + pending inbox item was created for Owner (Agent)
	inbox, err := f.svc.ListTaskInboxItems(ctx, taskID)
	if err != nil || len(inbox) != 1 || inbox[0].RecipientID != agentID || inbox[0].ActionType != model.InboxActionAcknowledge || inbox[0].Status != model.InboxStatusPending {
		t.Fatalf("expected 1 pending acknowledge inbox item for agent owner, got %+v err=%v", inbox, err)
	}

	// Pause while unstarted -> expires initial assign inbox; Resume while still before start date -> reissues assign inbox!
	if _, err := f.svc.PauseTask(ctx, f.aliceP, taskID); err != nil {
		t.Fatalf("PauseTask unstarted: %v", err)
	}
	if _, err := f.svc.ResumeTask(ctx, f.aliceP, taskID); err != nil {
		t.Fatalf("ResumeTask unstarted: %v", err)
	}
	inboxAfterUnstartedResume, err := f.svc.ListTaskInboxItems(ctx, taskID)
	if err != nil || len(inboxAfterUnstartedResume) != 2 ||
		inboxAfterUnstartedResume[0].Status != model.InboxStatusExpired ||
		inboxAfterUnstartedResume[1].Status != model.InboxStatusPending ||
		inboxAfterUnstartedResume[1].ActionType != model.InboxActionAcknowledge {
		t.Fatalf("expected unstarted pause/resume to expire old assign notice and reissue new one, got %+v err=%v", inboxAfterUnstartedResume, err)
	}

	// Global Admin views card -> admin_readonly (grey card, all allowed_actions false), CAN read messages
	adminDetail, err := f.svc.GetTaskDetail(ctx, f.adminP, taskID)
	if err != nil {
		t.Fatalf("admin GetTaskDetail: %v", err)
	}
	if adminDetail.Summary.ViewerRole != "admin_readonly" || adminDetail.Summary.CardColor != model.CardColorGray || adminDetail.AllowedActions.EditCore || adminDetail.AllowedActions.ManageChecklist {
		t.Fatalf("admin grey card mismatch: role=%s color=%s actions=%+v", adminDetail.Summary.ViewerRole, adminDetail.Summary.CardColor, adminDetail.AllowedActions)
	}
	if _, err := f.svc.ListTaskMessages(ctx, f.adminP, taskID, 0, 50); err != nil {
		t.Fatalf("admin must read audit timeline: %v", err)
	}

	// Outsider gets 404 on detail AND messages
	_, err = f.svc.GetTaskDetail(ctx, f.outsideP, taskID)
	assertAppErrCode(t, err, http.StatusNotFound, service.CodeNotFound)
	_, err = f.svc.ListTaskMessages(ctx, f.outsideP, taskID, 0, 50)
	assertAppErrCode(t, err, http.StatusNotFound, service.CodeNotFound)

	// Agent (Owner) has full Owner permissions (Human == Agent parity!):
	// 1. Agent CANNOT edit title (Creator only) -> 403
	newTitle := "Hacked"
	_, err = f.svc.UpdateTask(ctx, f.agentP, taskID, service.UpdateTaskInput{Title: &newTitle})
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)

	// 2. Agent CANNOT push planned_start_date later -> 403 START_DATE_ADVANCE_ONLY
	laterStart := model.MustParseDate("2026-12-13")
	_, err = f.svc.UpdateTask(ctx, f.agentP, taskID, service.UpdateTaskInput{PlannedStartDate: &laterStart})
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeStartDateAdvanceOnly)

	// 3. Agent CAN advance planned_start_date to today (2026-12-10) -> immediately starts & locks!
	todayStart := model.MustParseDate("2026-12-10")
	agentUpd, err := f.svc.UpdateTask(ctx, f.agentP, taskID, service.UpdateTaskInput{PlannedStartDate: &todayStart})
	if err != nil {
		t.Fatalf("agent advance start date failed: %v", err)
	}
	if agentUpd.Summary.Bundle.Task.Status != model.TaskStatusInProgress || !agentUpd.Summary.Bundle.Task.StartLocked {
		t.Fatalf("expected immediate in_progress + start_locked, got status=%s locked=%v", agentUpd.Summary.Bundle.Task.Status, agentUpd.Summary.Bundle.Task.StartLocked)
	}
	if agentUpd.Summary.ViewerRole != "owner" || agentUpd.Summary.CardColor != model.CardColorRed {
		t.Fatalf("agent owner card color expected red, got role=%s color=%s", agentUpd.Summary.ViewerRole, agentUpd.Summary.CardColor)
	}

	// 4. Once locked, even Creator cannot change planned_start_date -> 409 START_DATE_LOCKED
	otherStart := model.MustParseDate("2026-12-11")
	_, err = f.svc.UpdateTask(ctx, f.aliceP, taskID, service.UpdateTaskInput{PlannedStartDate: &otherStart})
	assertAppErrCode(t, err, http.StatusConflict, service.CodeStartDateLocked)

	// 5. Observer (Carol) cannot edit checklist or task -> 403
	_, err = f.svc.AddChecklistItem(ctx, f.carolP, taskID, "Observer nope")
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)

	// 6. Agent (Owner) promotes Carol from Observer -> Participant -> Carol adds checklist item & edits custom fields!
	if _, err := f.svc.AddTaskMember(ctx, f.agentP, taskID, f.carolP.Account.ID, model.CardRoleParticipant); err != nil {
		t.Fatalf("promote Carol failed: %v", err)
	}
	item, err := f.svc.AddChecklistItem(ctx, f.carolP, taskID, "Write SVG bars")
	if err != nil {
		t.Fatalf("Carol (Participant) AddChecklistItem failed: %v", err)
	}
	checked := true
	if _, err := f.svc.UpdateChecklistItem(ctx, f.carolP, taskID, item.ID, nil, &checked); err != nil {
		t.Fatalf("Carol toggle checklist failed: %v", err)
	}

	// 7. Carol renames her profile AFTER acting, then is removed from the card ->
	//    access immediately revoked (404), historical messages KEEP frozen snapshot "Carol" + role "participant"!
	newCarolName := "Carol Renamed"
	if _, err := f.svc.UpdateProfile(ctx, f.carolP, service.UpdateProfileInput{DisplayName: &newCarolName}); err != nil {
		t.Fatalf("UpdateProfile carol: %v", err)
	}
	if err := f.svc.RemoveTaskMember(ctx, f.aliceP, taskID, f.carolP.Account.ID); err != nil {
		t.Fatalf("RemoveTaskMember carol: %v", err)
	}
	_, err = f.svc.GetTaskDetail(ctx, f.carolP, taskID)
	assertAppErrCode(t, err, http.StatusNotFound, service.CodeNotFound)

	msgs, err := f.svc.ListTaskMessages(ctx, f.aliceP, taskID, 0, 100)
	if err != nil {
		t.Fatalf("ListTaskMessages: %v", err)
	}
	foundFrozenCarol := false
	for _, m := range msgs {
		if m.EventType != nil && *m.EventType == "task.checklist_added" {
			if m.SenderNameSnapshot != "Carol" || m.SenderKindSnapshot != model.SenderKindHuman || m.SenderRoleSnapshot != model.SenderRoleParticipant {
				t.Fatalf("frozen sender snapshot violated: %+v", m)
			}
			foundFrozenCarol = true
		}
	}
	if !foundFrozenCarol {
		t.Fatalf("expected Carol's historical task.checklist_added event to remain intact")
	}

	// 8. Pause on 2026-12-12, verify hidden from timeline & pending inbox expired;
	//    Resume on 2026-12-14 (DDL stays 2026-12-16!), then advance clock to 2026-12-18 (2 days overdue)
	//    and verify exact red/gray/red timeline segments!
	f.now = time.Date(2026, 12, 12, 2, 0, 0, 0, time.UTC) // 2026-12-12 Shanghai
	paused, err := f.svc.PauseTask(ctx, f.aliceP, taskID)
	if err != nil || paused.Summary.Bundle.Task.Status != model.TaskStatusPaused {
		t.Fatalf("PauseTask failed: %+v err=%v", paused, err)
	}
	inboxAfterPause, _ := f.svc.ListTaskInboxItems(ctx, taskID)
	for _, it := range inboxAfterPause {
		if it.Status != model.InboxStatusExpired || it.StatusReason != "paused" {
			t.Fatalf("expected all inbox items expired with reason=paused, got %+v", inboxAfterPause)
		}
	}
	// Hidden from timeline while paused!
	tlWhilePaused, err := f.svc.ListTasksTimeline(ctx, f.aliceP, service.ListTimelineInput{})
	if err != nil || len(tlWhilePaused) != 0 {
		t.Fatalf("paused task must be hidden from timeline, got %d items err=%v", len(tlWhilePaused), err)
	}

	// Resume on 2026-12-14 -> DDL must NOT extend (stays 2026-12-16)
	f.now = time.Date(2026, 12, 14, 2, 0, 0, 0, time.UTC)
	resumed, err := f.svc.ResumeTask(ctx, f.aliceP, taskID)
	if err != nil || resumed.Summary.Bundle.Task.Status != model.TaskStatusInProgress {
		t.Fatalf("ResumeTask failed: %+v err=%v", resumed, err)
	}
	if !resumed.Summary.Bundle.Task.PlannedDueDate.Equal(dueDate) {
		t.Fatalf("DDL must not extend on resume: got %s want %s", resumed.Summary.Bundle.Task.PlannedDueDate, dueDate)
	}

	// Advance clock to 2026-12-18 (2 days overdue past 2026-12-16)
	f.now = time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)
	tlItems, err := f.svc.ListTasksTimeline(ctx, f.aliceP, service.ListTimelineInput{})
	if err != nil || len(tlItems) != 1 {
		t.Fatalf("expected 1 timeline item, got %d err=%v", len(tlItems), err)
	}
	tl := tlItems[0].Timeline
	if !tl.IsOverdue || tl.OverdueDays != 2 || tl.EndDate.String() != "2026-12-18" || tl.PlannedDueDate.String() != "2026-12-16" {
		t.Fatalf("unexpected overdue timeline: %+v", tl)
	}
	wantSegs := []schedule.Segment{
		{Start: model.MustParseDate("2026-12-10"), End: model.MustParseDate("2026-12-10"), Color: schedule.SegmentColorGray},
		{Start: model.MustParseDate("2026-12-11"), End: model.MustParseDate("2026-12-11"), Color: schedule.SegmentColorRed},
		{Start: model.MustParseDate("2026-12-12"), End: model.MustParseDate("2026-12-14"), Color: schedule.SegmentColorGray},
		{Start: model.MustParseDate("2026-12-15"), End: model.MustParseDate("2026-12-18"), Color: schedule.SegmentColorRed},
	}
	if len(tl.Segments) != len(wantSegs) {
		t.Fatalf("segments count mismatch: got %+v want %+v", tl.Segments, wantSegs)
	}
	for i := range wantSegs {
		if tl.Segments[i] != wantSegs[i] {
			t.Fatalf("segment[%d] mismatch: got %+v want %+v", i, tl.Segments[i], wantSegs[i])
		}
	}

	// Direct Complete makes task terminal (hidden from timeline, further edits rejected with TASK_TERMINAL)
	comp, err := f.svc.DirectCompleteTask(ctx, f.aliceP, taskID)
	if err != nil || comp.Summary.Bundle.Task.Status != model.TaskStatusCompleted || comp.Summary.Bundle.Task.CompletedAt == nil {
		t.Fatalf("DirectCompleteTask failed: %+v err=%v", comp, err)
	}
	tlAfterComplete, _ := f.svc.ListTasksTimeline(ctx, f.aliceP, service.ListTimelineInput{})
	if len(tlAfterComplete) != 0 {
		t.Fatalf("completed task must be hidden from timeline")
	}
	_, err = f.svc.AddChecklistItem(ctx, f.aliceP, taskID, "After complete")
	assertAppErrCode(t, err, http.StatusConflict, service.CodeTaskTerminal)
}

func TestAutoStartByTeamTimezoneKanbanPaginationAndFuzzySearch(t *testing.T) {
	ctx := context.Background()
	// 2026-12-19 16:30 UTC == 2026-12-20 00:30 Asia/Shanghai == 2026-12-19 11:30 America/New_York
	f := setupM2Fixture(t, "Asia/Shanghai", time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC))
	meta := service.RequestMeta{IPAddress: "127.0.0.1"}

	// Second team in America/New_York
	aliceID := f.aliceP.Account.ID
	nyTeam, err := f.svc.CreateTeam(ctx, f.adminP, service.CreateTeamInput{
		Name:           "NY Team",
		Timezone:       "America/New_York",
		AdminAccountID: &aliceID,
	}, meta)
	if err != nil {
		t.Fatalf("CreateTeam NY: %v", err)
	}
	nyProj, err := f.svc.CreateProject(ctx, f.aliceP, nyTeam.ID, service.CreateProjectInput{
		Name:           "NY Proj",
		AdminAccountID: &aliceID,
	}, meta)
	if err != nil {
		t.Fatalf("CreateProject NY: %v", err)
	}

	start20 := model.MustParseDate("2026-12-20")
	due25 := model.MustParseDate("2026-12-25")

	shTask, err := f.svc.CreateTask(ctx, f.aliceP, service.CreateTaskInput{
		ProjectID:        f.project.ID,
		Title:            "Shanghai Release",
		PlannedStartDate: &start20,
		PlannedDueDate:   due25,
		Goal:             "Release in Shanghai TZ",
	}, meta)
	if err != nil {
		t.Fatalf("CreateTask SH: %v", err)
	}
	nyTask, err := f.svc.CreateTask(ctx, f.aliceP, service.CreateTaskInput{
		ProjectID:        nyProj.ID,
		Title:            "New York Release",
		PlannedStartDate: &start20,
		PlannedDueDate:   due25,
		Goal:             "Release in NY TZ",
	}, meta)
	if err != nil {
		t.Fatalf("CreateTask NY: %v", err)
	}

	// Both start unstarted at 10:00 UTC (18:00 Shanghai on Dec 19, 05:00 NY on Dec 19)
	if shTask.Summary.Bundle.Task.Status != model.TaskStatusUnstarted || nyTask.Summary.Bundle.Task.Status != model.TaskStatusUnstarted {
		t.Fatalf("expected both tasks unstarted initially")
	}

	// Advance to 16:30 UTC (Dec 20 00:30 Shanghai, still Dec 19 11:30 NY)
	// Calling ListTaskMessages directly (parallel read path) must lazily auto-start Shanghai task and return task.auto_started!
	f.now = time.Date(2026, 12, 19, 16, 30, 0, 0, time.UTC)
	shMsgs, err := f.svc.ListTaskMessages(ctx, f.aliceP, shTask.Summary.Bundle.Task.ID, 0, 50)
	if err != nil {
		t.Fatalf("ListTaskMessages SH: %v", err)
	}
	foundAutoStart := false
	for _, m := range shMsgs {
		if m.EventType != nil && *m.EventType == "task.auto_started" && m.SenderKindSnapshot == model.SenderKindSystem {
			foundAutoStart = true
		}
	}
	if !foundAutoStart {
		t.Fatalf("expected ListTaskMessages lazy auto-start to include task.auto_started, got %+v", shMsgs)
	}

	// Explicit scheduler call now finds 0 remaining due tasks (idempotent)
	startedCount, err := f.svc.AutoStartDueTasks(ctx)
	if err != nil || startedCount != 0 {
		t.Fatalf("expected 0 remaining tasks to auto-start, got count=%d err=%v", startedCount, err)
	}

	shAfter, _ := f.svc.GetTaskDetail(ctx, f.aliceP, shTask.Summary.Bundle.Task.ID)
	nyAfter, _ := f.svc.GetTaskDetail(ctx, f.aliceP, nyTask.Summary.Bundle.Task.ID)
	if shAfter.Summary.Bundle.Task.Status != model.TaskStatusInProgress || !shAfter.Summary.Bundle.Task.StartLocked {
		t.Fatalf("Shanghai task should be in_progress+locked, got %s locked=%v", shAfter.Summary.Bundle.Task.Status, shAfter.Summary.Bundle.Task.StartLocked)
	}
	if nyAfter.Summary.Bundle.Task.Status != model.TaskStatusUnstarted {
		t.Fatalf("NY task must remain unstarted, got %s", nyAfter.Summary.Bundle.Task.Status)
	}

	// Create 12 completed tasks (including an older Chinese-titled card buried beyond Kanban default 5)
	for i := 1; i <= 12; i++ {
		f.now = f.now.Add(time.Minute)
		title := "Completed Feature"
		if i == 1 {
			title = "历史归档：性能优化专项"
		}
		d, err := f.svc.CreateTask(ctx, f.aliceP, service.CreateTaskInput{
			ProjectID:      f.project.ID,
			Title:          title,
			PlannedDueDate: due25,
			Goal:           "Done",
		}, meta)
		if err != nil {
			t.Fatalf("create completed %d: %v", i, err)
		}
		if _, err := f.svc.DirectCompleteTask(ctx, f.aliceP, d.Summary.Bundle.Task.ID); err != nil {
			t.Fatalf("complete %d: %v", i, err)
		}
	}

	// Kanban default pagination returns 5 completed items, total=12, has_more=true
	kb, err := f.svc.ListTasksKanban(ctx, f.aliceP, service.ListTasksInput{})
	if err != nil {
		t.Fatalf("ListTasksKanban: %v", err)
	}
	compCol := kb.Columns[model.TaskStatusCompleted]
	if len(compCol.Items) != 5 || compCol.Total != 12 || !compCol.HasMore {
		t.Fatalf("unexpected completed pagination: len=%d total=%d has_more=%v", len(compCol.Items), compCol.Total, compCol.HasMore)
	}
	// Load More (+10 -> limit=15) returns all 12 with has_more=false
	kbMore, err := f.svc.ListTasksKanban(ctx, f.aliceP, service.ListTasksInput{CompletedLimit: 15})
	if err != nil {
		t.Fatalf("ListTasksKanban more: %v", err)
	}
	if len(kbMore.Columns[model.TaskStatusCompleted].Items) != 12 || kbMore.Columns[model.TaskStatusCompleted].HasMore {
		t.Fatalf("expected all 12 items with has_more=false, got %+v", kbMore.Columns[model.TaskStatusCompleted])
	}

	// Independent fuzzy search finds the oldest buried completed card (#1) by Chinese substring!
	sr, err := f.svc.SearchTasks(ctx, f.aliceP, service.SearchTasksInput{Query: "性能优化"})
	if err != nil || sr.Total != 1 || sr.Items[0].Bundle.Task.Title != "历史归档：性能优化专项" {
		t.Fatalf("fuzzy search missed buried completed card: %+v err=%v", sr, err)
	}
}
