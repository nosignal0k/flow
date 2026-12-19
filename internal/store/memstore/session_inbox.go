package memstore

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/store"
)

func (m *MemStore) ListActiveGlobalAdminIDs(_ context.Context) ([]uuid.UUID, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]uuid.UUID, 0)
	for _, a := range m.accounts {
		if a.IsGlobalAdmin && a.Status == model.AccountStatusActive {
			out = append(out, a.ID)
		}
	}
	return out, nil
}

func (m *MemStore) CreateSessionMessageAndInbox(_ context.Context, taskID uuid.UUID, roleUpserts []store.MemberUpsertOp, eventsBefore []model.SessionMessage, msg model.SessionMessage, inbox []model.InboxItem, now time.Time) (model.SessionMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok {
		return model.SessionMessage{}, store.ErrNotFound
	}

	// Apply any observer->participant promotions or new project member auto-adds
	for _, op := range roleUpserts {
		rows := m.taskMembers[taskID]
		filtered := make([]store.TaskMemberRow, 0, len(rows)+1)
		already := false
		for _, r := range rows {
			if r.AccountID == op.AccountID && op.RemoveObserver && r.Role == model.CardRoleObserver {
				continue
			}
			if r.AccountID == op.AccountID && r.Role == op.Role {
				already = true
			}
			filtered = append(filtered, r)
		}
		if !already {
			filtered = append(filtered, store.TaskMemberRow{
				TaskID:    taskID,
				AccountID: op.AccountID,
				Role:      op.Role,
				JoinedAt:  now,
			})
		}
		m.taskMembers[taskID] = filtered
	}

	m.appendMessagesLocked(taskID, eventsBefore)
	m.appendMessagesLocked(taskID, []model.SessionMessage{msg})
	allMsgs := m.messages[taskID]
	created := cloneMessage(allMsgs[len(allMsgs)-1])

	if len(inbox) > 0 {
		for _, it := range inbox {
			m.inboxItems[taskID] = append(m.inboxItems[taskID], it)
		}
	}
	t.UpdatedAt = now
	m.tasks[taskID] = t
	return created, nil
}

func (m *MemStore) GetSessionMessage(_ context.Context, messageID uuid.UUID) (model.SessionMessage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, msgs := range m.messages {
		for _, msg := range msgs {
			if msg.ID == messageID {
				return cloneMessage(msg), nil
			}
		}
	}
	return model.SessionMessage{}, store.ErrNotFound
}

func (m *MemStore) RecallSessionMessage(_ context.Context, messageID, actorID uuid.UUID, now time.Time) (model.SessionMessage, []uuid.UUID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var taskID uuid.UUID
	msgIdx := -1
	for tid, msgs := range m.messages {
		for i, msg := range msgs {
			if msg.ID == messageID {
				taskID = tid
				msgIdx = i
				break
			}
		}
		if msgIdx >= 0 {
			break
		}
	}
	if msgIdx < 0 {
		return model.SessionMessage{}, nil, store.ErrNotFound
	}

	msg := m.messages[taskID][msgIdx]
	if msg.RecalledAt != nil {
		return cloneMessage(msg), nil, nil
	}

	// For question / handover_request, block recall if anyone has already handled/replied/acted!
	if msg.Kind == model.MessageKindQuestion || msg.Kind == model.MessageKindHandoverRequest {
		if msg.ResolvedAt != nil {
			return model.SessionMessage{}, nil, store.ErrRecallBlocked
		}
		for _, it := range m.inboxItems[taskID] {
			if it.MessageID == messageID && (it.Status == model.InboxStatusCompleted || it.Status == model.InboxStatusSuperseded) {
				return model.SessionMessage{}, nil, store.ErrRecallBlocked
			}
		}
	}

	ts := now
	by := actorID
	msg.RecalledAt = &ts
	msg.RecalledBy = &by
	// DB retains original msg.Content & msg.Links untouched!
	m.messages[taskID][msgIdx] = msg

	affected := make([]uuid.UUID, 0)
	items := m.inboxItems[taskID]
	for i := range items {
		if items[i].MessageID == messageID && items[i].Status == model.InboxStatusPending {
			items[i].Status = model.InboxStatusRecalled
			items[i].StatusReason = "recalled"
			items[i].ResolvedAt = &ts
			affected = append(affected, items[i].RecipientID)
		}
	}
	m.inboxItems[taskID] = items
	return cloneMessage(msg), affected, nil
}

