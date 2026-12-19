package pgstore

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/store"
)

func scanSessionMessage(row pgx.Row) (model.SessionMessage, error) {
	var msg model.SessionMessage
	var linksRaw, mentionsRaw, payloadRaw []byte
	err := row.Scan(
		&msg.ID, &msg.TaskID, &msg.Seq, &msg.Kind, &msg.ReplyMode, &msg.ParentMessageID,
		&msg.Content, &linksRaw, &mentionsRaw, &msg.EventType, &payloadRaw,
		&msg.SenderID, &msg.SenderNameSnapshot, &msg.SenderKindSnapshot, &msg.SenderRoleSnapshot,
		&msg.ResolvedByID, &msg.ResolvedByNameSnapshot, &msg.ResolvedAt,
		&msg.RecalledAt, &msg.RecalledBy, &msg.CreatedAt,
	)
	if err != nil {
		return model.SessionMessage{}, mapErr(err)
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
	return msg, nil
}

func appendMessagesTxReturning(ctx context.Context, tx pgx.Tx, taskID uuid.UUID, msgs []model.SessionMessage) ([]model.SessionMessage, error) {
	if len(msgs) == 0 {
		return nil, nil
	}
	var lockedID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM tasks WHERE id = $1 FOR UPDATE`, taskID).Scan(&lockedID); err != nil {
		return nil, mapErr(err)
	}
	var maxSeq int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(MAX(seq), 0) FROM session_messages WHERE task_id = $1`, taskID).Scan(&maxSeq); err != nil {
		return nil, err
	}

	out := make([]model.SessionMessage, 0, len(msgs))
	for _, msg := range msgs {
		maxSeq++
		msg.TaskID = taskID
		msg.Seq = maxSeq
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
			return nil, mapErr(err)
		}
		out = append(out, msg)
	}
	return out, nil
}

func (s *PGStore) ListActiveGlobalAdminIDs(ctx context.Context) ([]uuid.UUID, error) {
	rows, err := s.pool.Query(ctx, `SELECT id FROM accounts WHERE is_global_admin = TRUE AND status = 'active'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateSessionMessageAndInbox(ctx context.Context, taskID uuid.UUID, roleUpserts []store.MemberUpsertOp, eventsBefore []model.SessionMessage, msg model.SessionMessage, inbox []model.InboxItem, now time.Time) (model.SessionMessage, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.SessionMessage{}, err
	}
	defer tx.Rollback(ctx)

	for _, op := range roleUpserts {
		if op.RemoveObserver {
			if _, err := tx.Exec(ctx, `DELETE FROM task_members WHERE task_id = $1 AND account_id = $2 AND role = 'observer'`, taskID, op.AccountID); err != nil {
				return model.SessionMessage{}, err
			}
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO task_members (task_id, account_id, role, joined_at)
			VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING
		`, taskID, op.AccountID, op.Role, now); err != nil {
			return model.SessionMessage{}, mapErr(err)
		}
	}

	all := make([]model.SessionMessage, 0, len(eventsBefore)+1)
	all = append(all, eventsBefore...)
	all = append(all, msg)
	inserted, err := appendMessagesTxReturning(ctx, tx, taskID, all)
	if err != nil {
		return model.SessionMessage{}, err
	}
	if err := insertInboxItemsTx(ctx, tx, inbox); err != nil {
		return model.SessionMessage{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE tasks SET updated_at = $2 WHERE id = $1`, taskID, now); err != nil {
		return model.SessionMessage{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.SessionMessage{}, err
	}
	return inserted[len(inserted)-1], nil
}

func (s *PGStore) GetSessionMessage(ctx context.Context, messageID uuid.UUID) (model.SessionMessage, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, task_id, seq, kind, reply_mode, parent_message_id, content, links, mentions,
		       event_type, event_payload, sender_id, sender_name_snapshot, sender_kind_snapshot,
		       sender_role_snapshot, resolved_by_id, resolved_by_name_snapshot, resolved_at,
		       recalled_at, recalled_by, created_at
		FROM session_messages WHERE id = $1
	`, messageID)
	return scanSessionMessage(row)
}

