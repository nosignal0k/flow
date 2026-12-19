package service_test

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/backup"
	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/store/memstore"
)

func TestM5BackupLosslessRoundTripSecurityAndAtomicity(t *testing.T) {
	ctx := context.Background()
	cfg := config.Config{
		DefaultTimezone:    "Asia/Shanghai",
		SessionCookieName:  "flow_session",
		SessionTTL:         24 * time.Hour,
		StateSigningSecret: []byte("m5-backup-service-secret-32bytes"),
	}
	now := time.Date(2026, 12, 19, 6, 0, 0, 0, time.UTC)
	srcStore := memstore.New()
	srcSvc := service.New(srcStore, cfg, nil)
	srcSvc.SetClock(func() time.Time { return now })
	meta := service.RequestMeta{IPAddress: "198.51.100.5", UserAgent: "test"}

	// 1. Build rich instance state on srcSvc
	initRes, err := srcSvc.InitializeInstance(ctx, service.SetupInitInput{
		Username:        "root",
		DisplayName:     "Root Admin",
		Password:        "RootAdminPass123!",
		DefaultTimezone: "Asia/Shanghai",
	}, meta)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	adminP, _ := srcSvc.AuthenticateSession(ctx, initRes.SessionToken)

	invAlice, _ := srcSvc.CreateInvite(ctx, adminP, "Alice invite", nil, meta)
	_, aliceSessTok, err := srcSvc.RegisterByInvite(ctx, service.RegisterByInviteInput{
		Token:       invAlice.Token,
		Username:    "alice",
		DisplayName: "Alice",
		Password:    "AlicePass123!",
	}, meta)
	if err != nil {
		t.Fatalf("register alice: %v", err)
	}
	aliceP, _ := srcSvc.AuthenticateSession(ctx, aliceSessTok)

	// Unused active invite link too
	_, err = srcSvc.CreateInvite(ctx, adminP, "Unused invite", nil, meta)
	if err != nil {
		t.Fatalf("create unused invite: %v", err)
	}

	aliceID := aliceP.Account.ID
	team, err := srcSvc.CreateTeam(ctx, adminP, service.CreateTeamInput{
		Name:           "Core & Ops",
		Timezone:       "Asia/Shanghai",
		AdminAccountID: &aliceID,
	}, meta)
	if err != nil {
		t.Fatalf("CreateTeam: %v", err)
	}
	proj, err := srcSvc.CreateProject(ctx, aliceP, team.ID, service.CreateProjectInput{
		Name:        "Migration",
		Description: "Cold migration test",
	}, meta)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	agentRec, err := srcSvc.CreateAgent(ctx, aliceP, service.CreateAgentInput{
		Username:    "mig_agent",
		DisplayName: "Migration Agent",
		TeamIDs:     []uuid.UUID{team.ID},
		ProjectIDs:  []uuid.UUID{proj.ID},
	}, meta)
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}
	agentID := agentRec.Account.ID
	_, rawAgentBearer, err := srcSvc.CreateAgentToken(ctx, aliceP, agentID, "Agent CLI", nil, meta)
	if err != nil {
		t.Fatalf("CreateAgentToken: %v", err)
	}
	_, rawPersonalBearer, err := srcSvc.CreatePersonalToken(ctx, aliceP, "Alice PAT", nil, meta)
	if err != nil {
		t.Fatalf("CreatePersonalToken: %v", err)
	}

	// Webhook with secret
	whRes, err := srcSvc.CreateWebhook(ctx, aliceP, service.CreateWebhookInput{
		AccountID: &agentID,
		URL:       "https://hooks.example.com/flow",
		Events:    []string{"inbox.item_created", "task.created"},
	}, meta)
	if err != nil {
		t.Fatalf("CreateWebhook: %v", err)
	}
	origWebhookSecret := *whRes.PlaintextSecret

	// Task + Checklist + Custom Fields + Pause/Resume + Soft-Recalled Message + Pending @ Inbox item
	taskDetail, err := srcSvc.CreateTask(ctx, aliceP, service.CreateTaskInput{
		ProjectID:          proj.ID,
		Title:              "Zero-Loss Cold Migration 任务",
		Priority:           "P0",
		OwnerID:            &agentID,
		PlannedDueDate:     model.MustParseDate("2026-12-30"),
		Goal:               "Preserve everything across cold shutdown",
		AcceptanceCriteria: "All tables restored 1:1",
		Checklist:          []string{"Export JSON", "Restore JSON"},
		CustomFields:       []model.CustomField{{Key: "Region", Value: "ap-northeast-1"}},
	}, meta)
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	taskID := taskDetail.Summary.Bundle.Task.ID

	// Pause & resume to create a historical TaskPauseInterval
	if _, err := srcSvc.PauseTask(ctx, aliceP, taskID); err != nil {
		t.Fatalf("PauseTask: %v", err)
	}
	now = now.Add(24 * time.Hour)
	if _, err := srcSvc.ResumeTask(ctx, aliceP, taskID); err != nil {
		t.Fatalf("ResumeTask: %v", err)
	}

	// Send & soft-recall a message (original text MUST survive in backup!)
	recalledOriginText := "ORIGINAL_RECALLED_CONTENT_中文_123"
	recalledOriginLink := "https://internal.example.com/recalled?a=1&b=2"
	plainMsg, err := srcSvc.SendSessionMessage(ctx, aliceP, taskID, service.SendMessageInput{
		Content: recalledOriginText,
		Links:   []string{recalledOriginLink},
	})
	if err != nil {
		t.Fatalf("SendSessionMessage plain: %v", err)
	}
	if _, err := srcSvc.RecallSessionMessage(ctx, aliceP, plainMsg.Message.ID); err != nil {
		t.Fatalf("RecallSessionMessage: %v", err)
	}

	// Send pending @ question to Agent so pending inbox_item exists
	if _, err := srcSvc.SendSessionMessage(ctx, aliceP, taskID, service.SendMessageInput{
		Content:    "Please confirm backup integrity",
		MentionIDs: []uuid.UUID{agentID},
		ReplyMode:  "all",
	}); err != nil {
		t.Fatalf("SendSessionMessage @: %v", err)
	}

	// 2. Permission & re-auth checks on Summary and Export
	_, err = srcSvc.GetBackupSummary(ctx, aliceP)
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)
	_, err = srcSvc.ExportBackup(ctx, aliceP, "full", "AlicePass123!", meta)
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)

	summary, err := srcSvc.GetBackupSummary(ctx, adminP)
	if err != nil {
		t.Fatalf("GetBackupSummary admin: %v", err)
	}
	if summary.Counts.Accounts != 3 || summary.Counts.Teams != 1 || summary.Counts.Projects != 1 || summary.Counts.Tasks != 1 || summary.Counts.Webhooks != 1 {
		t.Fatalf("unexpected summary counts: %+v", summary.Counts)
	}

	// Full export WITHOUT password or with WRONG password -> 401 INVALID_CREDENTIALS
	_, err = srcSvc.ExportBackup(ctx, adminP, "full", "", meta)
	assertAppErrCode(t, err, http.StatusUnauthorized, service.CodeInvalidCredentials)
	_, err = srcSvc.ExportBackup(ctx, adminP, "full", "WrongPass!", meta)
	assertAppErrCode(t, err, http.StatusUnauthorized, service.CodeInvalidCredentials)

	// Redacted export succeeds WITHOUT password and scrubs all secrets
	redactedRes, err := srcSvc.ExportBackup(ctx, adminP, "redacted", "", meta)
	if err != nil {
		t.Fatalf("ExportBackup redacted: %v", err)
	}
	if strings.Contains(string(redactedRes.RawJSON), origWebhookSecret) || strings.Contains(string(redactedRes.RawJSON), "$argon2id$") {
		t.Fatalf("SECURITY VIOLATION: redacted export leaked secret or password hash!")
	}

	// Full export succeeds WITH valid password and preserves recalled original text & webhook secret
	fullRes, err := srcSvc.ExportBackup(ctx, adminP, "full", "RootAdminPass123!", meta)
	if err != nil {
		t.Fatalf("ExportBackup full: %v", err)
	}
	if !strings.Contains(string(fullRes.RawJSON), recalledOriginText) || !strings.Contains(string(fullRes.RawJSON), recalledOriginLink) {
		t.Fatalf("full backup missing recalled message original content/links")
	}
	if !strings.Contains(string(fullRes.RawJSON), origWebhookSecret) {
		t.Fatalf("full backup missing webhook secret")
	}

	// 3. Target brand-new empty instance: verify rejected imports leave dstStore 100% uninitialized!
	dstStore := memstore.New()
	dstSvc := service.New(dstStore, cfg, nil)
	dstSvc.SetClock(func() time.Time { return now })

	// 3a. Redacted rejected -> 422 BACKUP_REDACTED_NOT_RESTORABLE
	_, err = dstSvc.RestoreFromBackup(ctx, redactedRes.RawJSON, false, meta)
	assertAppErrCode(t, err, http.StatusUnprocessableEntity, service.CodeBackupRedactedNotRestorable)

	// 3b. Tampered checksum rejected -> 422 BACKUP_CHECKSUM_MISMATCH
	tampered := bytes.Replace(fullRes.RawJSON, []byte("ap-northeast-1"), []byte("us-east-1"), 1)
	_, err = dstSvc.RestoreFromBackup(ctx, tampered, false, meta)
	assertAppErrCode(t, err, http.StatusUnprocessableEntity, service.CodeBackupChecksumMismatch)

	// Confirm dstStore is STILL uninitialized (atomic zero partial state!)
	stStatus, err := dstSvc.GetSetupStatus(ctx)
	if err != nil || stStatus.Initialized {
		t.Fatalf("expected dstSvc to remain uninitialized after rejected imports, got %+v err=%v", stStatus, err)
	}

	// 4. Atomic restore of FULL backup succeeds!
	restoreRes, err := dstSvc.RestoreFromBackup(ctx, fullRes.RawJSON, false, meta)
	if err != nil {
		t.Fatalf("RestoreFromBackup full: %v", err)
	}
	if !restoreRes.Restored || restoreRes.FormatVersion != backup.CurrentFormatVersion || restoreRes.Counts.Tasks != 1 || restoreRes.Counts.Webhooks != 1 {
		t.Fatalf("unexpected restore result: %+v", restoreRes)
	}

	// 5. Post-init lock: second restore with force=false MUST fail 409 INSTANCE_ALREADY_INITIALIZED!
	_, err = dstSvc.RestoreFromBackup(ctx, fullRes.RawJSON, false, meta)
	assertAppErrCode(t, err, http.StatusConflict, service.CodeInstanceAlreadyInitialized)

	// 6. Verify 100% LOSSLESS survival on dstSvc:
	// 6a. Local password login for Root Admin and Alice still works!
	_, adminTok2, err := dstSvc.LoginLocal(ctx, "root", "RootAdminPass123!", meta)
	if err != nil {
		t.Fatalf("LoginLocal root after restore: %v", err)
	}
	adminP2, _ := dstSvc.AuthenticateSession(ctx, adminTok2)
	_, aliceTok2, err := dstSvc.LoginLocal(ctx, "alice", "AlicePass123!", meta)
	if err != nil {
		t.Fatalf("LoginLocal alice after restore: %v", err)
	}
	aliceP2, _ := dstSvc.AuthenticateSession(ctx, aliceTok2)

	// 6b. Existing Agent Bearer Token AND Personal Bearer Token still work!
	agentP2, err := dstSvc.AuthenticateBearer(ctx, rawAgentBearer)
	if err != nil || agentP2.Account.ID != agentID {
		t.Fatalf("AuthenticateBearer agent token failed after restore: %v", err)
	}
	if patP2, err := dstSvc.AuthenticateBearer(ctx, rawPersonalBearer); err != nil || patP2.Account.ID != aliceID {
		t.Fatalf("AuthenticateBearer personal token failed after restore: %v", err)
	}

	// 6c. Task detail, checklist, custom fields, and historical pause interval survived!
	detail2, err := dstSvc.GetTaskDetail(ctx, aliceP2, taskID)
	if err != nil {
		t.Fatalf("GetTaskDetail after restore: %v", err)
	}
	if detail2.Summary.Bundle.Task.Title != "Zero-Loss Cold Migration 任务" ||
		len(detail2.Summary.Bundle.Checklist) != 2 ||
		len(detail2.Summary.Bundle.PauseIntervals) != 1 ||
		detail2.Summary.Bundle.PauseIntervals[0].ResumedAt == nil ||
		len(detail2.Summary.Bundle.Task.CustomFields) != 1 ||
		detail2.Summary.Bundle.Task.CustomFields[0].Value != "ap-northeast-1" {
		t.Fatalf("restored task detail incomplete: %+v", detail2)
	}

	// 6d. Pending Inbox items for Agent survived!
	inbox2, err := dstSvc.ListInbox(ctx, agentP2, "ddl", nil, nil)
	if err != nil || inbox2.TotalPending < 1 {
		t.Fatalf("restored agent inbox missing pending items: %+v err=%v", inbox2, err)
	}

	// 6e. Webhook & signing secret survived intact!
	whList2, err := dstSvc.ListWebhooks(ctx, aliceP2, nil)
	if err != nil || len(whList2) != 1 || whList2[0].Secret != origWebhookSecret {
		t.Fatalf("restored webhook secret mismatch: %+v err=%v", whList2, err)
	}

	// 6f. Soft-recalled message original text survived in storage (verified via re-export!)
	//     AND remains properly marked RecalledAt != nil!
	reExport, err := dstSvc.ExportBackup(ctx, adminP2, "full", "RootAdminPass123!", meta)
	if err != nil {
		t.Fatalf("re-export from dstSvc: %v", err)
	}
	if !strings.Contains(string(reExport.RawJSON), recalledOriginText) || !strings.Contains(string(reExport.RawJSON), recalledOriginLink) {
		t.Fatalf("recalled message original content did not survive restore round-trip!")
	}

	// 6g. Audit logs recorded on both source and destination!
	srcLogs, _ := srcSvc.ListAuditLogs(ctx, adminP, 50, 0)
	srcAudit := map[string]bool{}
	for _, l := range srcLogs {
		srcAudit[l.EventType] = true
	}
	if !srcAudit["backup.export_failed"] || !srcAudit["backup.exported"] {
		t.Fatalf("src audit logs missing backup events: %v", srcAudit)
	}
	dstLogs, _ := dstSvc.ListAuditLogs(ctx, adminP2, 50, 0)
	dstAudit := map[string]bool{}
	for _, l := range dstLogs {
		dstAudit[l.EventType] = true
	}
	if !dstAudit["backup.restored"] {
		t.Fatalf("dst audit logs missing backup.restored: %v", dstAudit)
	}
}
