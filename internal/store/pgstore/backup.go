package pgstore

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nosignal0k/flow/internal/backup"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/store"
)

func (s *PGStore) GetBackupSummary(ctx context.Context) (backup.Counts, error) {
	var c backup.Counts
	err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM accounts),
			(SELECT COUNT(*) FROM teams),
			(SELECT COUNT(*) FROM projects),
			(SELECT COUNT(*) FROM tasks),
			(SELECT COUNT(*) FROM session_messages),
			(SELECT COUNT(*) FROM inbox_items),
			(SELECT COUNT(*) FROM webhooks)
	`).Scan(
		&c.Accounts,
		&c.Teams,
		&c.Projects,
		&c.Tasks,
		&c.SessionMessages,
		&c.InboxItems,
		&c.Webhooks,
	)
	return c, err
}

// ExportSnapshot reads all 16 portable tables inside a single REPEATABLE READ READ ONLY transaction
// to guarantee a point-in-time consistent snapshot without blocking writers.
func (s *PGStore) ExportSnapshot(ctx context.Context) (backup.Data, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	})
	if err != nil {
		return backup.Data{}, err
	}
	defer tx.Rollback(ctx)

	var d backup.Data

	// 1. instance_settings
	if err := tx.QueryRow(ctx, `
		SELECT initialized_at, default_timezone, backup_format_ver
		FROM instance_settings WHERE id = 1
	`).Scan(&d.InstanceSettings.InitializedAt, &d.InstanceSettings.DefaultTimezone, &d.InstanceSettings.BackupFormatVer); err != nil {
		return backup.Data{}, mapErr(err)
	}

	// 2. accounts
	rows, err := tx.Query(ctx, `
		SELECT id, kind, username, display_name, email, password_hash, is_global_admin,
		       agent_owner_id, status, locale, theme, created_at, disabled_at
		FROM accounts
		ORDER BY CASE WHEN kind = 'human' THEN 0 ELSE 1 END, created_at ASC, id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.AccountRecord
		if err := rows.Scan(
			&r.ID, &r.Kind, &r.Username, &r.DisplayName, &r.Email, &r.PasswordHash, &r.IsGlobalAdmin,
			&r.AgentOwnerID, &r.Status, &r.Locale, &r.Theme, &r.CreatedAt, &r.DisabledAt,
		); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		d.Accounts = append(d.Accounts, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 3. oauth_identities
	rows, err = tx.Query(ctx, `
		SELECT id, account_id, provider, subject, provider_email, created_at
		FROM oauth_identities ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.OAuthIdentityRecord
		if err := rows.Scan(&r.ID, &r.AccountID, &r.Provider, &r.Subject, &r.ProviderEmail, &r.CreatedAt); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		d.OAuthIdentities = append(d.OAuthIdentities, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 4. invite_links
	rows, err = tx.Query(ctx, `
		SELECT id, token_hash, created_by, note, expires_at, used_by, used_at, revoked_at, created_at
		FROM invite_links ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.InviteLinkRecord
		if err := rows.Scan(&r.ID, &r.TokenHash, &r.CreatedBy, &r.Note, &r.ExpiresAt, &r.UsedBy, &r.UsedAt, &r.RevokedAt, &r.CreatedAt); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		d.InviteLinks = append(d.InviteLinks, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 5. api_tokens
	rows, err = tx.Query(ctx, `
		SELECT id, account_id, name, token_prefix, token_hash, expires_at, last_used_at, revoked_at, created_by, created_at
		FROM api_tokens ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.APITokenRecord
		if err := rows.Scan(&r.ID, &r.AccountID, &r.Name, &r.TokenPrefix, &r.TokenHash, &r.ExpiresAt, &r.LastUsedAt, &r.RevokedAt, &r.CreatedBy, &r.CreatedAt); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		d.APITokens = append(d.APITokens, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 6. teams
	rows, err = tx.Query(ctx, `
		SELECT id, name, timezone, admin_account_id, archived_at, created_at
		FROM teams ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.TeamRecord
		if err := rows.Scan(&r.ID, &r.Name, &r.Timezone, &r.AdminAccountID, &r.ArchivedAt, &r.CreatedAt); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		d.Teams = append(d.Teams, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 7. team_members
	rows, err = tx.Query(ctx, `
		SELECT team_id, account_id, joined_at
		FROM team_members ORDER BY team_id ASC, account_id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.TeamMemberRecord
		if err := rows.Scan(&r.TeamID, &r.AccountID, &r.JoinedAt); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		d.TeamMembers = append(d.TeamMembers, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 8. projects
	rows, err = tx.Query(ctx, `
		SELECT id, team_id, name, description, admin_account_id, archived_at, created_at
		FROM projects ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.ProjectRecord
		if err := rows.Scan(&r.ID, &r.TeamID, &r.Name, &r.Description, &r.AdminAccountID, &r.ArchivedAt, &r.CreatedAt); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		d.Projects = append(d.Projects, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 9. project_members
	rows, err = tx.Query(ctx, `
		SELECT project_id, account_id, joined_at
		FROM project_members ORDER BY project_id ASC, account_id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.ProjectMemberRecord
		if err := rows.Scan(&r.ProjectID, &r.AccountID, &r.JoinedAt); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		d.ProjectMembers = append(d.ProjectMembers, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 10. tasks
	rows, err = tx.Query(ctx, `
		SELECT id, project_id, title, priority, status, paused_from_status,
		       planned_start_date, planned_due_date, start_locked,
		       goal, acceptance_criteria, custom_fields,
		       creator_id, owner_id, last_review_applicant_id, last_review_summary, last_review_links,
		       initial_assign_acked, completed_at, cancelled_at, created_at, updated_at
		FROM tasks ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.TaskRecord
		var startT, dueT time.Time
		var cfRaw, linksRaw []byte
		if err := rows.Scan(
			&r.ID, &r.ProjectID, &r.Title, &r.Priority, &r.Status, &r.PausedFromStatus,
			&startT, &dueT, &r.StartLocked,
			&r.Goal, &r.AcceptanceCriteria, &cfRaw,
			&r.CreatorID, &r.OwnerID, &r.LastReviewApplicantID, &r.LastReviewSummary, &linksRaw,
			&r.InitialAssignAcked, &r.CompletedAt, &r.CancelledAt, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		r.PlannedStartDate = model.DateFromTime(startT)
		r.PlannedDueDate = model.DateFromTime(dueT)
		_ = json.Unmarshal(cfRaw, &r.CustomFields)
		_ = json.Unmarshal(linksRaw, &r.LastReviewLinks)
		d.Tasks = append(d.Tasks, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 11. task_checklist_items
	rows, err = tx.Query(ctx, `
		SELECT id, task_id, title, checked, position, updated_by, updated_at
		FROM task_checklist_items ORDER BY task_id ASC, position ASC, id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.TaskChecklistItemRecord
		if err := rows.Scan(&r.ID, &r.TaskID, &r.Title, &r.Checked, &r.Position, &r.UpdatedBy, &r.UpdatedAt); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		d.TaskChecklistItems = append(d.TaskChecklistItems, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 12. task_members
	rows, err = tx.Query(ctx, `
		SELECT task_id, account_id, role, joined_at
		FROM task_members ORDER BY task_id ASC, account_id ASC, role ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.TaskMemberRecord
		if err := rows.Scan(&r.TaskID, &r.AccountID, &r.Role, &r.JoinedAt); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		d.TaskMembers = append(d.TaskMembers, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 13. task_pause_intervals
	rows, err = tx.Query(ctx, `
		SELECT id, task_id, paused_at, paused_date, resumed_at, resumed_date, paused_by, resumed_by
		FROM task_pause_intervals ORDER BY task_id ASC, paused_at ASC, id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.TaskPauseIntervalRecord
		var pausedDateT time.Time
		var resumedDateT *time.Time
		if err := rows.Scan(&r.ID, &r.TaskID, &r.PausedAt, &pausedDateT, &r.ResumedAt, &resumedDateT, &r.PausedBy, &r.ResumedBy); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		r.PausedDate = model.DateFromTime(pausedDateT)
		if resumedDateT != nil {
			dt := model.DateFromTime(*resumedDateT)
			r.ResumedDate = &dt
		}
		d.TaskPauseIntervals = append(d.TaskPauseIntervals, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 14. session_messages (includes full original content & links even for soft-recalled messages!)
	rows, err = tx.Query(ctx, `
		SELECT id, task_id, seq, kind, reply_mode, parent_message_id,
		       content, links, mentions, event_type, event_payload,
		       sender_id, sender_name_snapshot, sender_kind_snapshot, sender_role_snapshot,
		       resolved_by_id, resolved_by_name_snapshot, resolved_at,
		       recalled_at, recalled_by, created_at
		FROM session_messages ORDER BY task_id ASC, seq ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.SessionMessageRecord
		var linksRaw, mentionsRaw, payloadRaw []byte
		if err := rows.Scan(
			&r.ID, &r.TaskID, &r.Seq, &r.Kind, &r.ReplyMode, &r.ParentMessageID,
			&r.Content, &linksRaw, &mentionsRaw, &r.EventType, &payloadRaw,
			&r.SenderID, &r.SenderNameSnapshot, &r.SenderKindSnapshot, &r.SenderRoleSnapshot,
			&r.ResolvedByID, &r.ResolvedByNameSnapshot, &r.ResolvedAt,
			&r.RecalledAt, &r.RecalledBy, &r.CreatedAt,
		); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		_ = json.Unmarshal(linksRaw, &r.Links)
		_ = json.Unmarshal(mentionsRaw, &r.Mentions)
		if len(payloadRaw) > 0 {
			_ = json.Unmarshal(payloadRaw, &r.EventPayload)
		}
		d.SessionMessages = append(d.SessionMessages, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 15. inbox_items
	rows, err = tx.Query(ctx, `
		SELECT id, task_id, message_id, recipient_id, action_type, requester_id,
		       requester_name_snapshot, status, status_reason, superseded_by_name,
		       created_at, resolved_at
		FROM inbox_items ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.InboxItemRecord
		if err := rows.Scan(
			&r.ID, &r.TaskID, &r.MessageID, &r.RecipientID, &r.ActionType, &r.RequesterID,
			&r.RequesterNameSnapshot, &r.Status, &r.StatusReason, &r.SupersededByName,
			&r.CreatedAt, &r.ResolvedAt,
		); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		d.InboxItems = append(d.InboxItems, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	// 16. webhooks
	rows, err = tx.Query(ctx, `
		SELECT id, account_id, url, secret, events, enabled, created_by, created_at
		FROM webhooks ORDER BY created_at ASC, id ASC
	`)
	if err != nil {
		return backup.Data{}, err
	}
	for rows.Next() {
		var r backup.WebhookRecord
		if err := rows.Scan(&r.ID, &r.AccountID, &r.URL, &r.Secret, &r.Events, &r.Enabled, &r.CreatedBy, &r.CreatedAt); err != nil {
			rows.Close()
			return backup.Data{}, err
		}
		d.Webhooks = append(d.Webhooks, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return backup.Data{}, err
	}

	return backup.NormalizeData(d), nil
}

// RestoreSnapshot atomically restores all 16 portable tables inside a single PostgreSQL transaction.
// When force == false, strictly fails with store.ErrAlreadyInitialized if instance_settings.initialized_at IS NOT NULL.
func (s *PGStore) RestoreSnapshot(ctx context.Context, data backup.Data, force bool) error {
	d := backup.NormalizeData(data)

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// Lock singleton settings row to serialize concurrent setup/restore calls
	var existingInit *time.Time
	if err := tx.QueryRow(ctx, `SELECT initialized_at FROM instance_settings WHERE id = 1 FOR UPDATE`).Scan(&existingInit); err != nil {
		return mapErr(err)
	}
	if existingInit != nil && !force {
		return store.ErrAlreadyInitialized
	}

	// Clean existing rows in strict reverse FK order (transactional, rolls back on any error)
	clearStmts := []string{
		`DELETE FROM security_audit_logs`,
		`DELETE FROM webhook_deliveries`,
		`DELETE FROM webhooks`,
		`DELETE FROM inbox_items`,
		`UPDATE session_messages SET parent_message_id = NULL`,
		`DELETE FROM session_messages`,
		`DELETE FROM task_pause_intervals`,
		`DELETE FROM task_members`,
		`DELETE FROM task_checklist_items`,
		`DELETE FROM tasks`,
		`DELETE FROM project_members`,
		`DELETE FROM projects`,
		`DELETE FROM team_members`,
		`DELETE FROM teams`,
		`DELETE FROM api_tokens`,
		`DELETE FROM web_sessions`,
		`DELETE FROM invite_links`,
		`DELETE FROM oauth_identities`,
		`DELETE FROM accounts WHERE kind = 'agent'`,
		`DELETE FROM accounts`,
	}
	for _, stmt := range clearStmts {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return mapErr(err)
		}
	}

	// 1. accounts (NormalizeData sorts Humans before Agents so agent_owner_id FK is always satisfied)
	for _, a := range d.Accounts {
		if _, err := tx.Exec(ctx, `
			INSERT INTO accounts (
				id, kind, username, display_name, email, password_hash, is_global_admin,
				agent_owner_id, status, locale, theme, created_at, disabled_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		`, a.ID, a.Kind, a.Username, a.DisplayName, a.Email, a.PasswordHash, a.IsGlobalAdmin,
			a.AgentOwnerID, a.Status, a.Locale, a.Theme, a.CreatedAt, a.DisabledAt); err != nil {
			return mapErr(err)
		}
	}

	// 2. oauth_identities
	for _, o := range d.OAuthIdentities {
		if _, err := tx.Exec(ctx, `
			INSERT INTO oauth_identities (id, account_id, provider, subject, provider_email, created_at)
			VALUES ($1,$2,$3,$4,$5,$6)
		`, o.ID, o.AccountID, o.Provider, o.Subject, o.ProviderEmail, o.CreatedAt); err != nil {
			return mapErr(err)
		}
	}

	// 3. invite_links
	for _, inv := range d.InviteLinks {
		if _, err := tx.Exec(ctx, `
			INSERT INTO invite_links (id, token_hash, created_by, note, expires_at, used_by, used_at, revoked_at, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		`, inv.ID, inv.TokenHash, inv.CreatedBy, inv.Note, inv.ExpiresAt, inv.UsedBy, inv.UsedAt, inv.RevokedAt, inv.CreatedAt); err != nil {
			return mapErr(err)
		}
	}

	// 4. api_tokens
	for _, tok := range d.APITokens {
		if _, err := tx.Exec(ctx, `
			INSERT INTO api_tokens (id, account_id, name, token_prefix, token_hash, expires_at, last_used_at, revoked_at, created_by, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		`, tok.ID, tok.AccountID, tok.Name, tok.TokenPrefix, tok.TokenHash, tok.ExpiresAt, tok.LastUsedAt, tok.RevokedAt, tok.CreatedBy, tok.CreatedAt); err != nil {
			return mapErr(err)
		}
	}

	// 5. teams
	for _, t := range d.Teams {
		if _, err := tx.Exec(ctx, `
			INSERT INTO teams (id, name, timezone, admin_account_id, archived_at, created_at)
			VALUES ($1,$2,$3,$4,$5,$6)
		`, t.ID, t.Name, t.Timezone, t.AdminAccountID, t.ArchivedAt, t.CreatedAt); err != nil {
			return mapErr(err)
		}
	}

	// 6. team_members
	for _, tm := range d.TeamMembers {
		if _, err := tx.Exec(ctx, `
			INSERT INTO team_members (team_id, account_id, joined_at)
			VALUES ($1,$2,$3)
		`, tm.TeamID, tm.AccountID, tm.JoinedAt); err != nil {
			return mapErr(err)
		}
	}

	// 7. projects
	for _, p := range d.Projects {
		if _, err := tx.Exec(ctx, `
			INSERT INTO projects (id, team_id, name, description, admin_account_id, archived_at, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
		`, p.ID, p.TeamID, p.Name, p.Description, p.AdminAccountID, p.ArchivedAt, p.CreatedAt); err != nil {
			return mapErr(err)
		}
	}

	// 8. project_members
	for _, pm := range d.ProjectMembers {
		if _, err := tx.Exec(ctx, `
			INSERT INTO project_members (project_id, account_id, joined_at)
			VALUES ($1,$2,$3)
		`, pm.ProjectID, pm.AccountID, pm.JoinedAt); err != nil {
			return mapErr(err)
		}
	}

	// 9. tasks
	for _, t := range d.Tasks {
		cfRaw, _ := json.Marshal(t.CustomFields)
		linksRaw, _ := json.Marshal(t.LastReviewLinks)
		if _, err := tx.Exec(ctx, `
			INSERT INTO tasks (
				id, project_id, title, priority, status, paused_from_status,
				planned_start_date, planned_due_date, start_locked,
				goal, acceptance_criteria, custom_fields,
				creator_id, owner_id, last_review_applicant_id, last_review_summary, last_review_links,
				initial_assign_acked, completed_at, cancelled_at, created_at, updated_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)
		`, t.ID, t.ProjectID, t.Title, t.Priority, t.Status, t.PausedFromStatus,
			t.PlannedStartDate.String(), t.PlannedDueDate.String(), t.StartLocked,
			t.Goal, t.AcceptanceCriteria, cfRaw,
			t.CreatorID, t.OwnerID, t.LastReviewApplicantID, t.LastReviewSummary, linksRaw,
			t.InitialAssignAcked, t.CompletedAt, t.CancelledAt, t.CreatedAt, t.UpdatedAt); err != nil {
			return mapErr(err)
		}
	}

	// 10. task_checklist_items
	for _, cl := range d.TaskChecklistItems {
		if _, err := tx.Exec(ctx, `
			INSERT INTO task_checklist_items (id, task_id, title, checked, position, updated_by, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
		`, cl.ID, cl.TaskID, cl.Title, cl.Checked, cl.Position, cl.UpdatedBy, cl.UpdatedAt); err != nil {
			return mapErr(err)
		}
	}

	// 11. task_members
	for _, tm := range d.TaskMembers {
		if _, err := tx.Exec(ctx, `
			INSERT INTO task_members (task_id, account_id, role, joined_at)
			VALUES ($1,$2,$3,$4)
		`, tm.TaskID, tm.AccountID, tm.Role, tm.JoinedAt); err != nil {
			return mapErr(err)
		}
	}

	// 12. task_pause_intervals
	for _, pi := range d.TaskPauseIntervals {
		var resumedDate *string
		if pi.ResumedDate != nil {
			s := pi.ResumedDate.String()
			resumedDate = &s
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO task_pause_intervals (id, task_id, paused_at, paused_date, resumed_at, resumed_date, paused_by, resumed_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		`, pi.ID, pi.TaskID, pi.PausedAt, pi.PausedDate.String(), pi.ResumedAt, resumedDate, pi.PausedBy, pi.ResumedBy); err != nil {
			return mapErr(err)
		}
	}

	// 13. session_messages (2-pass for parent_message_id so any parent/child ordering works cleanly!)
	for _, m := range d.SessionMessages {
		linksRaw, _ := json.Marshal(m.Links)
		mentionsRaw, _ := json.Marshal(m.Mentions)
		var payloadRaw []byte
		if m.EventPayload != nil {
			payloadRaw, _ = json.Marshal(m.EventPayload)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO session_messages (
				id, task_id, seq, kind, reply_mode, parent_message_id,
				content, links, mentions, event_type, event_payload,
				sender_id, sender_name_snapshot, sender_kind_snapshot, sender_role_snapshot,
				resolved_by_id, resolved_by_name_snapshot, resolved_at,
				recalled_at, recalled_by, created_at
			) VALUES ($1,$2,$3,$4,$5,NULL,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		`, m.ID, m.TaskID, m.Seq, m.Kind, m.ReplyMode,
			m.Content, linksRaw, mentionsRaw, m.EventType, payloadRaw,
			m.SenderID, m.SenderNameSnapshot, m.SenderKindSnapshot, m.SenderRoleSnapshot,
			m.ResolvedByID, m.ResolvedByNameSnapshot, m.ResolvedAt,
			m.RecalledAt, m.RecalledBy, m.CreatedAt); err != nil {
			return mapErr(err)
		}
	}
	for _, m := range d.SessionMessages {
		if m.ParentMessageID != nil {
			if _, err := tx.Exec(ctx, `UPDATE session_messages SET parent_message_id = $2 WHERE id = $1`, m.ID, m.ParentMessageID); err != nil {
				return mapErr(err)
			}
		}
	}

	// 14. inbox_items
	for _, it := range d.InboxItems {
		if _, err := tx.Exec(ctx, `
			INSERT INTO inbox_items (
				id, task_id, message_id, recipient_id, action_type, requester_id,
				requester_name_snapshot, status, status_reason, superseded_by_name,
				created_at, resolved_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		`, it.ID, it.TaskID, it.MessageID, it.RecipientID, it.ActionType, it.RequesterID,
			it.RequesterNameSnapshot, it.Status, it.StatusReason, it.SupersededByName,
			it.CreatedAt, it.ResolvedAt); err != nil {
			return mapErr(err)
		}
	}

	// 15. webhooks
	for _, wh := range d.Webhooks {
		if _, err := tx.Exec(ctx, `
			INSERT INTO webhooks (id, account_id, url, secret, events, enabled, created_by, created_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		`, wh.ID, wh.AccountID, wh.URL, wh.Secret, wh.Events, wh.Enabled, wh.CreatedBy, wh.CreatedAt); err != nil {
			return mapErr(err)
		}
	}

	// 16. instance_settings
	if _, err := tx.Exec(ctx, `
		UPDATE instance_settings
		SET initialized_at = $1, default_timezone = $2, backup_format_ver = $3
		WHERE id = 1
	`, d.InstanceSettings.InitializedAt, d.InstanceSettings.DefaultTimezone, d.InstanceSettings.BackupFormatVer); err != nil {
		return mapErr(err)
	}

	return tx.Commit(ctx)
}