func (s *PGStore) RecallSessionMessage(ctx context.Context, messageID, actorID uuid.UUID, now time.Time) (model.SessionMessage, []uuid.UUID, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.SessionMessage{}, nil, err
	}
	defer tx.Rollback(ctx)

	msg, err := scanSessionMessage(tx.QueryRow(ctx, `
		SELECT id, task_id, seq, kind, reply_mode, parent_message_id, content, links, mentions,
		       event_type, event_payload, sender_id, sender_name_snapshot, sender_kind_snapshot,
		       sender_role_snapshot, resolved_by_id, resolved_by_name_snapshot, resolved_at,
		       recalled_at, recalled_by, created_at
		FROM session_messages WHERE id = $1 FOR UPDATE
	`, messageID))
	if err != nil {
		return model.SessionMessage{}, nil, err
	}
	if msg.RecalledAt != nil {
		return msg, nil, nil
	}

	if msg.Kind == model.MessageKindQuestion || msg.Kind == model.MessageKindHandoverRequest {
		if msg.ResolvedAt != nil {
			return model.SessionMessage{}, nil, store.ErrRecallBlocked
		}
		var handled bool
		if err := tx.QueryRow(ctx, `
			SELECT EXISTS(
				SELECT 1 FROM inbox_items
				WHERE message_id = $1 AND status IN ('completed', 'superseded')
			)
		`, messageID).Scan(&handled); err != nil {
			return model.SessionMessage{}, nil, err
		}
		if handled {
			return model.SessionMessage{}, nil, store.ErrRecallBlocked
		}
	}

	// Preserve original content & links in DB; only stamp recalled_at/recalled_by!
	if _, err := tx.Exec(ctx, `
		UPDATE session_messages SET recalled_at = $2, recalled_by = $3 WHERE id = $1
	`, messageID, now, actorID); err != nil {
		return model.SessionMessage{}, nil, err
	}
	ts := now
	by := actorID
	msg.RecalledAt = &ts
	msg.RecalledBy = &by

	rows, err := tx.Query(ctx, `
		UPDATE inbox_items
		SET status = 'recalled', status_reason = 'recalled', resolved_at = $2
		WHERE message_id = $1 AND status = 'pending'
		RETURNING recipient_id
	`, messageID, now)
	if err != nil {
		return model.SessionMessage{}, nil, err
	}
	var affected []uuid.UUID
	for rows.Next() {
		var uid uuid.UUID
		if err := rows.Scan(&uid); err != nil {
			rows.Close()
			return model.SessionMessage{}, nil, err
		}
		affected = append(affected, uid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return model.SessionMessage{}, nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return model.SessionMessage{}, nil, err
	}
	return msg, affected, nil
}

func (s *PGStore) ListMessageHandledFlags(ctx context.Context, taskID uuid.UUID) (map[uuid.UUID]bool, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT message_id
		FROM inbox_items
		WHERE task_id = $1 AND status IN ('completed', 'superseded')
	`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[uuid.UUID]bool)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

func (s *PGStore) GetInboxItem(ctx context.Context, itemID uuid.UUID) (model.InboxItem, error) {
	var it model.InboxItem
	err := s.pool.QueryRow(ctx, `
		SELECT id, task_id, message_id, recipient_id, action_type, requester_id,
		       requester_name_snapshot, status, status_reason, superseded_by_name, created_at, resolved_at
		FROM inbox_items WHERE id = $1
	`, itemID).Scan(
		&it.ID, &it.TaskID, &it.MessageID, &it.RecipientID, &it.ActionType, &it.RequesterID,
		&it.RequesterNameSnapshot, &it.Status, &it.StatusReason, &it.SupersededByName, &it.CreatedAt, &it.ResolvedAt,
	)
	if err != nil {
		return model.InboxItem{}, mapErr(err)
	}
	return it, nil
}

func scanInboxWithMessages(rows pgx.Rows) ([]store.InboxItemWithMessage, error) {
	out := make([]store.InboxItemWithMessage, 0)
	for rows.Next() {
		var it model.InboxItem
		var msg model.SessionMessage
		var linksRaw, mentionsRaw, payloadRaw []byte
		if err := rows.Scan(
			&it.ID, &it.TaskID, &it.MessageID, &it.RecipientID, &it.ActionType, &it.RequesterID,
			&it.RequesterNameSnapshot, &it.Status, &it.StatusReason, &it.SupersededByName, &it.CreatedAt, &it.ResolvedAt,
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
		out = append(out, store.InboxItemWithMessage{Item: it, Message: msg})
	}
	return out, rows.Err()
}

func (s *PGStore) ListPendingInboxForAccount(ctx context.Context, recipientID uuid.UUID) ([]store.InboxItemWithMessage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.task_id, i.message_id, i.recipient_id, i.action_type, i.requester_id,
		       i.requester_name_snapshot, i.status, i.status_reason, i.superseded_by_name, i.created_at, i.resolved_at,
		       m.id, m.task_id, m.seq, m.kind, m.reply_mode, m.parent_message_id,
		       m.content, m.links, m.mentions, m.event_type, m.event_payload,
		       m.sender_id, m.sender_name_snapshot, m.sender_kind_snapshot, m.sender_role_snapshot,
		       m.resolved_by_id, m.resolved_by_name_snapshot, m.resolved_at,
		       m.recalled_at, m.recalled_by, m.created_at
		FROM inbox_items i
		JOIN session_messages m ON m.id = i.message_id
		WHERE i.recipient_id = $1 AND i.status = 'pending'
		ORDER BY i.created_at ASC
	`, recipientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanInboxWithMessages(rows)
}

