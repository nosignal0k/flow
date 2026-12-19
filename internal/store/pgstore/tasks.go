package pgstore

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/store"
)

const autoStartAdvisoryLockID int64 = 71042001

func scanTaskRow(row pgx.Row) (model.Task, error) {
	var t model.Task
	var startT, dueT time.Time
	var customRaw, reviewLinksRaw []byte
	var pausedFrom *string
	err := row.Scan(
		&t.ID, &t.ProjectID, &t.Title, &t.Priority, &t.Status, &pausedFrom,
		&startT, &dueT, &t.StartLocked, &t.Goal, &t.AcceptanceCriteria, &customRaw,
		&t.CreatorID, &t.OwnerID, &t.LastReviewApplicantID, &t.LastReviewSummary, &reviewLinksRaw,
		&t.InitialAssignAcked, &t.CompletedAt, &t.CancelledAt, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return model.Task{}, mapErr(err)
	}
	if pausedFrom != nil {
		st := model.TaskStatus(*pausedFrom)
		t.PausedFromStatus = &st
	}
	t.PlannedStartDate = model.DateFromTime(startT.UTC())
	t.PlannedDueDate = model.DateFromTime(dueT.UTC())
	t.CustomFields = []model.CustomField{}
	if len(customRaw) > 0 {
		_ = json.Unmarshal(customRaw, &t.CustomFields)
	}
	t.LastReviewLinks = []string{}
	if len(reviewLinksRaw) > 0 {
		_ = json.Unmarshal(reviewLinksRaw, &t.LastReviewLinks)
	}
	return t, nil
}