func (m *MemStore) ListMessageHandledFlags(_ context.Context, taskID uuid.UUID) (map[uuid.UUID]bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[uuid.UUID]bool)
	for _, it := range m.inboxItems[taskID] {
		if it.Status == model.InboxStatusCompleted || it.Status == model.InboxStatusSuperseded {
			out[it.MessageID] = true
		}
	}
	return out, nil
}

func (m *MemStore) GetInboxItem(_ context.Context, itemID uuid.UUID) (model.InboxItem, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, items := range m.inboxItems {
		for _, it := range items {
			if it.ID == itemID {
				return it, nil
			}
		}
	}
	return model.InboxItem{}, store.ErrNotFound
}

func (m *MemStore) findMessageLocked(taskID, msgID uuid.UUID) (model.SessionMessage, bool) {
	for _, msg := range m.messages[taskID] {
		if msg.ID == msgID {
			return cloneMessage(msg), true
		}
	}
	return model.SessionMessage{}, false
}

func (m *MemStore) ListPendingInboxForAccount(_ context.Context, recipientID uuid.UUID) ([]store.InboxItemWithMessage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]store.InboxItemWithMessage, 0)
	for tid, items := range m.inboxItems {
		for _, it := range items {
			if it.RecipientID == recipientID && it.Status == model.InboxStatusPending {
				msg, ok := m.findMessageLocked(tid, it.MessageID)
				if !ok {
					continue
				}
				out = append(out, store.InboxItemWithMessage{Item: it, Message: msg})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Item.CreatedAt.Before(out[j].Item.CreatedAt) })
	return out, nil
}

func (m *MemStore) ListPendingInboxForTaskRecipient(_ context.Context, taskID, recipientID uuid.UUID) ([]store.InboxItemWithMessage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]store.InboxItemWithMessage, 0)
	for _, it := range m.inboxItems[taskID] {
		if it.RecipientID == recipientID && it.Status == model.InboxStatusPending {
			msg, ok := m.findMessageLocked(taskID, it.MessageID)
			if !ok {
				continue
			}
			out = append(out, store.InboxItemWithMessage{Item: it, Message: msg})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Item.CreatedAt.Before(out[j].Item.CreatedAt) })
	return out, nil
}