func (s *PGStore) ListPendingInboxForTaskRecipient(ctx context.Context, taskID, recipientID uuid.UUID) ([]store.InboxItemWithMessage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT i.id, i.task_id, i.message_id, i.recipient_id, i.action_type, i.requester_id,
		       i.requester_name_snapshot, i.status, i.status_reason, i.superseded_by_name, i.created_at, i.resolved_at,
		       m.id, m.task_id, m.seq, m.kind, m.reply_mode, m.parent_message_id,
		       m.content, m.links, m.mentions, m.event_type, m.event_payload,
		       m.sender_id, m.sender_name_snapshot, m.sender_kind_snapshot, m.sender_role_snapshot,
		       m.resolved_by_id, m.resolved_by_name_snapshot, m.resolved_at,
		       m.recalled_at, m.recalled_by, m.created_at
		FROM inbox_items i
		JOIN session_messages m ON m.id = i.message_id
		WHERE i.task_id = $1 AND i.recipient_id = $2 AND i.status = 'pending'
		ORDER BY i.created_at ASC
	`, taskID, recipientID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanInboxWithMessages(rows)
}

// ReplyInboxItem executes the atomic FOR UPDATE race arbitration for reply_mode = 'any' & 'all' (Tech Arch §4.2).
func (s *PGStore) ReplyInboxItem(ctx context.Context, params store.ReplyInboxParams) (store.ReplyInboxResult, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return store.ReplyInboxResult{}, err
	}
	defer tx.Rollback(ctx)

	// Load inbox item first to find parent message id
	var item model.InboxItem
	err = tx.QueryRow(ctx, `
		SELECT id, task_id, message_id, recipient_id, action_type, requester_id,
		       requester_name_snapshot, status, status_reason, superseded_by_name, created_at, resolved_at
		FROM inbox_items WHERE id = $1 AND recipient_id = $2
	`, params.ItemID, params.RecipientID).Scan(
		&item.ID, &item.TaskID, &item.MessageID, &item.RecipientID, &item.ActionType, &item.RequesterID,
		&item.RequesterNameSnapshot, &item.Status, &item.StatusReason, &item.SupersededByName, &item.CreatedAt, &item.ResolvedAt,
	)
	if err != nil {
		return store.ReplyInboxResult{}, mapErr(err)
	}

	// Lock parent session_messages row FOR UPDATE (canonical single arbitration point!)
	parent, err := scanSessionMessage(tx.QueryRow(ctx, `
		SELECT id, task_id, seq, kind, reply_mode, parent_message_id, content, links, mentions,
		       event_type, event_payload, sender_id, sender_name_snapshot, sender_kind_snapshot,
		       sender_role_snapshot, resolved_by_id, resolved_by_name_snapshot, resolved_at,
		       recalled_at, recalled_by, created_at
		FROM session_messages WHERE id = $1 FOR UPDATE
	`, item.MessageID))
	if err != nil {
		return store.ReplyInboxResult{}, err
	}

	// Re-read item status under parent lock in case a concurrent winner just superseded it!
	if err := tx.QueryRow(ctx, `
		SELECT status, superseded_by_name FROM inbox_items WHERE id = $1
	`, item.ID).Scan(&item.Status, &item.SupersededByName); err != nil {
		return store.ReplyInboxResult{}, mapErr(err)
	}

	// Reject already-closed items (including Winner A retrying a completed item) or recalled parents BEFORE race downgrade!
	if parent.RecalledAt != nil ||
		item.Status == model.InboxStatusCompleted ||
		item.Status == model.InboxStatusRecalled ||
		item.Status == model.InboxStatusExpired {
		return store.ReplyInboxResult{}, store.ErrInboxItemClosed
	}

	// Graceful draft downgrade if any-mode race was already won!
	if item.Status == model.InboxStatusSuperseded || (parent.ReplyMode == model.ReplyModeAny && parent.ResolvedAt != nil) {
		winnerName := ""
		if parent.ResolvedByNameSnapshot != nil {
			winnerName = *parent.ResolvedByNameSnapshot
		} else if item.SupersededByName != nil {
			winnerName = *item.SupersededByName
		}
		late := params.LateMsg
		late.ParentMessageID = &parent.ID
		late.ResolvedByID = parent.ResolvedByID
		if winnerName != "" {
			w := winnerName
			late.ResolvedByNameSnapshot = &w
		}
		inserted, err := appendMessagesTxReturning(ctx, tx, item.TaskID, []model.SessionMessage{late})
		if err != nil {
			return store.ReplyInboxResult{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE tasks SET updated_at = $2 WHERE id = $1`, item.TaskID, params.Now); err != nil {
			return store.ReplyInboxResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return store.ReplyInboxResult{}, err
		}
		return store.ReplyInboxResult{
			Message:            inserted[0],
			DowngradedFromRace: true,
			ResolvedByName:     winnerName,
			ParentMessageID:    parent.ID,
		}, nil
	}

	if item.Status != model.InboxStatusPending {
		return store.ReplyInboxResult{}, store.ErrInboxItemClosed
	}

	// Winner path!
	if _, err := tx.Exec(ctx, `
		UPDATE inbox_items SET status = 'completed', resolved_at = $2 WHERE id = $1
	`, item.ID, params.Now); err != nil {
		return store.ReplyInboxResult{}, err
	}

	var superseded []store.SupersededNotice
	if parent.ReplyMode == model.ReplyModeAny {
		winnerName := params.ReplyMsg.SenderNameSnapshot
		if _, err := tx.Exec(ctx, `
			UPDATE session_messages
			SET resolved_by_id = $2, resolved_by_name_snapshot = $3, resolved_at = $4
			WHERE id = $1
		`, parent.ID, params.RecipientID, winnerName, params.Now); err != nil {
			return store.ReplyInboxResult{}, err
		}
		rows, err := tx.Query(ctx, `
			UPDATE inbox_items
			SET status = 'superseded', status_reason = 'superseded', superseded_by_name = $3, resolved_at = $4
			WHERE message_id = $1 AND id <> $2 AND status = 'pending'
			RETURNING id, recipient_id
		`, parent.ID, item.ID, winnerName, params.Now)
		if err != nil {
			return store.ReplyInboxResult{}, err
		}
		for rows.Next() {
			var sn store.SupersededNotice
			if err := rows.Scan(&sn.ItemID, &sn.RecipientID); err != nil {
				rows.Close()
				return store.ReplyInboxResult{}, err
			}
			superseded = append(superseded, sn)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return store.ReplyInboxResult{}, err
		}
	}

	replyMsg := params.ReplyMsg
	replyMsg.ParentMessageID = &parent.ID
	inserted, err := appendMessagesTxReturning(ctx, tx, item.TaskID, []model.SessionMessage{replyMsg})
	if err != nil {
		return store.ReplyInboxResult{}, err
	}

	var ackRecipient *uuid.UUID
	if params.AckItem != nil {
		if err := insertInboxItemsTx(ctx, tx, []model.InboxItem{*params.AckItem}); err != nil {
			return store.ReplyInboxResult{}, err
		}
		r := params.AckItem.RecipientID
		ackRecipient = &r
	}
	if _, err := tx.Exec(ctx, `UPDATE tasks SET updated_at = $2 WHERE id = $1`, item.TaskID, params.Now); err != nil {
		return store.ReplyInboxResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return store.ReplyInboxResult{}, err
	}
	return store.ReplyInboxResult{
		Message:            inserted[0],
		DowngradedFromRace: false,
		ParentMessageID:    parent.ID,
		Superseded:         superseded,
		AckRecipientID:     ackRecipient,
	}, nil
}

