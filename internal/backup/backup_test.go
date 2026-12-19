package backup

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
)

func sampleBackupData() Data {
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	adminID := uuid.New()
	agentID := uuid.New()
	teamID := uuid.New()
	projID := uuid.New()
	taskID := uuid.New()
	msg1ID := uuid.New()
	msg2ID := uuid.New()
	pwHash := "$argon2id$v=19$m=65536,t=3,p=2$salt$hash"
	email := "admin@example.com"

	return Data{
		InstanceSettings: InstanceSettingsRecord{
			InitializedAt:   &now,
			DefaultTimezone: "Asia/Shanghai",
			BackupFormatVer: 1,
		},
		Accounts: []AccountRecord{
			// Put Agent before Human intentionally to verify NormalizeData sorts Human first!
			{
				ID:            agentID,
				Kind:          model.AccountKindAgent,
				Username:      "bot",
				DisplayName:   "Bot",
				IsGlobalAdmin: false,
				AgentOwnerID:  &adminID,
				Status:        model.AccountStatusActive,
				Locale:        model.LocaleEnUS,
				Theme:         model.ThemeDark,
				CreatedAt:     now.Add(time.Second),
			},
			{
				ID:            adminID,
				Kind:          model.AccountKindHuman,
				Username:      "admin",
				DisplayName:   "Admin",
				Email:         &email,
				PasswordHash:  &pwHash,
				IsGlobalAdmin: true,
				Status:        model.AccountStatusActive,
				Locale:        model.LocaleZhCN,
				Theme:         model.ThemeSystem,
				CreatedAt:     now,
			},
		},
		OAuthIdentities: []OAuthIdentityRecord{{
			ID:        uuid.New(),
			AccountID: adminID,
			Provider:  model.OAuthProviderGitHub,
			Subject:   "gh-12345",
			CreatedAt: now,
		}},
		InviteLinks: []InviteLinkRecord{{
			ID:        uuid.New(),
			TokenHash: "sha256-invite-hash",
			CreatedBy: adminID,
			Note:      "Invite 1",
			ExpiresAt: now.Add(24 * time.Hour),
			CreatedAt: now,
		}},
		APITokens: []APITokenRecord{{
			ID:          uuid.New(),
			AccountID:   agentID,
			Name:        "Agent Key",
			TokenPrefix: "flow_agt_abcd",
			TokenHash:   "sha256-token-hash",
			CreatedBy:   adminID,
			CreatedAt:   now,
		}},
		Teams: []TeamRecord{{
			ID:             teamID,
			Name:           "Core & Infra",
			Timezone:       "Asia/Shanghai",
			AdminAccountID: adminID,
			CreatedAt:      now,
		}},
		TeamMembers: []TeamMemberRecord{
			{TeamID: teamID, AccountID: adminID, JoinedAt: now},
			{TeamID: teamID, AccountID: agentID, JoinedAt: now},
		},
		Projects: []ProjectRecord{{
			ID:             projID,
			TeamID:         teamID,
			Name:           "flow",
			AdminAccountID: adminID,
			CreatedAt:      now,
		}},
		ProjectMembers: []ProjectMemberRecord{
			{ProjectID: projID, AccountID: adminID, JoinedAt: now},
			{ProjectID: projID, AccountID: agentID, JoinedAt: now},
		},
		Tasks: []TaskRecord{{
			ID:               taskID,
			ProjectID:        projID,
			Title:            "Migrate to New VPS",
			Priority:         model.TaskPriorityP1,
			Status:           model.TaskStatusInProgress,
			PlannedStartDate: model.MustParseDate("2026-12-19"),
			PlannedDueDate:   model.MustParseDate("2026-12-25"),
			StartLocked:      true,
			Goal:             "Zero data loss",
			CreatorID:        adminID,
			OwnerID:          agentID,
			CreatedAt:        now,
			UpdatedAt:        now,
		}},
		TaskMembers: []TaskMemberRecord{
			{TaskID: taskID, AccountID: adminID, Role: model.CardRoleCreator, JoinedAt: now},
			{TaskID: taskID, AccountID: agentID, Role: model.CardRoleOwner, JoinedAt: now},
		},
		SessionMessages: []SessionMessageRecord{
			{
				ID:                 msg1ID,
				TaskID:             taskID,
				Seq:                1,
				Kind:               model.MessageKindPlain,
				ReplyMode:          model.ReplyModeNone,
				Content:            "Recalled original text with 中文 & <angle>",
				Links:              []string{"https://example.com/a?x=1&y=2"},
				SenderID:           &adminID,
				SenderNameSnapshot: "Admin",
				SenderKindSnapshot: model.SenderKindHuman,
				SenderRoleSnapshot: model.SenderRoleCreator,
				RecalledAt:         &now,
				RecalledBy:         &adminID,
				CreatedAt:          now,
			},
			{
				ID:                 msg2ID,
				TaskID:             taskID,
				Seq:                2,
				Kind:               model.MessageKindQuestion,
				ReplyMode:          model.ReplyModeAll,
				Content:            "Ready?",
				SenderID:           &adminID,
				SenderNameSnapshot: "Admin",
				SenderKindSnapshot: model.SenderKindHuman,
				SenderRoleSnapshot: model.SenderRoleCreator,
				CreatedAt:          now.Add(time.Minute),
			},
		},
		InboxItems: []InboxItemRecord{{
			ID:                    uuid.New(),
			TaskID:                taskID,
			MessageID:             msg2ID,
			RecipientID:           agentID,
			ActionType:            model.InboxActionReply,
			RequesterID:           &adminID,
			RequesterNameSnapshot: "Admin",
			Status:                model.InboxStatusPending,
			CreatedAt:             now.Add(time.Minute),
		}},
		Webhooks: []WebhookRecord{{
			ID:        uuid.New(),
			AccountID: agentID,
			URL:       "https://hooks.example.com/flow",
			Secret:    "whsec_supersecretvalue",
			Events:    []string{"inbox.item_created"},
			Enabled:   true,
			CreatedBy: adminID,
			CreatedAt: now,
		}},
	}
}

