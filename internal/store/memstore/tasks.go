package memstore

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/domain/schedule"
	"github.com/nosignal0k/flow/internal/store"
)

func cloneCustomFields(in []model.CustomField) []model.CustomField {
	if len(in) == 0 {
		return []model.CustomField{}
	}
	out := make([]model.CustomField, len(in))
	copy(out, in)
	return out
}

func cloneTask(t model.Task) model.Task {
	t.CustomFields = cloneCustomFields(t.CustomFields)
	if len(t.LastReviewLinks) > 0 {
		cp := make([]string, len(t.LastReviewLinks))
		copy(cp, t.LastReviewLinks)
		t.LastReviewLinks = cp
	} else {
		t.LastReviewLinks = []string{}
	}
	return t
}

func cloneMessage(msg model.SessionMessage) model.SessionMessage {
	if len(msg.Links) > 0 {
		cp := make([]string, len(msg.Links))
		copy(cp, msg.Links)
		msg.Links = cp
	} else {
		msg.Links = []string{}
	}
	if len(msg.Mentions) > 0 {
		cp := make([]model.MessageMention, len(msg.Mentions))
		copy(cp, msg.Mentions)
		msg.Mentions = cp
	} else {
		msg.Mentions = []model.MessageMention{}
	}
	if msg.EventPayload != nil {
		cp := make(map[string]any, len(msg.EventPayload))
		for k, v := range msg.EventPayload {
			cp[k] = v
		}
		msg.EventPayload = cp
	}
	return msg
}

func (m *MemStore) appendMessagesLocked(taskID uuid.UUID, msgs []model.SessionMessage) {
	if len(msgs) == 0 {
		return
	}
	existing := m.messages[taskID]
	var maxSeq int64
	if len(existing) > 0 {
		maxSeq = existing[len(existing)-1].Seq
	}
	for _, msg := range msgs {
		maxSeq++
		msg.TaskID = taskID
		msg.Seq = maxSeq
		existing = append(existing, cloneMessage(msg))
	}
	m.messages[taskID] = existing
}

func (m *MemStore) buildTaskBundleLocked(taskID uuid.UUID) (store.TaskBundle, bool) {
	t, ok := m.tasks[taskID]
	if !ok {
		return store.TaskBundle{}, false
	}
	proj := m.enrichProjectLocked(m.projects[t.ProjectID])
	team := m.enrichTeamLocked(m.teams[proj.TeamID])

	creatorName := ""
	if c, ok := m.accounts[t.CreatorID]; ok {
		creatorName = c.DisplayName
	}
	ownerName := ""
	if o, ok := m.accounts[t.OwnerID]; ok {
		ownerName = o.DisplayName
	}

	// Group task_members rows per account
	memberMap := make(map[uuid.UUID]*model.TaskMember)
	memberOrder := make([]uuid.UUID, 0)
	for _, row := range m.taskMembers[taskID] {
		tm, exists := memberMap[row.AccountID]
		if !exists {
			acc := m.accounts[row.AccountID]
			tm = &model.TaskMember{
				TaskID:      taskID,
				AccountID:   row.AccountID,
				Username:    acc.Username,
				DisplayName: acc.DisplayName,
				Kind:        acc.Kind,
				Status:      acc.Status,
				Roles:       []model.CardRole{row.Role},
				JoinedAt:    row.JoinedAt,
			}
			memberMap[row.AccountID] = tm
			memberOrder = append(memberOrder, row.AccountID)
		} else {
			tm.Roles = append(tm.Roles, row.Role)
			if row.JoinedAt.Before(tm.JoinedAt) {
				tm.JoinedAt = row.JoinedAt
			}
		}
	}
	members := make([]model.TaskMember, 0, len(memberOrder))
	for _, id := range memberOrder {
		members = append(members, *memberMap[id])
	}

	cl := make([]model.TaskChecklistItem, len(m.checklists[taskID]))
	copy(cl, m.checklists[taskID])
	sort.Slice(cl, func(i, j int) bool { return cl[i].Position < cl[j].Position })

	pauses := make([]model.TaskPauseInterval, len(m.pauseIntervals[taskID]))
	copy(pauses, m.pauseIntervals[taskID])
	sort.Slice(pauses, func(i, j int) bool { return pauses[i].PausedAt.Before(pauses[j].PausedAt) })

	return store.TaskBundle{
		Task:           cloneTask(t),
		Team:           team,
		Project:        proj,
		CreatorName:    creatorName,
		OwnerName:      ownerName,
		Members:        members,
		Checklist:      cl,
		PauseIntervals: pauses,
	}, true
}