func (s *PGStore) AcknowledgeInboxItem(ctx context.Context, itemID, recipientID uuid.UUID, now time.Time) (model.InboxItem, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.InboxItem{}, err
	}
	defer tx.Rollback(ctx)

	var it model.InboxItem
	var msgKind model.MessageKind
	err = tx.QueryRow(ctx, `
		SELECT i.id, i.task_id, i.message_id, i.recipient_id, i.action_type, i.requester_id,
		       i.requester_name_snapshot, i.status, i.status_reason, i.superseded_by_name, i.created_at, i.resolved_at,
		       m.kind
		FROM inbox_items i
		JOIN session_messages m ON m.id = i.message_id
		WHERE i.id = $1 AND i.recipient_id = $2
		FOR UPDATE OF i
	`, itemID, recipientID).Scan(
		&it.ID, &it.TaskID, &it.MessageID, &it.RecipientID, &it.ActionType, &it.RequesterID,
		&it.RequesterNameSnapshot, &it.Status, &it.StatusReason, &it.SupersededByName, &it.CreatedAt, &it.ResolvedAt,
		&msgKind,
	)
	if err != nil {
		return model.InboxItem{}, mapErr(err)
	}
	if it.Status != model.InboxStatusPending {
		return model.InboxItem{}, store.ErrInboxItemClosed
	}

	if _, err := tx.Exec(ctx, `UPDATE inbox_items SET status = 'completed', resolved_at = $2 WHERE id = $1`, itemID, now); err != nil {
		return model.InboxItem{}, err
	}
	ts := now
	it.Status = model.InboxStatusCompleted
	it.ResolvedAt = &ts

	if msgKind == model.MessageKindAssignmentNotice {
		if _, err := tx.Exec(ctx, `UPDATE tasks SET initial_assign_acked = TRUE WHERE id = $1`, it.TaskID); err != nil {
			return model.InboxItem{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return model.InboxItem{}, err
	}
	return it, nil
}

func (s *PGStore) RequestReviewTx(ctx context.Context, params store.ReviewRequestParams) (model.SessionMessage, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.SessionMessage{}, err
	}
	defer tx.Rollback(ctx)

	linksJSON, _ := json.Marshal(nonNilSlice(params.Task.LastReviewLinks))
	ct, err := tx.Exec(ctx, `
		UPDATE tasks
		SET status = $2, last_review_applicant_id = $3, last_review_summary = $4,
		    last_review_links = $5, updated_at = $6
		WHERE id = $1
	`, params.Task.ID, params.Task.Status, params.Task.LastReviewApplicantID, params.Task.LastReviewSummary, linksJSON, params.Task.UpdatedAt)
	if err != nil {
		return model.SessionMessage{}, mapErr(err)
	}
	if ct.RowsAffected() == 0 {
		return model.SessionMessage{}, store.ErrNotFound
	}
	inserted, err := appendMessagesTxReturning(ctx, tx, params.Task.ID, params.Messages)
	if err != nil {
		return model.SessionMessage{}, err
	}
	if err := insertInboxItemsTx(ctx, tx, []model.InboxItem{params.InboxItem}); err != nil {
		return model.SessionMessage{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.SessionMessage{}, err
	}
	return inserted[len(inserted)-1], nil
}

func (s *PGStore) ResolveReviewTx(ctx context.Context, params store.ReviewResolveParams) (model.Task, []model.SessionMessage, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Task{}, nil, err
	}
	defer tx.Rollback(ctx)

	if params.InboxItemID != nil {
		var st model.InboxItemStatus
		if err := tx.QueryRow(ctx, `SELECT status FROM inbox_items WHERE id = $1 FOR UPDATE`, *params.InboxItemID).Scan(&st); err != nil {
			return model.Task{}, nil, mapErr(err)
		}
		if st != model.InboxStatusPending {
			return model.Task{}, nil, store.ErrInboxItemClosed
		}
		if _, err := tx.Exec(ctx, `UPDATE inbox_items SET status = 'completed', resolved_at = $2 WHERE id = $1`, *params.InboxItemID, params.Now); err != nil {
			return model.Task{}, nil, err
		}
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE inbox_items SET status = 'completed', resolved_at = $2
			WHERE task_id = $1 AND action_type = 'review' AND status = 'pending'
		`, params.Task.ID, params.Now); err != nil {
			return model.Task{}, nil, err
		}
	}

	if params.Approve && params.ExpirePendingInboxReason != "" {
		if _, err := tx.Exec(ctx, `
			UPDATE inbox_items
			SET status = 'expired', status_reason = $2, resolved_at = $3
			WHERE task_id = $1 AND status = 'pending'
		`, params.Task.ID, params.ExpirePendingInboxReason, params.Now); err != nil {
			return model.Task{}, nil, err
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE tasks SET status = $2, completed_at = $3, updated_at = $4 WHERE id = $1
	`, params.Task.ID, params.Task.Status, params.Task.CompletedAt, params.Task.UpdatedAt); err != nil {
		return model.Task{}, nil, mapErr(err)
	}

	inserted, err := appendMessagesTxReturning(ctx, tx, params.Task.ID, params.Messages)
	if err != nil {
		return model.Task{}, nil, err
	}
	if err := insertInboxItemsTx(ctx, tx, params.NewInboxItems); err != nil {
		return model.Task{}, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Task{}, nil, err
	}
	return params.Task, inserted, nil
}