func appendMessagesTx(ctx context.Context, tx pgx.Tx, taskID uuid.UUID, msgs []model.SessionMessage) error {
	if len(msgs) == 0 {
		return nil
	}
	// Lock task row to guarantee strictly monotonic per-task seq under concurrency
	var lockedID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM tasks WHERE id = $1 FOR UPDATE`, taskID).Scan(&lockedID); err != nil {
		return mapErr(err)
	}
	var maxSeq int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(seq), 0) FROM session_messages WHERE task_id = $1`, taskID).Scan(&maxSeq); err != nil {
		return err
	}

	for _, msg := range msgs {
		maxSeq++
		linksJSON, _ := json.Marshal(nonNilSlice(msg.Links))
		mentionsJSON, _ := json.Marshal(nonNilMentions(msg.Mentions))
		var payloadJSON []byte
		if msg.EventPayload != nil {
			payloadJSON, _ = json.Marshal(msg.EventPayload)
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO session_messages (
				id, task_id, seq, kind, reply_mode, parent_message_id, content, links, mentions,
				event_type, event_payload, sender_id, sender_name_snapshot, sender_kind_snapshot,
				sender_role_snapshot, resolved_by_id, resolved_by_name_snapshot, resolved_at,
				recalled_at, recalled_by, created_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)
		`, msg.ID, taskID, maxSeq, msg.Kind, msg.ReplyMode, msg.ParentMessageID, msg.Content,
			linksJSON, mentionsJSON, msg.EventType, payloadJSON, msg.SenderID,
			msg.SenderNameSnapshot, msg.SenderKindSnapshot, msg.SenderRoleSnapshot,
			msg.ResolvedByID, msg.ResolvedByNameSnapshot, msg.ResolvedAt,
			msg.RecalledAt, msg.RecalledBy, msg.CreatedAt)
		if err != nil {
			return mapErr(err)
		}
	}
	return nil
}

func insertInboxItemsTx(ctx context.Context, tx pgx.Tx, items []model.InboxItem) error {
	for _, it := range items {
		_, err := tx.Exec(ctx, `
			INSERT INTO inbox_items (
				id, task_id, message_id, recipient_id, action_type, requester_id,
				requester_name_snapshot, status, status_reason, superseded_by_name, created_at, resolved_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		`, it.ID, it.TaskID, it.MessageID, it.RecipientID, it.ActionType, it.RequesterID,
			it.RequesterNameSnapshot, it.Status, it.StatusReason, it.SupersededByName, it.CreatedAt, it.ResolvedAt)
		if err != nil {
			return mapErr(err)
		}
	}
	return nil
}

func nonNilSlice(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func nonNilMentions(in []model.MessageMention) []model.MessageMention {
	if in == nil {
		return []model.MessageMention{}
	}
	return in
}

func nonNilCustomFields(in []model.CustomField) []model.CustomField {
	if in == nil {
		return []model.CustomField{}
	}
	return in
}

func (s *PGStore) CreateTask(ctx context.Context, task model.Task, members []store.TaskMemberRow, checklist []model.TaskChecklistItem, initialMessages []model.SessionMessage, initialInbox []model.InboxItem) (model.Task, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Task{}, err
	}
	defer tx.Rollback(ctx)

	customJSON, _ := json.Marshal(nonNilCustomFields(task.CustomFields))
	linksJSON, _ := json.Marshal(nonNilSlice(task.LastReviewLinks))

	_, err = tx.Exec(ctx, `
		INSERT INTO tasks (
			id, project_id, title, priority, status, paused_from_status,
			planned_start_date, planned_due_date, start_locked, goal, acceptance_criteria, custom_fields,
			creator_id, owner_id, last_review_applicant_id, last_review_summary, last_review_links,
			initial_assign_acked, completed_at, cancelled_at, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22)
	`, task.ID, task.ProjectID, task.Title, task.Priority, task.Status, task.PausedFromStatus,
		task.PlannedStartDate.String(), task.PlannedDueDate.String(), task.StartLocked,
		task.Goal, task.AcceptanceCriteria, customJSON,
		task.CreatorID, task.OwnerID, task.LastReviewApplicantID, task.LastReviewSummary, linksJSON,
		task.InitialAssignAcked, task.CompletedAt, task.CancelledAt, task.CreatedAt, task.UpdatedAt)
	if err != nil {
		return model.Task{}, mapErr(err)
	}

	for _, m := range members {
		if _, err := tx.Exec(ctx, `
			INSERT INTO task_members (task_id, account_id, role, joined_at)
			VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING
		`, task.ID, m.AccountID, m.Role, m.JoinedAt); err != nil {
			return model.Task{}, mapErr(err)
		}
	}

	for _, item := range checklist {
		if _, err := tx.Exec(ctx, `
			INSERT INTO task_checklist_items (id, task_id, title, checked, position, updated_by, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
		`, item.ID, task.ID, item.Title, item.Checked, item.Position, item.UpdatedBy, item.UpdatedAt); err != nil {
			return model.Task{}, mapErr(err)
		}
	}

	if err := appendMessagesTx(ctx, tx, task.ID, initialMessages); err != nil {
		return model.Task{}, err
	}
	if err := insertInboxItemsTx(ctx, tx, initialInbox); err != nil {
		return model.Task{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return model.Task{}, err
	}
	return task, nil
}

func (s *PGStore) loadTaskExtras(ctx context.Context, taskID uuid.UUID) ([]model.TaskMember, []model.TaskChecklistItem, []model.TaskPauseInterval, error) {
	// Members grouped per account
	mRows, err := s.pool.Query(ctx, `
		SELECT tm.account_id, a.username, a.display_name, a.kind, a.status, tm.role, tm.joined_at
		FROM task_members tm
		JOIN accounts a ON a.id = tm.account_id
		WHERE tm.task_id = $1
		ORDER BY tm.joined_at ASC, tm.role ASC
	`, taskID)
	if err != nil {
		return nil, nil, nil, err
	}
	defer mRows.Close()

	memberMap := make(map[uuid.UUID]*model.TaskMember)
	memberOrder := make([]uuid.UUID, 0)
	for mRows.Next() {
		var accID uuid.UUID
		var username, displayName string
		var kind model.AccountKind
		var status model.AccountStatus
		var role model.CardRole
		var joinedAt time.Time
		if err := mRows.Scan(&accID, &username, &displayName, &kind, &status, &role, &joinedAt); err != nil {
			return nil, nil, nil, err
		}
		tm, exists := memberMap[accID]
		if !exists {
			tm = &model.TaskMember{
				TaskID:      taskID,
				AccountID:   accID,
				Username:    username,
				DisplayName: displayName,
				Kind:        kind,
				Status:      status,
				Roles:       []model.CardRole{role},
				JoinedAt:    joinedAt,
			}
			memberMap[accID] = tm
			memberOrder = append(memberOrder, accID)
		} else {
			tm.Roles = append(tm.Roles, role)
			if joinedAt.Before(tm.JoinedAt) {
				tm.JoinedAt = joinedAt
			}
		}
	}
	if err := mRows.Err(); err != nil {
		return nil, nil, nil, err
	}
	members := make([]model.TaskMember, 0, len(memberOrder))
	for _, id := range memberOrder {
		members = append(members, *memberMap[id])
	}

	// Checklist
	cRows, err := s.pool.Query(ctx, `
		SELECT id, task_id, title, checked, position, updated_by, updated_at
		FROM task_checklist_items
		WHERE task_id = $1
		ORDER BY position ASC
	`, taskID)
	if err != nil {
		return nil, nil, nil, err
	}
	defer cRows.Close()
	checklist := make([]model.TaskChecklistItem, 0)
	for cRows.Next() {
		var it model.TaskChecklistItem
		if err := cRows.Scan(&it.ID, &it.TaskID, &it.Title, &it.Checked, &it.Position, &it.UpdatedBy, &it.UpdatedAt); err != nil {
			return nil, nil, nil, err
		}
		checklist = append(checklist, it)
	}
	if err := cRows.Err(); err != nil {
		return nil, nil, nil, err
	}

	// Pause intervals
	pRows, err := s.pool.Query(ctx, `
		SELECT id, task_id, paused_at, paused_date, resumed_at, resumed_date, paused_by, resumed_by
		FROM task_pause_intervals
		WHERE task_id = $1
		ORDER BY paused_at ASC
	`, taskID)
	if err != nil {
		return nil, nil, nil, err
	}
	defer pRows.Close()
	pauses := make([]model.TaskPauseInterval, 0)
	for pRows.Next() {
		var pi model.TaskPauseInterval
		var pausedD time.Time
		var resumedD *time.Time
		if err := pRows.Scan(&pi.ID, &pi.TaskID, &pi.PausedAt, &pausedD, &pi.ResumedAt, &resumedD, &pi.PausedBy, &pi.ResumedBy); err != nil {
			return nil, nil, nil, err
		}
		pi.PausedDate = model.DateFromTime(pausedD.UTC())
		if resumedD != nil {
			d := model.DateFromTime(resumedD.UTC())
			pi.ResumedDate = &d
		}
		pauses = append(pauses, pi)
	}
	return members, checklist, pauses, pRows.Err()
}

func (s *PGStore) GetTaskBundle(ctx context.Context, taskID uuid.UUID) (store.TaskBundle, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, project_id, title, priority, status, paused_from_status,
		       planned_start_date, planned_due_date, start_locked, goal, acceptance_criteria, custom_fields,
		       creator_id, owner_id, last_review_applicant_id, last_review_summary, last_review_links,
		       initial_assign_acked, completed_at, cancelled_at, created_at, updated_at
		FROM tasks WHERE id = $1
	`, taskID)
	task, err := scanTaskRow(row)
	if err != nil {
		return store.TaskBundle{}, err
	}
	proj, err := s.GetProject(ctx, task.ProjectID)
	if err != nil {
		return store.TaskBundle{}, err
	}
	team, err := s.GetTeam(ctx, proj.TeamID)
	if err != nil {
		return store.TaskBundle{}, err
	}
	var creatorName, ownerName string
	_ = s.pool.QueryRow(ctx, `SELECT display_name FROM accounts WHERE id = $1`, task.CreatorID).Scan(&creatorName)
	_ = s.pool.QueryRow(ctx, `SELECT display_name FROM accounts WHERE id = $1`, task.OwnerID).Scan(&ownerName)

	members, checklist, pauses, err := s.loadTaskExtras(ctx, taskID)
	if err != nil {
		return store.TaskBundle{}, err
	}
	return store.TaskBundle{
		Task:           task,
		Team:           team,
		Project:        proj,
		CreatorName:    creatorName,
		OwnerName:      ownerName,
		Members:        members,
		Checklist:      checklist,
		PauseIntervals: pauses,
	}, nil
}

func (s *PGStore) ListAccessibleTasks(ctx context.Context, viewerID uuid.UUID, isGlobalAdmin bool, filter store.TaskQueryFilter) ([]store.TaskBundle, error) {
	var conds []string
	var args []any
	argIdx := 1

	if !isGlobalAdmin {
		conds = append(conds, fmt.Sprintf(`(
			t.admin_account_id = $%d OR p.admin_account_id = $%d OR EXISTS (
				SELECT 1 FROM task_members tm WHERE tm.task_id = tk.id AND tm.account_id = $%d
			)
		)`, argIdx, argIdx, argIdx))
		args = append(args, viewerID)
		argIdx++
	}
	if filter.TeamID != nil {
		conds = append(conds, fmt.Sprintf("p.team_id = $%d", argIdx))
		args = append(args, *filter.TeamID)
		argIdx++
	}
	if filter.ProjectID != nil {
		conds = append(conds, fmt.Sprintf("tk.project_id = $%d", argIdx))
		args = append(args, *filter.ProjectID)
		argIdx++
	}
	if filter.Priority != nil {
		conds = append(conds, fmt.Sprintf("tk.priority = $%d", argIdx))
		args = append(args, *filter.Priority)
		argIdx++
	}
	if filter.Status != nil {
		conds = append(conds, fmt.Sprintf("tk.status = $%d", argIdx))
		args = append(args, *filter.Status)
		argIdx++
	}
	if filter.MemberID != nil {
		conds = append(conds, fmt.Sprintf("EXISTS (SELECT 1 FROM task_members tm WHERE tm.task_id = tk.id AND tm.account_id = $%d)", argIdx))
		args = append(args, *filter.MemberID)
		argIdx++
	}

	orderBy := "tk.created_at DESC"
	if q := strings.TrimSpace(filter.SearchQ); q != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
		likeArg := "%" + escaped + "%"
		conds = append(conds, fmt.Sprintf("(tk.title ILIKE $%d ESCAPE '\\' OR similarity(tk.title, $%d) > 0.15)", argIdx, argIdx+1))
		orderBy = fmt.Sprintf("similarity(tk.title, $%d) DESC, tk.updated_at DESC", argIdx+1)
		args = append(args, likeArg, q)
		argIdx += 2
	}

	query := `
		SELECT tk.id, tk.project_id, tk.title, tk.priority, tk.status, tk.paused_from_status,
		       tk.planned_start_date, tk.planned_due_date, tk.start_locked, tk.goal, tk.acceptance_criteria, tk.custom_fields,
		       tk.creator_id, tk.owner_id, tk.last_review_applicant_id, tk.last_review_summary, tk.last_review_links,
		       tk.initial_assign_acked, tk.completed_at, tk.cancelled_at, tk.created_at, tk.updated_at,
		       t.id, t.name, t.timezone, t.admin_account_id,
		       p.id, p.name, p.admin_account_id,
		       COALESCE(ca.display_name, ''), COALESCE(oa.display_name, '')
		FROM tasks tk
		JOIN projects p ON p.id = tk.project_id
		JOIN teams t ON t.id = p.team_id
		LEFT JOIN accounts ca ON ca.id = tk.creator_id
		LEFT JOIN accounts oa ON oa.id = tk.owner_id`
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += " ORDER BY " + orderBy

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	bundles := make([]store.TaskBundle, 0)
	for rows.Next() {
		var tk model.Task
		var startT, dueT time.Time
		var customRaw, reviewLinksRaw []byte
		var pausedFrom *string
		var team model.Team
		var proj model.Project
		var creatorName, ownerName string

		if err := rows.Scan(
			&tk.ID, &tk.ProjectID, &tk.Title, &tk.Priority, &tk.Status, &pausedFrom,
			&startT, &dueT, &tk.StartLocked, &tk.Goal, &tk.AcceptanceCriteria, &customRaw,
			&tk.CreatorID, &tk.OwnerID, &tk.LastReviewApplicantID, &tk.LastReviewSummary, &reviewLinksRaw,
			&tk.InitialAssignAcked, &tk.CompletedAt, &tk.CancelledAt, &tk.CreatedAt, &tk.UpdatedAt,
			&team.ID, &team.Name, &team.Timezone, &team.AdminAccountID,
			&proj.ID, &proj.Name, &proj.AdminAccountID,
			&creatorName, &ownerName,
		); err != nil {
			return nil, err
		}
		if pausedFrom != nil {
			st := model.TaskStatus(*pausedFrom)
			tk.PausedFromStatus = &st
		}
		tk.PlannedStartDate = model.DateFromTime(startT.UTC())
		tk.PlannedDueDate = model.DateFromTime(dueT.UTC())
		tk.CustomFields = []model.CustomField{}
		if len(customRaw) > 0 {
			_ = json.Unmarshal(customRaw, &tk.CustomFields)
		}
		tk.LastReviewLinks = []string{}
		if len(reviewLinksRaw) > 0 {
			_ = json.Unmarshal(reviewLinksRaw, &tk.LastReviewLinks)
		}
		proj.TeamID = team.ID
		proj.TeamName = team.Name
		bundles = append(bundles, store.TaskBundle{
			Task:        tk,
			Team:        team,
			Project:     proj,
			CreatorName: creatorName,
			OwnerName:   ownerName,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range bundles {
		members, checklist, pauses, err := s.loadTaskExtras(ctx, bundles[i].Task.ID)
		if err != nil {
			return nil, err
		}
		bundles[i].Members = members
		bundles[i].Checklist = checklist
		bundles[i].PauseIntervals = pauses
	}
	return bundles, nil
}

func (s *PGStore) UpdateTaskFields(ctx context.Context, task model.Task, events []model.SessionMessage) (model.Task, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Task{}, err
	}
	defer tx.Rollback(ctx)

	customJSON, _ := json.Marshal(nonNilCustomFields(task.CustomFields))
	ct, err := tx.Exec(ctx, `
		UPDATE tasks
		SET title = $2, priority = $3, status = $4,
		    planned_start_date = $5, planned_due_date = $6, start_locked = $7,
		    goal = $8, acceptance_criteria = $9, custom_fields = $10, updated_at = $11
		WHERE id = $1
	`, task.ID, task.Title, task.Priority, task.Status,
		task.PlannedStartDate.String(), task.PlannedDueDate.String(), task.StartLocked,
		task.Goal, task.AcceptanceCriteria, customJSON, task.UpdatedAt)
	if err != nil {
		return model.Task{}, mapErr(err)
	}
	if ct.RowsAffected() == 0 {
		return model.Task{}, store.ErrNotFound
	}
	if err := appendMessagesTx(ctx, tx, task.ID, events); err != nil {
		return model.Task{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Task{}, err
	}
	return task, nil
}

func (s *PGStore) AddChecklistItem(ctx context.Context, item model.TaskChecklistItem, event model.SessionMessage) (model.TaskChecklistItem, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.TaskChecklistItem{}, err
	}
	defer tx.Rollback(ctx)

	var maxPos int
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(position), 0) FROM task_checklist_items WHERE task_id = $1`, item.TaskID).Scan(&maxPos); err != nil {
		return model.TaskChecklistItem{}, err
	}
	item.Position = maxPos + 1
	if _, err := tx.Exec(ctx, `
		INSERT INTO task_checklist_items (id, task_id, title, checked, position, updated_by, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
	`, item.ID, item.TaskID, item.Title, item.Checked, item.Position, item.UpdatedBy, item.UpdatedAt); err != nil {
		return model.TaskChecklistItem{}, mapErr(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE tasks SET updated_at = $2 WHERE id = $1`, item.TaskID, item.UpdatedAt); err != nil {
		return model.TaskChecklistItem{}, err
	}
	if err := appendMessagesTx(ctx, tx, item.TaskID, []model.SessionMessage{event}); err != nil {
		return model.TaskChecklistItem{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.TaskChecklistItem{}, err
	}
	return item, nil
}

func (s *PGStore) GetChecklistItem(ctx context.Context, taskID, itemID uuid.UUID) (model.TaskChecklistItem, error) {
	var it model.TaskChecklistItem
	err := s.pool.QueryRow(ctx, `
		SELECT id, task_id, title, checked, position, updated_by, updated_at
		FROM task_checklist_items WHERE task_id = $1 AND id = $2
	`, taskID, itemID).Scan(&it.ID, &it.TaskID, &it.Title, &it.Checked, &it.Position, &it.UpdatedBy, &it.UpdatedAt)
	if err != nil {
		return model.TaskChecklistItem{}, mapErr(err)
	}
	return it, nil
}

func (s *PGStore) UpdateChecklistItem(ctx context.Context, taskID, itemID uuid.UUID, title *string, checked *bool, updatedBy uuid.UUID, now time.Time, events []model.SessionMessage) (model.TaskChecklistItem, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.TaskChecklistItem{}, err
	}
	defer tx.Rollback(ctx)

	var it model.TaskChecklistItem
	err = tx.QueryRow(ctx, `
		UPDATE task_checklist_items
		SET title = COALESCE($3, title),
		    checked = COALESCE($4, checked),
		    updated_by = $5,
		    updated_at = $6
		WHERE task_id = $1 AND id = $2
		RETURNING id, task_id, title, checked, position, updated_by, updated_at
	`, taskID, itemID, title, checked, updatedBy, now).Scan(&it.ID, &it.TaskID, &it.Title, &it.Checked, &it.Position, &it.UpdatedBy, &it.UpdatedAt)
	if err != nil {
		return model.TaskChecklistItem{}, mapErr(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE tasks SET updated_at = $2 WHERE id = $1`, taskID, now); err != nil {
		return model.TaskChecklistItem{}, err
	}
	if err := appendMessagesTx(ctx, tx, taskID, events); err != nil {
		return model.TaskChecklistItem{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.TaskChecklistItem{}, err
	}
	return it, nil
}

func (s *PGStore) DeleteChecklistItem(ctx context.Context, taskID, itemID uuid.UUID, now time.Time, event model.SessionMessage) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	ct, err := tx.Exec(ctx, `DELETE FROM task_checklist_items WHERE task_id = $1 AND id = $2`, taskID, itemID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	if _, err := tx.Exec(ctx, `UPDATE tasks SET updated_at = $2 WHERE id = $1`, taskID, now); err != nil {
		return err
	}
	if err := appendMessagesTx(ctx, tx, taskID, []model.SessionMessage{event}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PGStore) UpsertTaskMember(ctx context.Context, taskID, accountID uuid.UUID, role model.CardRole, removeObserver bool, now time.Time, event model.SessionMessage) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if removeObserver {
		if _, err := tx.Exec(ctx, `
			DELETE FROM task_members WHERE task_id = $1 AND account_id = $2 AND role = 'observer'
		`, taskID, accountID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO task_members (task_id, account_id, role, joined_at)
		VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING
	`, taskID, accountID, role, now); err != nil {
		return mapErr(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE tasks SET updated_at = $2 WHERE id = $1`, taskID, now); err != nil {
		return err
	}
	if err := appendMessagesTx(ctx, tx, taskID, []model.SessionMessage{event}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PGStore) RemoveTaskMember(ctx context.Context, taskID, accountID uuid.UUID, now time.Time, event model.SessionMessage) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	ct, err := tx.Exec(ctx, `
		DELETE FROM task_members
		WHERE task_id = $1 AND account_id = $2 AND role IN ('participant', 'observer')
	`, taskID, accountID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	// Expire pending inbox items for removed member on this card; historical session_messages remain untouched!
	if _, err := tx.Exec(ctx, `
		UPDATE inbox_items
		SET status = 'expired', status_reason = 'member_removed', resolved_at = $3
		WHERE task_id = $1 AND recipient_id = $2 AND status = 'pending'
	`, taskID, accountID, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE tasks SET updated_at = $2 WHERE id = $1`, taskID, now); err != nil {
		return err
	}
	if err := appendMessagesTx(ctx, tx, taskID, []model.SessionMessage{event}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *PGStore) TransitionTaskState(ctx context.Context, params store.StateTransitionParams) (model.Task, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Task{}, err
	}
	defer tx.Rollback(ctx)

	ct, err := tx.Exec(ctx, `
		UPDATE tasks
		SET status = $2, paused_from_status = $3, start_locked = $4,
		    completed_at = $5, cancelled_at = $6, updated_at = $7
		WHERE id = $1
	`, params.Task.ID, params.Task.Status, params.Task.PausedFromStatus, params.Task.StartLocked,
		params.Task.CompletedAt, params.Task.CancelledAt, params.Task.UpdatedAt)
	if err != nil {
		return model.Task{}, mapErr(err)
	}
	if ct.RowsAffected() == 0 {
		return model.Task{}, store.ErrNotFound
	}

	if params.OpenPauseInterval != nil {
		pi := params.OpenPauseInterval
		if _, err := tx.Exec(ctx, `
			INSERT INTO task_pause_intervals (id, task_id, paused_at, paused_date, paused_by)
			VALUES ($1,$2,$3,$4,$5)
		`, pi.ID, pi.TaskID, pi.PausedAt, pi.PausedDate.String(), pi.PausedBy); err != nil {
			return model.Task{}, mapErr(err)
		}
	}
	if params.ClosePauseResumedAt != nil {
		var resDateStr *string
		if params.ClosePauseResumedDate != nil {
			str := params.ClosePauseResumedDate.String()
			resDateStr = &str
		}
		if _, err := tx.Exec(ctx, `
			UPDATE task_pause_intervals
			SET resumed_at = $2, resumed_date = $3, resumed_by = $4
			WHERE task_id = $1 AND resumed_at IS NULL
		`, params.Task.ID, params.ClosePauseResumedAt, resDateStr, params.ClosePauseResumedBy); err != nil {
			return model.Task{}, err
		}
	}
	if params.ExpirePendingInboxReason != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE inbox_items
			SET status = 'expired', status_reason = $2, resolved_at = $3
			WHERE task_id = $1 AND status = 'pending'
		`, params.Task.ID, params.ExpirePendingInboxReason, params.Now); err != nil {
			return model.Task{}, err
		}
	}

	if err := appendMessagesTx(ctx, tx, params.Task.ID, params.Messages); err != nil {
		return model.Task{}, err
	}
	if err := insertInboxItemsTx(ctx, tx, params.InboxItems); err != nil {
		return model.Task{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return model.Task{}, err
	}
	return params.Task, nil
}

func (s *PGStore) AutoStartDueTasks(ctx context.Context, now time.Time) (int, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var acquired bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock($1)`, autoStartAdvisoryLockID).Scan(&acquired); err != nil {
		return 0, err
	}
	if !acquired {
		return 0, nil
	}

	rows, err := tx.Query(ctx, `
		SELECT tk.id
		FROM tasks tk
		JOIN projects p ON p.id = tk.project_id
		JOIN teams t ON t.id = p.team_id
		WHERE tk.status = 'unstarted'
		  AND tk.planned_start_date <= ($1::timestamptz AT TIME ZONE t.timezone)::DATE
		FOR UPDATE OF tk SKIP LOCKED
	`, now)
	if err != nil {
		return 0, err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	evType := "task.auto_started"
	for _, id := range ids {
		if _, err := tx.Exec(ctx, `
			UPDATE tasks
			SET status = 'in_progress', start_locked = TRUE, updated_at = $2
			WHERE id = $1
		`, id, now); err != nil {
			return 0, err
		}
		if err := appendMessagesTx(ctx, tx, id, []model.SessionMessage{{
			ID:                 model.NewID(),
			TaskID:             id,
			Kind:               model.MessageKindSystemEvent,
			ReplyMode:          model.ReplyModeNone,
			EventType:          &evType,
			EventPayload:       map[string]any{},
			SenderNameSnapshot: "System",
			SenderKindSnapshot: model.SenderKindSystem,
			SenderRoleSnapshot: model.SenderRoleSystem,
			CreatedAt:          now,
		}}); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(ids), nil
}

func (s *PGStore) ListTaskMessages(ctx context.Context, taskID uuid.UUID, afterSeq int64, limit int) ([]model.SessionMessage, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, task_id, seq, kind, reply_mode, parent_message_id, content, links, mentions,
		       event_type, event_payload, sender_id, sender_name_snapshot, sender_kind_snapshot,
		       sender_role_snapshot, resolved_by_id, resolved_by_name_snapshot, resolved_at,
		       recalled_at, recalled_by, created_at
		FROM session_messages
		WHERE task_id = $1 AND seq > $2
		ORDER BY seq ASC
		LIMIT $3
	`, taskID, afterSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.SessionMessage, 0)
	for rows.Next() {
		var msg model.SessionMessage
		var linksRaw, mentionsRaw, payloadRaw []byte
		if err := rows.Scan(
			&msg.ID, &msg.TaskID, &msg.Seq, &msg.Kind, &msg.ReplyMode, &msg.ParentMessageID,
			&msg.Content, &linksRaw, &mentionsRaw, &msg.EventType, &payloadRaw,
			&msg.SenderID, &msg.SenderNameSnapshot, &msg.SenderKindSnapshot, &msg.SenderRoleSnapshot,
			&msg.ResolvedByID, &msg.ResolvedByNameSnapshot, &msg.ResolvedAt,
			&msg.RecalledAt, &msg.RecalledBy, &msg.CreatedAt,
		); err != nil {
			return nil, err
		}
		msg.Links = []string{}
		if len(linksRaw) > 0 {
			_ = json.Unmarshal(linksRaw, &msg.Links)
		}
		msg.Mentions = []model.MessageMention{}
		if len(mentionsRaw) > 0 {
			_ = json.Unmarshal(mentionsRaw, &msg.Mentions)
		}
		if len(payloadRaw) > 0 {
			var m map[string]any
			if err := json.Unmarshal(payloadRaw, &m); err == nil {
				msg.EventPayload = m
			}
		}
		out = append(out, msg)
	}
	return out, rows.Err()
}

func (s *PGStore) ListTaskInboxItems(ctx context.Context, taskID uuid.UUID) ([]model.InboxItem, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, task_id, message_id, recipient_id, action_type, requester_id,
		       requester_name_snapshot, status, status_reason, superseded_by_name, created_at, resolved_at
		FROM inbox_items
		WHERE task_id = $1
		ORDER BY created_at ASC
	`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.InboxItem, 0)
	for rows.Next() {
		var it model.InboxItem
		if err := rows.Scan(
			&it.ID, &it.TaskID, &it.MessageID, &it.RecipientID, &it.ActionType, &it.RequesterID,
			&it.RequesterNameSnapshot, &it.Status, &it.StatusReason, &it.SupersededByName, &it.CreatedAt, &it.ResolvedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}
