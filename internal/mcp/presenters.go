package mcp

import (
	"time"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/store"
)

func presentAccount(a model.Account) map[string]any {
	var ownerID *string
	if a.AgentOwnerID != nil {
		s := a.AgentOwnerID.String()
		ownerID = &s
	}
	return map[string]any{
		"id":              a.ID.String(),
		"kind":            string(a.Kind),
		"username":        a.Username,
		"display_name":    a.DisplayName,
		"email":           a.Email,
		"is_global_admin": a.IsGlobalAdmin,
		"agent_owner_id":  ownerID,
		"status":          string(a.Status),
		"locale":          string(a.Locale),
		"theme":           string(a.Theme),
		"created_at":      a.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func presentTeam(t model.Team) map[string]any {
	return map[string]any{
		"id":               t.ID.String(),
		"name":             t.Name,
		"timezone":         t.Timezone,
		"admin_account_id": t.AdminAccountID.String(),
		"created_at":       t.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func presentProject(p model.Project) map[string]any {
	return map[string]any{
		"id":               p.ID.String(),
		"team_id":          p.TeamID.String(),
		"name":             p.Name,
		"description":      p.Description,
		"admin_account_id": p.AdminAccountID.String(),
		"created_at":       p.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func presentTaskSummary(v service.TaskSummaryView) map[string]any {
	t := v.Bundle.Task
	var pausedFrom, completedAt, cancelledAt *string
	if t.PausedFromStatus != nil {
		s := string(*t.PausedFromStatus)
		pausedFrom = &s
	}
	if t.CompletedAt != nil {
		s := t.CompletedAt.UTC().Format(time.RFC3339)
		completedAt = &s
	}
	if t.CancelledAt != nil {
		s := t.CancelledAt.UTC().Format(time.RFC3339)
		cancelledAt = &s
	}
	roles := make([]string, 0, len(v.ViewerRoles))
	for _, r := range v.ViewerRoles {
		roles = append(roles, string(r))
	}
	return map[string]any{
		"id":                 t.ID.String(),
		"team_id":            v.Bundle.Team.ID.String(),
		"team_name":          v.Bundle.Team.Name,
		"team_timezone":      v.Bundle.Team.Timezone,
		"project_id":         v.Bundle.Project.ID.String(),
		"project_name":       v.Bundle.Project.Name,
		"title":              t.Title,
		"priority":           string(t.Priority),
		"status":             string(t.Status),
		"paused_from_status": pausedFrom,
		"planned_start_date": t.PlannedStartDate.String(),
		"planned_due_date":   t.PlannedDueDate.String(),
		"start_locked":       t.StartLocked,
		"team_today":         v.TeamToday.String(),
		"days_remaining":     v.DaysRemaining,
		"overdue_days":       v.OverdueDays,
		"creator_id":         t.CreatorID.String(),
		"creator_name":       v.Bundle.CreatorName,
		"owner_id":           t.OwnerID.String(),
		"owner_name":         v.Bundle.OwnerName,
		"viewer_role":        v.ViewerRole,
		"viewer_roles":       roles,
		"card_color":         string(v.CardColor),
		"dual_badge":         v.DualBadge,
		"completed_at":       completedAt,
		"cancelled_at":       cancelledAt,
		"created_at":         t.CreatedAt.UTC().Format(time.RFC3339),
		"updated_at":         t.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func presentChecklistItem(it model.TaskChecklistItem) map[string]any {
	return map[string]any{
		"id":         it.ID.String(),
		"task_id":    it.TaskID.String(),
		"title":      it.Title,
		"checked":    it.Checked,
		"position":   it.Position,
		"updated_by": it.UpdatedBy.String(),
		"updated_at": it.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func presentTaskMember(m model.TaskMember) map[string]any {
	roles := make([]string, 0, len(m.Roles))
	for _, r := range m.Roles {
		roles = append(roles, string(r))
	}
	return map[string]any{
		"account_id":   m.AccountID.String(),
		"username":     m.Username,
		"display_name": m.DisplayName,
		"kind":         string(m.Kind),
		"status":       string(m.Status),
		"roles":        roles,
		"joined_at":    m.JoinedAt.UTC().Format(time.RFC3339),
	}
}

func presentTaskDetail(d service.TaskDetailView) map[string]any {
	out := presentTaskSummary(d.Summary)
	cf := make([]map[string]string, 0, len(d.Summary.Bundle.Task.CustomFields))
	for _, f := range d.Summary.Bundle.Task.CustomFields {
		cf = append(cf, map[string]string{"key": f.Key, "value": f.Value})
	}
	cl := make([]map[string]any, 0, len(d.Summary.Bundle.Checklist))
	for _, it := range d.Summary.Bundle.Checklist {
		cl = append(cl, presentChecklistItem(it))
	}
	members := make([]map[string]any, 0, len(d.Summary.Bundle.Members))
	for _, m := range d.Summary.Bundle.Members {
		members = append(members, presentTaskMember(m))
	}
	pauses := make([]map[string]any, 0, len(d.Summary.Bundle.PauseIntervals))
	for _, pi := range d.Summary.Bundle.PauseIntervals {
		var resAt, resDate *string
		if pi.ResumedAt != nil {
			s := pi.ResumedAt.UTC().Format(time.RFC3339)
			resAt = &s
		}
		if pi.ResumedDate != nil {
			s := pi.ResumedDate.String()
			resDate = &s
		}
		pauses = append(pauses, map[string]any{
			"id":           pi.ID.String(),
			"paused_at":    pi.PausedAt.UTC().Format(time.RFC3339),
			"paused_date":  pi.PausedDate.String(),
			"resumed_at":   resAt,
			"resumed_date": resDate,
		})
	}
	a := d.AllowedActions
	out["goal"] = d.Summary.Bundle.Task.Goal
	out["acceptance_criteria"] = d.Summary.Bundle.Task.AcceptanceCriteria
	out["custom_fields"] = cf
	out["checklist"] = cl
	out["members"] = members
	out["pause_intervals"] = pauses
	out["allowed_actions"] = map[string]bool{
		"edit_core":               a.EditCore,
		"edit_start_date_any":     a.EditStartDateAny,
		"edit_start_date_earlier": a.EditStartDateEarlier,
		"manage_checklist":        a.ManageChecklist,
		"edit_custom_fields":      a.EditCustomFields,
		"manage_members":          a.ManageMembers,
		"direct_complete":         a.DirectComplete,
		"pause":                   a.Pause,
		"resume":                  a.Resume,
		"cancel":                  a.Cancel,
		"request_review":          a.RequestReview,
		"review":                  a.Review,
		"request_handover":        a.RequestHandover,
	}
	return out
}

func presentSessionMessage(m model.SessionMessage, recallable bool) map[string]any {
	var parentID, senderID, resolvedByID, resolvedAt, recalledAt *string
	if m.ParentMessageID != nil {
		s := m.ParentMessageID.String()
		parentID = &s
	}
	if m.SenderID != nil {
		s := m.SenderID.String()
		senderID = &s
	}
	if m.ResolvedByID != nil {
		s := m.ResolvedByID.String()
		resolvedByID = &s
	}
	if m.ResolvedAt != nil {
		s := m.ResolvedAt.UTC().Format(time.RFC3339)
		resolvedAt = &s
	}
	if m.RecalledAt != nil {
		s := m.RecalledAt.UTC().Format(time.RFC3339)
		recalledAt = &s
	}
	links := m.Links
	if links == nil {
		links = []string{}
	}
	mentions := make([]map[string]string, 0, len(m.Mentions))
	for _, mn := range m.Mentions {
		mentions = append(mentions, map[string]string{
			"account_id":    mn.AccountID.String(),
			"name_snapshot": mn.NameSnapshot,
		})
	}
	content := m.Content
	if m.RecalledAt != nil {
		// Soft-recall invariant: NEVER leak original content or links of recalled messages via MCP.
		content = ""
		links = []string{}
		recallable = false
	}
	return map[string]any{
		"id":                   m.ID.String(),
		"task_id":              m.TaskID.String(),
		"seq":                  m.Seq,
		"kind":                 string(m.Kind),
		"reply_mode":           string(m.ReplyMode),
		"parent_message_id":    parentID,
		"content":              content,
		"links":                links,
		"mentions":             mentions,
		"event_type":           m.EventType,
		"event_payload":        m.EventPayload,
		"sender_id":            senderID,
		"sender_name_snapshot": m.SenderNameSnapshot,
		"sender_kind_snapshot": string(m.SenderKindSnapshot),
		"sender_role_snapshot": string(m.SenderRoleSnapshot),
		"resolved_by_id":       resolvedByID,
		"resolved_by_name":     m.ResolvedByNameSnapshot,
		"resolved_at":          resolvedAt,
		"recalled_at":          recalledAt,
		"recallable_by_sender": recallable,
		"created_at":           m.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func presentInboxItem(in store.InboxItemWithMessage) map[string]any {
	it := in.Item
	var reqID, resolvedAt *string
	if it.RequesterID != nil {
		s := it.RequesterID.String()
		reqID = &s
	}
	if it.ResolvedAt != nil {
		s := it.ResolvedAt.UTC().Format(time.RFC3339)
		resolvedAt = &s
	}
	return map[string]any{
		"id":                      it.ID.String(),
		"task_id":                 it.TaskID.String(),
		"message_id":              it.MessageID.String(),
		"recipient_id":            it.RecipientID.String(),
		"action_type":             string(it.ActionType),
		"requester_id":            reqID,
		"requester_name_snapshot": it.RequesterNameSnapshot,
		"status":                  string(it.Status),
		"status_reason":           it.StatusReason,
		"superseded_by_name":      it.SupersededByName,
		"created_at":              it.CreatedAt.UTC().Format(time.RFC3339),
		"resolved_at":             resolvedAt,
		"message":                 presentSessionMessage(in.Message, false),
	}
}

func presentInboxResult(res service.InboxResult) map[string]any {
	sessions := make([]map[string]any, 0, len(res.Sessions))
	for _, s := range res.Sessions {
		items := make([]map[string]any, 0, len(s.Items))
		for _, it := range s.Items {
			items = append(items, presentInboxItem(it))
		}
		waiting := s.WaitingOn
		if waiting == nil {
			waiting = []string{}
		}
		sessions = append(sessions, map[string]any{
			"task":                presentTaskSummary(s.Task),
			"pending_count":       s.PendingCount,
			"earliest_pending_at": s.EarliestPendingAt.UTC().Format(time.RFC3339),
			"waiting_on":          waiting,
			"items":               items,
		})
	}
	return map[string]any{
		"sessions":      sessions,
		"total_pending": res.TotalPending,
	}
}

func presentKanbanColumn(c service.KanbanColumn) map[string]any {
	items := make([]map[string]any, 0, len(c.Items))
	for _, it := range c.Items {
		items = append(items, presentTaskSummary(it))
	}
	return map[string]any{
		"items":    items,
		"total":    c.Total,
		"has_more": c.HasMore,
	}
}