func (m *MemStore) ReplyInboxItem(_ context.Context, params store.ReplyInboxParams) (store.ReplyInboxResult, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var taskID uuid.UUID
	itemIdx := -1
	for tid, items := range m.inboxItems {
		for i, it := range items {
			if it.ID == params.ItemID {
				taskID = tid
				itemIdx = i
				break
			}
		}
		if itemIdx >= 0 {
			break
		}
	}
	if itemIdx < 0 {
		return store.ReplyInboxResult{}, store.ErrNotFound
	}

	item := m.inboxItems[taskID][itemIdx]
	if item.RecipientID != params.RecipientID {
		return store.ReplyInboxResult{}, store.ErrNotFound
	}

	parentIdx := -1
	for i, msg := range m.messages[taskID] {
		if msg.ID == item.MessageID {
			parentIdx = i
			break
		}
	}
	if parentIdx < 0 {
		return store.ReplyInboxResult{}, store.ErrNotFound
	}
	parent := m.messages[taskID][parentIdx]

	// Reject already-closed items (including Winner A retrying a completed item) or recalled parents BEFORE race downgrade!
	if parent.RecalledAt != nil ||
		item.Status == model.InboxStatusCompleted ||
		item.Status == model.InboxStatusRecalled ||
		item.Status == model.InboxStatusExpired {
		return store.ReplyInboxResult{}, store.ErrInboxItemClosed
	}

	// Check if any-mode race was already won by someone else -> graceful draft downgrade!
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
		m.appendMessagesLocked(taskID, []model.SessionMessage{late})
		msgs := m.messages[taskID]
		created := cloneMessage(msgs[len(msgs)-1])
		if t, ok := m.tasks[taskID]; ok {
			t.UpdatedAt = params.Now
			m.tasks[taskID] = t
		}
		return store.ReplyInboxResult{
			Message:            created,
			DowngradedFromRace: true,
			ResolvedByName:     winnerName,
			ParentMessageID:    parent.ID,
		}, nil
	}

	if item.Status != model.InboxStatusPending {
		return store.ReplyInboxResult{}, store.ErrInboxItemClosed
	}

	// Caller wins!
	ts := params.Now
	item.Status = model.InboxStatusCompleted
	item.ResolvedAt = &ts
	m.inboxItems[taskID][itemIdx] = item

	var superseded []store.SupersededNotice
	if parent.ReplyMode == model.ReplyModeAny {
		winnerID := params.RecipientID
		winnerName := params.ReplyMsg.SenderNameSnapshot
		parent.ResolvedByID = &winnerID
		parent.ResolvedByNameSnapshot = &winnerName
		parent.ResolvedAt = &ts
		m.messages[taskID][parentIdx] = parent

		items := m.inboxItems[taskID]
		for i := range items {
			if items[i].MessageID == parent.ID && items[i].ID != item.ID && items[i].Status == model.InboxStatusPending {
				w := winnerName
				items[i].Status = model.InboxStatusSuperseded
				items[i].StatusReason = "superseded"
				items[i].SupersededByName = &w
				items[i].ResolvedAt = &ts
				superseded = append(superseded, store.SupersededNotice{
					ItemID:      items[i].ID,
					RecipientID: items[i].RecipientID,
				})
			}
		}
		m.inboxItems[taskID] = items
	}

	replyMsg := params.ReplyMsg
	replyMsg.ParentMessageID = &parent.ID
	m.appendMessagesLocked(taskID, []model.SessionMessage{replyMsg})
	msgs := m.messages[taskID]
	created := cloneMessage(msgs[len(msgs)-1])

	var ackRecipient *uuid.UUID
	if params.AckItem != nil {
		m.inboxItems[taskID] = append(m.inboxItems[taskID], *params.AckItem)
		r := params.AckItem.RecipientID
		ackRecipient = &r
	}
	if t, ok := m.tasks[taskID]; ok {
		t.UpdatedAt = params.Now
		m.tasks[taskID] = t
	}
	return store.ReplyInboxResult{
		Message:            created,
		DowngradedFromRace: false,
		ParentMessageID:    parent.ID,
		Superseded:         superseded,
		AckRecipientID:     ackRecipient,
	}, nil
}

func (m *MemStore) AcknowledgeInboxItem(_ context.Context, itemID, recipientID uuid.UUID, now time.Time) (model.InboxItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for tid, items := range m.inboxItems {
		for i, it := range items {
			if it.ID == itemID {
				if it.RecipientID != recipientID {
					return model.InboxItem{}, store.ErrNotFound
				}
				if it.Status != model.InboxStatusPending {
					return model.InboxItem{}, store.ErrInboxItemClosed
				}
				ts := now
				it.Status = model.InboxStatusCompleted
				it.ResolvedAt = &ts
				m.inboxItems[tid][i] = it

				if msg, ok := m.findMessageLocked(tid, it.MessageID); ok && msg.Kind == model.MessageKindAssignmentNotice {
					if t, ok := m.tasks[tid]; ok {
						t.InitialAssignAcked = true
						m.tasks[tid] = t
					}
				}
				return it, nil
			}
		}
	}
	return model.InboxItem{}, store.ErrNotFound
}

func (m *MemStore) RequestReviewTx(_ context.Context, params store.ReviewRequestParams) (model.SessionMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.tasks[params.Task.ID]; !ok {
		return model.SessionMessage{}, store.ErrNotFound
	}
	m.tasks[params.Task.ID] = cloneTask(params.Task)
	m.appendMessagesLocked(params.Task.ID, params.Messages)
	m.inboxItems[params.Task.ID] = append(m.inboxItems[params.Task.ID], params.InboxItem)
	msgs := m.messages[params.Task.ID]
	return cloneMessage(msgs[len(msgs)-1]), nil
}