func (s *PGStore) HasPendingHandover(ctx context.Context, taskID uuid.UUID) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM inbox_items
			WHERE task_id = $1 AND action_type = 'accept_handover' AND status = 'pending'
		)
	`, taskID).Scan(&exists)
	return exists, err
}

func (s *PGStore) CreateHandoverRequestTx(ctx context.Context, taskID uuid.UUID, msg model.SessionMessage, item model.InboxItem, now time.Time) (model.SessionMessage, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.SessionMessage{}, err
	}
	defer tx.Rollback(ctx)

	var lockedID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM tasks WHERE id = $1 FOR UPDATE`, taskID).Scan(&lockedID); err != nil {
		return model.SessionMessage{}, mapErr(err)
	}
	var pending bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM inbox_items WHERE task_id = $1 AND action_type = 'accept_handover' AND status = 'pending')
	`, taskID).Scan(&pending); err != nil {
		return model.SessionMessage{}, err
	}
	if pending {
		return model.SessionMessage{}, store.ErrHandoverPending
	}

	inserted, err := appendMessagesTxReturning(ctx, tx, taskID, []model.SessionMessage{msg})
	if err != nil {
		return model.SessionMessage{}, err
	}
	if err := insertInboxItemsTx(ctx, tx, []model.InboxItem{item}); err != nil {
		return model.SessionMessage{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE tasks SET updated_at = $2 WHERE id = $1`, taskID, now); err != nil {
		return model.SessionMessage{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.SessionMessage{}, err
	}
	return inserted[0], nil
}