func (m *MemStore) CreateTask(_ context.Context, task model.Task, members []store.TaskMemberRow, checklist []model.TaskChecklistItem, initialMessages []model.SessionMessage, initialInbox []model.InboxItem) (model.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.projects[task.ProjectID]; !ok {
		return model.Task{}, store.ErrNotFound
	}
	t := cloneTask(task)
	m.tasks[t.ID] = t

	rows := make([]store.TaskMemberRow, len(members))
	copy(rows, members)
	m.taskMembers[t.ID] = rows

	cl := make([]model.TaskChecklistItem, len(checklist))
	copy(cl, checklist)
	m.checklists[t.ID] = cl

	m.appendMessagesLocked(t.ID, initialMessages)
	if len(initialInbox) > 0 {
		cp := make([]model.InboxItem, len(initialInbox))
		copy(cp, initialInbox)
		m.inboxItems[t.ID] = append(m.inboxItems[t.ID], cp...)
	}
	return cloneTask(t), nil
}

func (m *MemStore) GetTaskBundle(_ context.Context, taskID uuid.UUID) (store.TaskBundle, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	b, ok := m.buildTaskBundleLocked(taskID)
	if !ok {
		return store.TaskBundle{}, store.ErrNotFound
	}
	return b, nil
}

func (m *MemStore) ListAccessibleTasks(_ context.Context, viewerID uuid.UUID, isGlobalAdmin bool, filter store.TaskQueryFilter) ([]store.TaskBundle, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	q := strings.TrimSpace(filter.SearchQ)
	type scoredBundle struct {
		bundle store.TaskBundle
		score  float64
	}
	scored := make([]scoredBundle, 0)

	for id := range m.tasks {
		b, ok := m.buildTaskBundleLocked(id)
		if !ok {
			continue
		}

		// Visibility check: explicit card member OR Global/Team/Project Admin
		visible := isGlobalAdmin || b.Team.AdminAccountID == viewerID || b.Project.AdminAccountID == viewerID
		if !visible {
			for _, mem := range b.Members {
				if mem.AccountID == viewerID {
					visible = true
					break
				}
			}
		}
		if !visible {
			continue
		}

		if filter.TeamID != nil && b.Team.ID != *filter.TeamID {
			continue
		}
		if filter.ProjectID != nil && b.Project.ID != *filter.ProjectID {
			continue
		}
		if filter.Priority != nil && b.Task.Priority != *filter.Priority {
			continue
		}
		if filter.Status != nil && b.Task.Status != *filter.Status {
			continue
		}
		if filter.MemberID != nil {
			found := false
			for _, mem := range b.Members {
				if mem.AccountID == *filter.MemberID {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}

		var score float64
		if q != "" {
			var matched bool
			matched, score = fuzzyMatchTitle(b.Task.Title, q)
			if !matched {
				continue
			}
		}
		scored = append(scored, scoredBundle{bundle: b, score: score})
	}

	if q != "" {
		sort.Slice(scored, func(i, j int) bool {
			if scored[i].score != scored[j].score {
				return scored[i].score > scored[j].score
			}
			return scored[i].bundle.Task.UpdatedAt.After(scored[j].bundle.Task.UpdatedAt)
		})
	}

	out := make([]store.TaskBundle, 0, len(scored))
	for _, s := range scored {
		out = append(out, s.bundle)
	}
	return out, nil
}

// fuzzyMatchTitle mimics pg_trgm/ILIKE behavior offline for memstore tests (English + CJK).
func fuzzyMatchTitle(title, query string) (bool, float64) {
	tLower := strings.ToLower(title)
	qLower := strings.ToLower(strings.TrimSpace(query))
	if qLower == "" {
		return true, 1.0
	}
	if tLower == qLower {
		return true, 1.0
	}
	if strings.Contains(tLower, qLower) {
		return true, 0.9
	}

	// Token overlap / subsequence check for multi-term or typo-tolerant queries
	tRunes := []rune(tLower)
	qRunes := []rune(qLower)
	if len(qRunes) >= 2 {
		// Bigram Dice coefficient (similar to pg_trgm)
		tBigrams := make(map[string]struct{}, len(tRunes))
		for i := 0; i < len(tRunes)-1; i++ {
			tBigrams[string(tRunes[i:i+2])] = struct{}{}
		}
		matches := 0
		totalQ := len(qRunes) - 1
		for i := 0; i < totalQ; i++ {
			if _, ok := tBigrams[string(qRunes[i:i+2])]; ok {
				matches++
			}
		}
		if len(tBigrams)+totalQ > 0 {
			dice := float64(2*matches) / float64(len(tBigrams)+totalQ)
			if dice >= 0.25 {
				return true, dice
			}
		}
	}

	// Ordered subsequence match (e.g. "kbn" -> "Kanban")
	qi := 0
	for _, r := range tRunes {
		if qi < len(qRunes) && r == qRunes[qi] {
			qi++
		}
	}
	if qi == len(qRunes) && len(qRunes) >= 2 {
		return true, 0.35
	}
	return false, 0
}

func (m *MemStore) UpdateTaskFields(_ context.Context, task model.Task, events []model.SessionMessage) (model.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.tasks[task.ID]; !ok {
		return model.Task{}, store.ErrNotFound
	}
	t := cloneTask(task)
	m.tasks[t.ID] = t
	m.appendMessagesLocked(t.ID, events)
	return cloneTask(t), nil
}

func (m *MemStore) AddChecklistItem(_ context.Context, item model.TaskChecklistItem, event model.SessionMessage) (model.TaskChecklistItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[item.TaskID]
	if !ok {
		return model.TaskChecklistItem{}, store.ErrNotFound
	}
	maxPos := 0
	for _, existing := range m.checklists[item.TaskID] {
		if existing.Position > maxPos {
			maxPos = existing.Position
		}
	}
	item.Position = maxPos + 1
	m.checklists[item.TaskID] = append(m.checklists[item.TaskID], item)
	t.UpdatedAt = item.UpdatedAt
	m.tasks[t.ID] = t
	m.appendMessagesLocked(item.TaskID, []model.SessionMessage{event})
	return item, nil
}

func (m *MemStore) GetChecklistItem(_ context.Context, taskID, itemID uuid.UUID) (model.TaskChecklistItem, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, it := range m.checklists[taskID] {
		if it.ID == itemID {
			return it, nil
		}
	}
	return model.TaskChecklistItem{}, store.ErrNotFound
}

func (m *MemStore) UpdateChecklistItem(_ context.Context, taskID, itemID uuid.UUID, title *string, checked *bool, updatedBy uuid.UUID, now time.Time, events []model.SessionMessage) (model.TaskChecklistItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := m.checklists[taskID]
	for i := range items {
		if items[i].ID == itemID {
			if title != nil {
				items[i].Title = *title
			}
			if checked != nil {
				items[i].Checked = *checked
			}
			items[i].UpdatedBy = updatedBy
			items[i].UpdatedAt = now
			m.checklists[taskID] = items
			if t, ok := m.tasks[taskID]; ok {
				t.UpdatedAt = now
				m.tasks[taskID] = t
			}
			m.appendMessagesLocked(taskID, events)
			return items[i], nil
		}
	}
	return model.TaskChecklistItem{}, store.ErrNotFound
}

func (m *MemStore) DeleteChecklistItem(_ context.Context, taskID, itemID uuid.UUID, now time.Time, event model.SessionMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := m.checklists[taskID]
	idx := -1
	for i := range items {
		if items[i].ID == itemID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return store.ErrNotFound
	}
	m.checklists[taskID] = append(items[:idx], items[idx+1:]...)
	if t, ok := m.tasks[taskID]; ok {
		t.UpdatedAt = now
		m.tasks[taskID] = t
	}
	m.appendMessagesLocked(taskID, []model.SessionMessage{event})
	return nil
}

func (m *MemStore) UpsertTaskMember(_ context.Context, taskID, accountID uuid.UUID, role model.CardRole, removeObserver bool, now time.Time, event model.SessionMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok {
		return store.ErrNotFound
	}
	rows := m.taskMembers[taskID]
	filtered := make([]store.TaskMemberRow, 0, len(rows)+1)
	alreadyHasRole := false
	for _, r := range rows {
		if r.AccountID == accountID && removeObserver && r.Role == model.CardRoleObserver {
			continue
		}
		if r.AccountID == accountID && r.Role == role {
			alreadyHasRole = true
		}
		filtered = append(filtered, r)
	}
	if !alreadyHasRole {
		filtered = append(filtered, store.TaskMemberRow{
			TaskID:    taskID,
			AccountID: accountID,
			Role:      role,
			JoinedAt:  now,
		})
	}
	m.taskMembers[taskID] = filtered
	t.UpdatedAt = now
	m.tasks[taskID] = t
	m.appendMessagesLocked(taskID, []model.SessionMessage{event})
	return nil
}

func (m *MemStore) RemoveTaskMember(_ context.Context, taskID, accountID uuid.UUID, now time.Time, event model.SessionMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok {
		return store.ErrNotFound
	}
	rows := m.taskMembers[taskID]
	filtered := make([]store.TaskMemberRow, 0, len(rows))
	removed := false
	for _, r := range rows {
		if r.AccountID == accountID && (r.Role == model.CardRoleParticipant || r.Role == model.CardRoleObserver) {
			removed = true
			continue
		}
		filtered = append(filtered, r)
	}
	if !removed {
		return store.ErrNotFound
	}
	m.taskMembers[taskID] = filtered

	// Expire target's pending inbox items on this task while preserving all historical session_messages untouched!
	inbox := m.inboxItems[taskID]
	for i := range inbox {
		if inbox[i].RecipientID == accountID && inbox[i].Status == model.InboxStatusPending {
			ts := now
			inbox[i].Status = model.InboxStatusExpired
			inbox[i].StatusReason = "member_removed"
			inbox[i].ResolvedAt = &ts
		}
	}
	m.inboxItems[taskID] = inbox

	t.UpdatedAt = now
	m.tasks[taskID] = t
	m.appendMessagesLocked(taskID, []model.SessionMessage{event})
	return nil
}

func (m *MemStore) TransitionTaskState(_ context.Context, params store.StateTransitionParams) (model.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.tasks[params.Task.ID]; !ok {
		return model.Task{}, store.ErrNotFound
	}
	t := cloneTask(params.Task)
	m.tasks[t.ID] = t

	if params.OpenPauseInterval != nil {
		m.pauseIntervals[t.ID] = append(m.pauseIntervals[t.ID], *params.OpenPauseInterval)
	}
	if params.ClosePauseResumedAt != nil {
		intervals := m.pauseIntervals[t.ID]
		for i := range intervals {
			if intervals[i].ResumedAt == nil {
				ts := *params.ClosePauseResumedAt
				intervals[i].ResumedAt = &ts
				if params.ClosePauseResumedDate != nil {
					d := *params.ClosePauseResumedDate
					intervals[i].ResumedDate = &d
				}
				if params.ClosePauseResumedBy != nil {
					by := *params.ClosePauseResumedBy
					intervals[i].ResumedBy = &by
				}
			}
		}
		m.pauseIntervals[t.ID] = intervals
	}
	if params.ExpirePendingInboxReason != "" {
		inbox := m.inboxItems[t.ID]
		for i := range inbox {
			if inbox[i].Status == model.InboxStatusPending {
				ts := params.Now
				inbox[i].Status = model.InboxStatusExpired
				inbox[i].StatusReason = params.ExpirePendingInboxReason
				inbox[i].ResolvedAt = &ts
			}
		}
		m.inboxItems[t.ID] = inbox
	}

	m.appendMessagesLocked(t.ID, params.Messages)
	if len(params.InboxItems) > 0 {
		m.inboxItems[t.ID] = append(m.inboxItems[t.ID], params.InboxItems...)
	}
	return cloneTask(t), nil
}

func (m *MemStore) AutoStartDueTasks(_ context.Context, now time.Time) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for id, t := range m.tasks {
		if t.Status != model.TaskStatusUnstarted {
			continue
		}
		proj, ok := m.projects[t.ProjectID]
		if !ok {
			continue
		}
		team, ok := m.teams[proj.TeamID]
		if !ok {
			continue
		}
		today, err := schedule.TodayInTimezone(now, team.Timezone)
		if err != nil {
			continue
		}
		if !schedule.ShouldAutoStart(t.Status, t.PlannedStartDate, today) {
			continue
		}
		t.Status = model.TaskStatusInProgress
		t.StartLocked = true
		t.UpdatedAt = now
		m.tasks[id] = t
		evType := "task.auto_started"
		m.appendMessagesLocked(id, []model.SessionMessage{{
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
		}})
		count++
	}
	return count, nil
}

func (m *MemStore) ListTaskMessages(_ context.Context, taskID uuid.UUID, afterSeq int64, limit int) ([]model.SessionMessage, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, ok := m.tasks[taskID]; !ok {
		return nil, store.ErrNotFound
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out := make([]model.SessionMessage, 0)
	for _, msg := range m.messages[taskID] {
		if msg.Seq > afterSeq {
			out = append(out, cloneMessage(msg))
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (m *MemStore) ListTaskInboxItems(_ context.Context, taskID uuid.UUID) ([]model.InboxItem, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, ok := m.tasks[taskID]; !ok {
		return nil, store.ErrNotFound
	}
	items := m.inboxItems[taskID]
	out := make([]model.InboxItem, len(items))
	copy(out, items)
	return out, nil
}