func (m *MemStore) ResolveReviewTx(_ context.Context, params store.ReviewResolveParams) (model.Task, []model.SessionMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.tasks[params.Task.ID]; !ok {
		return model.Task{}, nil, store.ErrNotFound
	}

	ts := params.Now
	items := m.inboxItems[params.Task.ID]
	for i := range items {
		if params.InboxItemID != nil && items[i].ID == *params.InboxItemID {
			if items[i].Status != model.InboxStatusPending {
				return model.Task{}, nil, store.ErrInboxItemClosed
			}
			items[i].Status = model.InboxStatusCompleted
			items[i].ResolvedAt = &ts
		} else if params.InboxItemID == nil && items[i].ActionType == model.InboxActionReview && items[i].Status == model.InboxStatusPending {
			items[i].Status = model.InboxStatusCompleted
			items[i].ResolvedAt = &ts
		}
	}
	if params.Approve && params.ExpirePendingInboxReason != "" {
		for i := range items {
			if items[i].Status == model.InboxStatusPending {
				items[i].Status = model.InboxStatusExpired
				items[i].StatusReason = params.ExpirePendingInboxReason
				items[i].ResolvedAt = &ts
			}
		}
	}
	m.inboxItems[params.Task.ID] = items

	m.tasks[params.Task.ID] = cloneTask(params.Task)
	beforeLen := len(m.messages[params.Task.ID])
	m.appendMessagesLocked(params.Task.ID, params.Messages)
	if len(params.NewInboxItems) > 0 {
		m.inboxItems[params.Task.ID] = append(m.inboxItems[params.Task.ID], params.NewInboxItems...)
	}
	appended := make([]model.SessionMessage, 0, len(params.Messages))
	for _, msg := range m.messages[params.Task.ID][beforeLen:] {
		appended = append(appended, cloneMessage(msg))
	}
	return cloneTask(params.Task), appended, nil
}

func (m *MemStore) HasPendingHandover(_ context.Context, taskID uuid.UUID) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, it := range m.inboxItems[taskID] {
		if it.ActionType == model.InboxActionAcceptHandover && it.Status == model.InboxStatusPending {
			return true, nil
		}
	}
	return false, nil
}

func (m *MemStore) CreateHandoverRequestTx(_ context.Context, taskID uuid.UUID, msg model.SessionMessage, item model.InboxItem, now time.Time) (model.SessionMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok {
		return model.SessionMessage{}, store.ErrNotFound
	}
	for _, it := range m.inboxItems[taskID] {
		if it.ActionType == model.InboxActionAcceptHandover && it.Status == model.InboxStatusPending {
			return model.SessionMessage{}, store.ErrHandoverPending
		}
	}
	m.appendMessagesLocked(taskID, []model.SessionMessage{msg})
	m.inboxItems[taskID] = append(m.inboxItems[taskID], item)
	t.UpdatedAt = now
	m.tasks[taskID] = t
	msgs := m.messages[taskID]
	return cloneMessage(msgs[len(msgs)-1]), nil
}

func (m *MemStore) ResolveHandoverTx(_ context.Context, params store.HandoverResolveParams) (model.Task, model.SessionMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[params.TaskID]
	if !ok {
		return model.Task{}, model.SessionMessage{}, store.ErrNotFound
	}
	items := m.inboxItems[params.TaskID]
	idx := -1
	for i, it := range items {
		if it.ID == params.ItemID {
			idx = i
			break
		}
	}
	if idx < 0 || items[idx].RecipientID != params.TargetID {
		return model.Task{}, model.SessionMessage{}, store.ErrNotFound
	}
	if items[idx].Status != model.InboxStatusPending {
		return model.Task{}, model.SessionMessage{}, store.ErrInboxItemClosed
	}

	ts := params.Now
	items[idx].Status = model.InboxStatusCompleted
	items[idx].ResolvedAt = &ts
	m.inboxItems[params.TaskID] = items

	if params.Accept {
		// Swap Owner <-> Participant while preserving Creator role if oldOwner was also Creator!
		rows := m.taskMembers[params.TaskID]
		next := make([]store.TaskMemberRow, 0, len(rows)+2)
		for _, r := range rows {
			if r.AccountID == params.OldOwnerID && r.Role == model.CardRoleOwner {
				continue
			}
			if r.AccountID == params.TargetID && r.Role == model.CardRoleParticipant {
				continue
			}
			next = append(next, r)
		}
		if !params.OldOwnerIsCreator {
			next = append(next, store.TaskMemberRow{
				TaskID:    params.TaskID,
				AccountID: params.OldOwnerID,
				Role:      model.CardRoleParticipant,
				JoinedAt:  ts,
			})
		}
		next = append(next, store.TaskMemberRow{
			TaskID:    params.TaskID,
			AccountID: params.TargetID,
			Role:      model.CardRoleOwner,
			JoinedAt:  ts,
		})
		m.taskMembers[params.TaskID] = next
		t.OwnerID = params.TargetID
	}

	t.UpdatedAt = ts
	m.tasks[params.TaskID] = t
	m.appendMessagesLocked(params.TaskID, []model.SessionMessage{params.EventMsg})
	msgs := m.messages[params.TaskID]
	return cloneTask(t), cloneMessage(msgs[len(msgs)-1]), nil
}