func (s *PGStore) ResolveHandoverTx(ctx context.Context, params store.HandoverResolveParams) (model.Task, model.SessionMessage, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Task{}, model.SessionMessage{}, err
	}
	defer tx.Rollback(ctx)

	var st model.InboxItemStatus
	if err := tx.QueryRow(ctx, `
		SELECT status FROM inbox_items WHERE id = $1 AND task_id = $2 AND recipient_id = $3 FOR UPDATE
	`, params.ItemID, params.TaskID, params.TargetID).Scan(&st); err != nil {
		return model.Task{}, model.SessionMessage{}, mapErr(err)
	}
	if st != model.InboxStatusPending {
		return model.Task{}, model.SessionMessage{}, store.ErrInboxItemClosed
	}

	if _, err := tx.Exec(ctx, `UPDATE inbox_items SET status = 'completed', resolved_at = $2 WHERE id = $1`, params.ItemID, params.Now); err != nil {
		return model.Task{}, model.SessionMessage{}, err
	}

	if params.Accept {
		if _, err := tx.Exec(ctx, `DELETE FROM task_members WHERE task_id = $1 AND account_id = $2 AND role = 'owner'`, params.TaskID, params.OldOwnerID); err != nil {
			return model.Task{}, model.SessionMessage{}, err
		}
		if !params.OldOwnerIsCreator {
			if _, err := tx.Exec(ctx, `
				INSERT INTO task_members (task_id, account_id, role, joined_at)
				VALUES ($1,$2,'participant',$3) ON CONFLICT DO NOTHING
			`, params.TaskID, params.OldOwnerID, params.Now); err != nil {
				return model.Task{}, model.SessionMessage{}, err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM task_members WHERE task_id = $1 AND account_id = $2 AND role = 'participant'`, params.TaskID, params.TargetID); err != nil {
			return model.Task{}, model.SessionMessage{}, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO task_members (task_id, account_id, role, joined_at)
			VALUES ($1,$2,'owner',$3) ON CONFLICT DO NOTHING
		`, params.TaskID, params.TargetID, params.Now); err != nil {
			return model.Task{}, model.SessionMessage{}, err
		}
		if _, err := tx.Exec(ctx, `UPDATE tasks SET owner_id = $2, updated_at = $3 WHERE id = $1`, params.TaskID, params.TargetID, params.Now); err != nil {
			return model.Task{}, model.SessionMessage{}, err
		}
	} else {
		if _, err := tx.Exec(ctx, `UPDATE tasks SET updated_at = $2 WHERE id = $1`, params.TaskID, params.Now); err != nil {
			return model.Task{}, model.SessionMessage{}, err
		}
	}

	inserted, err := appendMessagesTxReturning(ctx, tx, params.TaskID, []model.SessionMessage{params.EventMsg})
	if err != nil {
		return model.Task{}, model.SessionMessage{}, err
	}

	task, err := scanTaskRow(tx.QueryRow(ctx, `
		SELECT id, project_id, title, priority, status, paused_from_status,
		       planned_start_date, planned_due_date, start_locked, goal, acceptance_criteria, custom_fields,
		       creator_id, owner_id, last_review_applicant_id, last_review_summary, last_review_links,
		       initial_assign_acked, completed_at, cancelled_at, created_at, updated_at
		FROM tasks WHERE id = $1
	`, params.TaskID))
	if err != nil {
		return model.Task{}, model.SessionMessage{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return model.Task{}, model.SessionMessage{}, err
	}
	return task, inserted[0], nil
}

// offboardAccountFromProjectsTx enforces PRD §4.2 #7 & Tech Arch §4.5 automatic succession inside an open PG transaction.
// When projectIDs is nil, offboards from all tasks across all projects (used for global account disable).
func offboardAccountFromProjectsTx(ctx context.Context, tx pgx.Tx, leavingID uuid.UUID, projectIDs []uuid.UUID, now time.Time) error {
	var leavingName string
	var leavingAccKind model.AccountKind
	if err := tx.QueryRow(ctx, `SELECT display_name, kind FROM accounts WHERE id = $1`, leavingID).Scan(&leavingName, &leavingAccKind); err != nil {
		return mapErr(err)
	}
	leavingKind := model.SenderKindHuman
	if leavingAccKind == model.AccountKindAgent {
		leavingKind = model.SenderKindAgent
	}

	var rows pgx.Rows
	var err error
	if projectIDs != nil {
		if len(projectIDs) == 0 {
			return nil
		}
		rows, err = tx.Query(ctx, `
			SELECT tk.id, tk.project_id, tk.status, tk.creator_id, tk.owner_id, p.admin_account_id
			FROM tasks tk
			JOIN projects p ON p.id = tk.project_id
			WHERE tk.project_id = ANY($1)
			  AND EXISTS (SELECT 1 FROM task_members tm WHERE tm.task_id = tk.id AND tm.account_id = $2)
			FOR UPDATE OF tk
		`, projectIDs, leavingID)
	} else {
		rows, err = tx.Query(ctx, `
			SELECT tk.id, tk.project_id, tk.status, tk.creator_id, tk.owner_id, p.admin_account_id
			FROM tasks tk
			JOIN projects p ON p.id = tk.project_id
			WHERE EXISTS (SELECT 1 FROM task_members tm WHERE tm.task_id = tk.id AND tm.account_id = $1)
			FOR UPDATE OF tk
		`, leavingID)
	}
	if err != nil {
		return err
	}

	type taskInfo struct {
		id             uuid.UUID
		projectID      uuid.UUID
		status         model.TaskStatus
		creatorID      uuid.UUID
		ownerID        uuid.UUID
		projectAdminID uuid.UUID
	}
	var tasks []taskInfo
	for rows.Next() {
		var ti taskInfo
		if err := rows.Scan(&ti.id, &ti.projectID, &ti.status, &ti.creatorID, &ti.ownerID, &ti.projectAdminID); err != nil {
			rows.Close()
			return err
		}
		tasks = append(tasks, ti)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	for _, ti := range tasks {
		// Detect leaving member's existing non-core role before deleting
		var hasPart bool
		_ = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM task_members WHERE task_id = $1 AND account_id = $2 AND role = 'participant')`, ti.id, leavingID).Scan(&hasPart)

		if _, err := tx.Exec(ctx, `
			UPDATE inbox_items
			SET status = 'expired', status_reason = 'member_removed', resolved_at = $3
			WHERE task_id = $1 AND recipient_id = $2 AND status = 'pending'
		`, ti.id, leavingID, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM task_members WHERE task_id = $1 AND account_id = $2`, ti.id, leavingID); err != nil {
			return err
		}
		if ti.status.IsTerminal() {
			continue
		}

		lookupName := func(uid uuid.UUID) string {
			var n string
			_ = tx.QueryRow(ctx, `SELECT display_name FROM accounts WHERE id = $1`, uid).Scan(&n)
			return n
		}

		switch {
		case ti.creatorID == leavingID && ti.ownerID == leavingID:
			succID := ti.projectAdminID
			succName := lookupName(succID)
			if _, err := tx.Exec(ctx, `UPDATE tasks SET creator_id = $2, owner_id = $2, updated_at = $3 WHERE id = $1`, ti.id, succID, now); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM task_members WHERE task_id = $1 AND account_id = $2 AND role IN ('participant','observer')`, ti.id, succID); err != nil {
				return err
			}
			for _, role := range []model.CardRole{model.CardRoleCreator, model.CardRoleOwner} {
				if _, err := tx.Exec(ctx, `INSERT INTO task_members (task_id, account_id, role, joined_at) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, ti.id, succID, role, now); err != nil {
					return err
				}
			}
			evType := "task.offboarding_succession"
			if err := appendMessagesTx(ctx, tx, ti.id, []model.SessionMessage{{
				ID:                 model.NewID(),
				TaskID:             ti.id,
				Kind:               model.MessageKindOffboardingNotice,
				ReplyMode:          model.ReplyModeNone,
				Mentions:           []model.MessageMention{{AccountID: succID, NameSnapshot: succName}},
				EventType:          &evType,
				EventPayload:       map[string]any{"target": succName, "role": "creator_owner", "from": leavingName},
				SenderNameSnapshot: "System",
				SenderKindSnapshot: model.SenderKindSystem,
				SenderRoleSnapshot: model.SenderRoleSystem,
				CreatedAt:          now,
			}}); err != nil {
				return err
			}

		case ti.creatorID == leavingID:
			succID := ti.ownerID
			succName := lookupName(succID)
			if _, err := tx.Exec(ctx, `UPDATE tasks SET creator_id = $2, updated_at = $3 WHERE id = $1`, ti.id, succID, now); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO task_members (task_id, account_id, role, joined_at) VALUES ($1,$2,'creator',$3) ON CONFLICT DO NOTHING`, ti.id, succID, now); err != nil {
				return err
			}
			evType := "task.offboarding_succession"
			sid := leavingID
			if err := appendMessagesTx(ctx, tx, ti.id, []model.SessionMessage{{
				ID:                 model.NewID(),
				TaskID:             ti.id,
				Kind:               model.MessageKindOffboardingNotice,
				ReplyMode:          model.ReplyModeNone,
				Mentions:           []model.MessageMention{{AccountID: succID, NameSnapshot: succName}},
				EventType:          &evType,
				EventPayload:       map[string]any{"target": succName, "role": "creator", "from": leavingName},
				SenderID:           &sid,
				SenderNameSnapshot: leavingName,
				SenderKindSnapshot: leavingKind,
				SenderRoleSnapshot: model.SenderRoleCreator,
				CreatedAt:          now,
			}}); err != nil {
				return err
			}

		case ti.ownerID == leavingID:
			succID := ti.creatorID
			succName := lookupName(succID)
			if _, err := tx.Exec(ctx, `UPDATE tasks SET owner_id = $2, updated_at = $3 WHERE id = $1`, ti.id, succID, now); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO task_members (task_id, account_id, role, joined_at) VALUES ($1,$2,'owner',$3) ON CONFLICT DO NOTHING`, ti.id, succID, now); err != nil {
				return err
			}
			evType := "task.offboarding_succession"
			sid := leavingID
			if err := appendMessagesTx(ctx, tx, ti.id, []model.SessionMessage{{
				ID:                 model.NewID(),
				TaskID:             ti.id,
				Kind:               model.MessageKindOffboardingNotice,
				ReplyMode:          model.ReplyModeNone,
				Mentions:           []model.MessageMention{{AccountID: succID, NameSnapshot: succName}},
				EventType:          &evType,
				EventPayload:       map[string]any{"target": succName, "role": "owner", "from": leavingName},
				SenderID:           &sid,
				SenderNameSnapshot: leavingName,
				SenderKindSnapshot: leavingKind,
				SenderRoleSnapshot: model.SenderRoleOwner,
				CreatedAt:          now,
			}}); err != nil {
				return err
			}

		default:
			removedRole := string(model.CardRoleObserver)
			if hasPart {
				removedRole = string(model.CardRoleParticipant)
			}
			if _, err := tx.Exec(ctx, `UPDATE tasks SET updated_at = $2 WHERE id = $1`, ti.id, now); err != nil {
				return err
			}
			evType := "task.member_removed"
			if err := appendMessagesTx(ctx, tx, ti.id, []model.SessionMessage{{
				ID:                 model.NewID(),
				TaskID:             ti.id,
				Kind:               model.MessageKindSystemEvent,
				ReplyMode:          model.ReplyModeNone,
				EventType:          &evType,
				EventPayload:       map[string]any{"target": leavingName, "role": removedRole},
				SenderNameSnapshot: "System",
				SenderKindSnapshot: model.SenderKindSystem,
				SenderRoleSnapshot: model.SenderRoleSystem,
				CreatedAt:          now,
			}}); err != nil {
				return err
			}
		}
	}
	return nil
}