func TestBuildParseValidateChecksumRedactionAndVersionErrors(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	d := sampleBackupData()

	// 1. Full export -> indented UTF-8 JSON (no HTML escaping of & or <), valid checksum, Human sorted before Agent
	env, rawFull, err := BuildBackup(d, ModeFull, "1.0.0", now)
	if err != nil {
		t.Fatalf("BuildBackup full: %v", err)
	}
	if !strings.Contains(string(rawFull), "Core & Infra") || !strings.Contains(string(rawFull), "Recalled original text with 中文 & <angle>") {
		t.Fatalf("expected unescaped readable UTF-8 JSON, got:\n%s", string(rawFull))
	}
	if env.Data.Accounts[0].Kind != model.AccountKindHuman || env.Data.Accounts[1].Kind != model.AccountKindAgent {
		t.Fatalf("expected human accounts sorted before agent accounts for FK safety")
	}
	if env.Counts.Accounts != 2 || env.Counts.Tasks != 1 || env.Counts.SessionMessages != 2 || env.Counts.InboxItems != 1 || env.Counts.Webhooks != 1 {
		t.Fatalf("unexpected counts: %+v", env.Counts)
	}

	// ParseAndValidate succeeds on full backup (even after whitespace reformatting!)
	var compacted bytes.Buffer
	_ = json.Compact(&compacted, rawFull)
	parsed, err := ParseAndValidateForRestore(compacted.Bytes())
	if err != nil {
		t.Fatalf("ParseAndValidateForRestore failed: %v", err)
	}
	if parsed.Data.Webhooks[0].Secret != "whsec_supersecretvalue" || parsed.Data.SessionMessages[0].Content != "Recalled original text with 中文 & <angle>" {
		t.Fatalf("parsed data mismatch: %+v", parsed.Data)
	}

	// 2. Tamper detection -> ErrChecksumMismatch
	tampered := bytes.Replace(rawFull, []byte("Zero data loss"), []byte("Zero data lost"), 1)
	if _, err := ParseAndValidateForRestore(tampered); !errors.Is(err, ErrChecksumMismatch) {
		t.Fatalf("expected ErrChecksumMismatch on tampered JSON, got: %v", err)
	}

	// 3. Redacted backup scrubs secrets/hashes and is rejected on restore with ErrRedactedNotRestorable
	_, rawRedacted, err := BuildBackup(d, ModeRedacted, "1.0.0", now)
	if err != nil {
		t.Fatalf("BuildBackup redacted: %v", err)
	}
	for _, secret := range []string{"$argon2id$", "sha256-invite-hash", "sha256-token-hash", "whsec_supersecretvalue", "gh-12345"} {
		if strings.Contains(string(rawRedacted), secret) {
			t.Fatalf("SECURITY VIOLATION: redacted backup leaked %q!", secret)
		}
	}
	if !strings.Contains(string(rawRedacted), "Recalled original text with 中文 & <angle>") {
		t.Fatalf("redacted backup should keep readable conversation text")
	}
	if _, err := ParseAndValidateForRestore(rawRedacted); !errors.Is(err, ErrRedactedNotRestorable) {
		t.Fatalf("expected ErrRedactedNotRestorable on redacted import, got: %v", err)
	}

	// 4. Unsupported future version -> ErrVersionUnsupported
	futureRaw := bytes.Replace(rawFull, []byte(`"format_version": 1`), []byte(`"format_version": 99`), 1)
	if _, err := ParseAndValidateForRestore(futureRaw); !errors.Is(err, ErrVersionUnsupported) {
		t.Fatalf("expected ErrVersionUnsupported on v99, got: %v", err)
	}

	// 5. Referential integrity violation (e.g. broken team FK with freshly signed checksum) -> ErrInvalidBackup
	broken := sampleBackupData()
	broken.Projects[0].TeamID = uuid.New()
	_, rawBroken, err := BuildBackup(broken, ModeFull, "1.0.0", now)
	if err != nil {
		t.Fatalf("BuildBackup broken: %v", err)
	}
	if _, err := ParseAndValidateForRestore(rawBroken); !errors.Is(err, ErrInvalidBackup) {
		t.Fatalf("expected ErrInvalidBackup for broken FK, got: %v", err)
	}
}