// offboardAccountFromProjectsLocked enforces PRD §4.2 #7 automatic succession & access revocation inside memstore lock.
func (m *MemStore) offboardAccountFromProjectsLocked(leavingID uuid.UUID, projectSet map[uuid.UUID]bool, now time.Time) {
	leavingAcc := m.accounts[leavingID]
	leavingKind := model.SenderKindHuman
	if leavingAcc.Kind == model.AccountKindAgent {
		leavingKind = model.SenderKindAgent
	}

	for tid, t := range m.tasks {
		if projectSet != nil && !projectSet[t.ProjectID] {
			continue
		}

		// Check whether leavingID has any membership on this task
		var hasCreator, hasOwner, hasPart, hasObs bool
		for _, r := range m.taskMembers[tid] {
			if r.AccountID == leavingID {
				switch r.Role {
				case model.CardRoleCreator:
					hasCreator = true
				case model.CardRoleOwner:
					hasOwner = true
				case model.CardRoleParticipant:
					hasPart = true
				case model.CardRoleObserver:
					hasObs = true
				}
			}
		}
		if !hasCreator && !hasOwner && !hasPart && !hasObs {
			continue
		}

		// Expire leaving member's pending inbox items on this task
		ts := now
		items := m.inboxItems[tid]
		for i := range items {
			if items[i].RecipientID == leavingID && items[i].Status == model.InboxStatusPending {
				items[i].Status = model.InboxStatusExpired
				items[i].StatusReason = "member_removed"
				items[i].ResolvedAt = &ts
			}
		}
		m.inboxItems[tid] = items

		// Remove leavingID from task_members (revokes card access immediately on both active & terminal cards)
		kept := make([]store.TaskMemberRow, 0, len(m.taskMembers[tid]))
		for _, r := range m.taskMembers[tid] {
			if r.AccountID == leavingID {
				continue
			}
			kept = append(kept, r)
		}

		// Terminal tasks: only revoke access, do not mutate historical creator/owner succession
		if t.Status.IsTerminal() {
			m.taskMembers[tid] = kept
			continue
		}

		ensureRole := func(rows []store.TaskMemberRow, uid uuid.UUID, role model.CardRole) []store.TaskMemberRow {
			for _, r := range rows {
				if r.AccountID == uid && r.Role == role {
					return rows
				}
			}
			return append(rows, store.TaskMemberRow{TaskID: tid, AccountID: uid, Role: role, JoinedAt: ts})
		}

		removeNonCore := func(rows []store.TaskMemberRow, uid uuid.UUID) []store.TaskMemberRow {
			out := make([]store.TaskMemberRow, 0, len(rows))
			for _, r := range rows {
				if r.AccountID == uid && (r.Role == model.CardRoleParticipant || r.Role == model.CardRoleObserver) {
					continue
				}
				out = append(out, r)
			}
			return out
		}

		switch {
		case t.CreatorID == leavingID && t.OwnerID == leavingID:
			// Both Creator & Owner leave (self-assigned or last remaining) -> Project Admin inherits both
			proj := m.projects[t.ProjectID]
			succID := proj.AdminAccountID
			succAcc := m.accounts[succID]
			t.CreatorID = succID
			t.OwnerID = succID
			t.UpdatedAt = ts
			kept = removeNonCore(kept, succID)
			kept = ensureRole(kept, succID, model.CardRoleCreator)
			kept = ensureRole(kept, succID, model.CardRoleOwner)
			m.taskMembers[tid] = kept
			m.tasks[tid] = t
			evType := "task.offboarding_succession"
			m.appendMessagesLocked(tid, []model.SessionMessage{{
				ID:                 model.NewID(),
				TaskID:             tid,
				Kind:               model.MessageKindOffboardingNotice,
				ReplyMode:          model.ReplyModeNone,
				Mentions:           []model.MessageMention{{AccountID: succID, NameSnapshot: succAcc.DisplayName}},
				EventType:          &evType,
				EventPayload:       map[string]any{"target": succAcc.DisplayName, "role": "creator_owner", "from": leavingAcc.DisplayName},
				SenderNameSnapshot: "System",
				SenderKindSnapshot: model.SenderKindSystem,
				SenderRoleSnapshot: model.SenderRoleSystem,
				CreatedAt:          ts,
			}})

		case t.CreatorID == leavingID:
			// Creator leaves -> Owner inherits Creator
			succID := t.OwnerID
			succAcc := m.accounts[succID]
			t.CreatorID = succID
			t.UpdatedAt = ts
			kept = ensureRole(kept, succID, model.CardRoleCreator)
			m.taskMembers[tid] = kept
			m.tasks[tid] = t
			evType := "task.offboarding_succession"
			sid := leavingID
			m.appendMessagesLocked(tid, []model.SessionMessage{{
				ID:                 model.NewID(),
				TaskID:             tid,
				Kind:               model.MessageKindOffboardingNotice,
				ReplyMode:          model.ReplyModeNone,
				Mentions:           []model.MessageMention{{AccountID: succID, NameSnapshot: succAcc.DisplayName}},
				EventType:          &evType,
				EventPayload:       map[string]any{"target": succAcc.DisplayName, "role": "creator", "from": leavingAcc.DisplayName},
				SenderID:           &sid,
				SenderNameSnapshot: leavingAcc.DisplayName,
				SenderKindSnapshot: leavingKind,
				SenderRoleSnapshot: model.SenderRoleCreator,
				CreatedAt:          ts,
			}})

		case t.OwnerID == leavingID:
			// Owner leaves -> Creator inherits Owner
			succID := t.CreatorID
			succAcc := m.accounts[succID]
			t.OwnerID = succID
			t.UpdatedAt = ts
			kept = ensureRole(kept, succID, model.CardRoleOwner)
			m.taskMembers[tid] = kept
			m.tasks[tid] = t
			evType := "task.offboarding_succession"
			sid := leavingID
			m.appendMessagesLocked(tid, []model.SessionMessage{{
				ID:                 model.NewID(),
				TaskID:             tid,
				Kind:               model.MessageKindOffboardingNotice,
				ReplyMode:          model.ReplyModeNone,
				Mentions:           []model.MessageMention{{AccountID: succID, NameSnapshot: succAcc.DisplayName}},
				EventType:          &evType,
				EventPayload:       map[string]any{"target": succAcc.DisplayName, "role": "owner", "from": leavingAcc.DisplayName},
				SenderID:           &sid,
				SenderNameSnapshot: leavingAcc.DisplayName,
				SenderKindSnapshot: leavingKind,
				SenderRoleSnapshot: model.SenderRoleOwner,
				CreatedAt:          ts,
			}})

		default:
			// Participant or Observer leaves -> access revoked, member_removed event appended, historical messages kept!
			removedRole := string(model.CardRoleObserver)
			if hasPart {
				removedRole = string(model.CardRoleParticipant)
			}
			t.UpdatedAt = ts
			m.taskMembers[tid] = kept
			m.tasks[tid] = t
			evType := "task.member_removed"
			m.appendMessagesLocked(tid, []model.SessionMessage{{
				ID:                 model.NewID(),
				TaskID:             tid,
				Kind:               model.MessageKindSystemEvent,
				ReplyMode:          model.ReplyModeNone,
				EventType:          &evType,
				EventPayload:       map[string]any{"target": leavingAcc.DisplayName, "role": removedRole},
				SenderNameSnapshot: "System",
				SenderKindSnapshot: model.SenderKindSystem,
				SenderRoleSnapshot: model.SenderRoleSystem,
				CreatedAt:          ts,
			}})
		}
	}
}
