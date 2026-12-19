package httpapi

import (
	"time"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/service"
)

type AllowedActionsDTO struct {
	EditCore             bool `json:"edit_core"`
	EditStartDateAny     bool `json:"edit_start_date_any"`
	EditStartDateEarlier bool `json:"edit_start_date_earlier"`
	ManageChecklist      bool `json:"manage_checklist"`
	EditCustomFields     bool `json:"edit_custom_fields"`
	ManageMembers        bool `json:"manage_members"`
	DirectComplete       bool `json:"direct_complete"`
	Pause                bool `json:"pause"`
	Resume               bool `json:"resume"`
	Cancel               bool `json:"cancel"`
	RequestReview        bool `json:"request_review"`
	Review               bool `json:"review"`
	RequestHandover      bool `json:"request_handover"`
}

func toAllowedActionsDTO(a service.AllowedActions) AllowedActionsDTO {
	return AllowedActionsDTO{
		EditCore:             a.EditCore,
		EditStartDateAny:     a.EditStartDateAny,
		EditStartDateEarlier: a.EditStartDateEarlier,
		ManageChecklist:      a.ManageChecklist,
		EditCustomFields:     a.EditCustomFields,
		ManageMembers:        a.ManageMembers,
		DirectComplete:       a.DirectComplete,
		Pause:                a.Pause,
		Resume:               a.Resume,
		Cancel:               a.Cancel,
		RequestReview:        a.RequestReview,
		Review:               a.Review,
		RequestHandover:      a.RequestHandover,
	}
}

type TaskSummaryDTO struct {
	ID               string   `json:"id"`
	TeamID           string   `json:"team_id"`
	TeamName         string   `json:"team_name"`
	TeamTimezone     string   `json:"team_timezone"`
	ProjectID        string   `json:"project_id"`
	ProjectName      string   `json:"project_name"`
	Title            string   `json:"title"`
	Priority         string   `json:"priority"`
	Status           string   `json:"status"`
	PausedFromStatus *string  `json:"paused_from_status"`
	PlannedStartDate string   `json:"planned_start_date"`
	PlannedDueDate   string   `json:"planned_due_date"`
	StartLocked      bool     `json:"start_locked"`
	TeamToday        string   `json:"team_today"`
	DaysRemaining    int      `json:"days_remaining"`
	OverdueDays      int      `json:"overdue_days"`
	CreatorID        string   `json:"creator_id"`
	CreatorName      string   `json:"creator_name"`
	OwnerID          string   `json:"owner_id"`
	OwnerName        string   `json:"owner_name"`
	ViewerRole       string   `json:"viewer_role"`
	ViewerRoles      []string `json:"viewer_roles"`
	CardColor        string   `json:"card_color"`
	DualBadge        bool     `json:"dual_badge"`
	CompletedAt      *string  `json:"completed_at"`
	CancelledAt      *string  `json:"cancelled_at"`
	CreatedAt        string   `json:"created_at"`
	UpdatedAt        string   `json:"updated_at"`
}

func toTaskSummaryDTO(v service.TaskSummaryView) TaskSummaryDTO {
	t := v.Bundle.Task
	var pausedFrom *string
	if t.PausedFromStatus != nil {
		s := string(*t.PausedFromStatus)
		pausedFrom = &s
	}
	var completedAt, cancelledAt *string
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
	return TaskSummaryDTO{
		ID:               t.ID.String(),
		TeamID:           v.Bundle.Team.ID.String(),
		TeamName:         v.Bundle.Team.Name,
		TeamTimezone:     v.Bundle.Team.Timezone,
		ProjectID:        v.Bundle.Project.ID.String(),
		ProjectName:      v.Bundle.Project.Name,
		Title:            t.Title,
		Priority:         string(t.Priority),
		Status:           string(t.Status),
		PausedFromStatus: pausedFrom,
		PlannedStartDate: t.PlannedStartDate.String(),
		PlannedDueDate:   t.PlannedDueDate.String(),
		StartLocked:      t.StartLocked,
		TeamToday:        v.TeamToday.String(),
		DaysRemaining:    v.DaysRemaining,
		OverdueDays:      v.OverdueDays,
		CreatorID:        t.CreatorID.String(),
		CreatorName:      v.Bundle.CreatorName,
		OwnerID:          t.OwnerID.String(),
		OwnerName:        v.Bundle.OwnerName,
		ViewerRole:       v.ViewerRole,
		ViewerRoles:      roles,
		CardColor:        string(v.CardColor),
		DualBadge:        v.DualBadge,
		CompletedAt:      completedAt,
		CancelledAt:      cancelledAt,
		CreatedAt:        t.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:        t.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

type TaskMemberDTO struct {
	AccountID   string   `json:"account_id"`
	Username    string   `json:"username"`
	DisplayName string   `json:"display_name"`
	Kind        string   `json:"kind"`
	Status      string   `json:"status"`
	Roles       []string `json:"roles"`
	JoinedAt    string   `json:"joined_at"`
}

func toTaskMemberDTO(m model.TaskMember) TaskMemberDTO {
	roles := make([]string, 0, len(m.Roles))
	for _, r := range m.Roles {
		roles = append(roles, string(r))
	}
	return TaskMemberDTO{
		AccountID:   m.AccountID.String(),
		Username:    m.Username,
		DisplayName: m.DisplayName,
		Kind:        string(m.Kind),
		Status:      string(m.Status),
		Roles:       roles,
		JoinedAt:    m.JoinedAt.UTC().Format(time.RFC3339),
	}
}

type ChecklistItemDTO struct {
	ID        string `json:"id"`
	TaskID    string `json:"task_id"`
	Title     string `json:"title"`
	Checked   bool   `json:"checked"`
	Position  int    `json:"position"`
	UpdatedBy string `json:"updated_by"`
	UpdatedAt string `json:"updated_at"`
}

func toChecklistItemDTO(it model.TaskChecklistItem) ChecklistItemDTO {
	return ChecklistItemDTO{
		ID:        it.ID.String(),
		TaskID:    it.TaskID.String(),
		Title:     it.Title,
		Checked:   it.Checked,
		Position:  it.Position,
		UpdatedBy: it.UpdatedBy.String(),
		UpdatedAt: it.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

type CustomFieldDTO struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type PauseIntervalDTO struct {
	ID          string  `json:"id"`
	PausedAt    string  `json:"paused_at"`
	PausedDate  string  `json:"paused_date"`
	ResumedAt   *string `json:"resumed_at"`
	ResumedDate *string `json:"resumed_date"`
}

func toPauseIntervalDTO(pi model.TaskPauseInterval) PauseIntervalDTO {
	var resAt, resDate *string
	if pi.ResumedAt != nil {
		s := pi.ResumedAt.UTC().Format(time.RFC3339)
		resAt = &s
	}
	if pi.ResumedDate != nil {
		s := pi.ResumedDate.String()
		resDate = &s
	}
	return PauseIntervalDTO{
		ID:          pi.ID.String(),
		PausedAt:    pi.PausedAt.UTC().Format(time.RFC3339),
		PausedDate:  pi.PausedDate.String(),
		ResumedAt:   resAt,
		ResumedDate: resDate,
	}
}

type TaskDetailDTO struct {
	TaskSummaryDTO
	Goal               string             `json:"goal"`
	AcceptanceCriteria string             `json:"acceptance_criteria"`
	CustomFields       []CustomFieldDTO   `json:"custom_fields"`
	Checklist          []ChecklistItemDTO `json:"checklist"`
	Members            []TaskMemberDTO    `json:"members"`
	PauseIntervals     []PauseIntervalDTO `json:"pause_intervals"`
	AllowedActions     AllowedActionsDTO  `json:"allowed_actions"`
}

func toTaskDetailDTO(d service.TaskDetailView) TaskDetailDTO {
	cf := make([]CustomFieldDTO, 0, len(d.Summary.Bundle.Task.CustomFields))
	for _, f := range d.Summary.Bundle.Task.CustomFields {
		cf = append(cf, CustomFieldDTO{Key: f.Key, Value: f.Value})
	}
	cl := make([]ChecklistItemDTO, 0, len(d.Summary.Bundle.Checklist))
	for _, it := range d.Summary.Bundle.Checklist {
		cl = append(cl, toChecklistItemDTO(it))
	}
	members := make([]TaskMemberDTO, 0, len(d.Summary.Bundle.Members))
	for _, m := range d.Summary.Bundle.Members {
		members = append(members, toTaskMemberDTO(m))
	}
	pauses := make([]PauseIntervalDTO, 0, len(d.Summary.Bundle.PauseIntervals))
	for _, pi := range d.Summary.Bundle.PauseIntervals {
		pauses = append(pauses, toPauseIntervalDTO(pi))
	}
	return TaskDetailDTO{
		TaskSummaryDTO:     toTaskSummaryDTO(d.Summary),
		Goal:               d.Summary.Bundle.Task.Goal,
		AcceptanceCriteria: d.Summary.Bundle.Task.AcceptanceCriteria,
		CustomFields:       cf,
		Checklist:          cl,
		Members:            members,
		PauseIntervals:     pauses,
		AllowedActions:     toAllowedActionsDTO(d.AllowedActions),
	}
}

type KanbanColumnDTO struct {
	Items   []TaskSummaryDTO `json:"items"`
	Total   int              `json:"total"`
	HasMore bool             `json:"has_more"`
}

type KanbanColumnsDTO struct {
	Unstarted     KanbanColumnDTO `json:"unstarted"`
	InProgress    KanbanColumnDTO `json:"in_progress"`
	PendingReview KanbanColumnDTO `json:"pending_review"`
	Paused        KanbanColumnDTO `json:"paused"`
	Completed     KanbanColumnDTO `json:"completed"`
	Cancelled     KanbanColumnDTO `json:"cancelled"`
}

func toKanbanColumnDTO(c service.KanbanColumn) KanbanColumnDTO {
	items := make([]TaskSummaryDTO, 0, len(c.Items))
	for _, it := range c.Items {
		items = append(items, toTaskSummaryDTO(it))
	}
	return KanbanColumnDTO{
		Items:   items,
		Total:   c.Total,
		HasMore: c.HasMore,
	}
}

type TimelineSegmentDTO struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Color string `json:"color"`
}

type TimelineTaskDTO struct {
	Task            TaskSummaryDTO       `json:"task"`
	StartDate       string               `json:"start_date"`
	EndDate         string               `json:"end_date"`
	OriginalDueDate string               `json:"original_due_date"`
	IsOverdue       bool                 `json:"is_overdue"`
	OverdueDays     int                  `json:"overdue_days"`
	Segments        []TimelineSegmentDTO `json:"segments"`
	PauseIntervals  []PauseIntervalDTO   `json:"pause_intervals"`
}

func toTimelineTaskDTO(v service.TimelineTaskView) TimelineTaskDTO {
	segs := make([]TimelineSegmentDTO, 0, len(v.Timeline.Segments))
	for _, s := range v.Timeline.Segments {
		segs = append(segs, TimelineSegmentDTO{
			Start: s.Start.String(),
			End:   s.End.String(),
			Color: string(s.Color),
		})
	}
	pauses := make([]PauseIntervalDTO, 0, len(v.Summary.Bundle.PauseIntervals))
	for _, pi := range v.Summary.Bundle.PauseIntervals {
		pauses = append(pauses, toPauseIntervalDTO(pi))
	}
	return TimelineTaskDTO{
		Task:            toTaskSummaryDTO(v.Summary),
		StartDate:       v.Timeline.StartDate.String(),
		EndDate:         v.Timeline.EndDate.String(),
		OriginalDueDate: v.Timeline.PlannedDueDate.String(),
		IsOverdue:       v.Timeline.IsOverdue,
		OverdueDays:     v.Timeline.OverdueDays,
		Segments:        segs,
		PauseIntervals:  pauses,
	}
}

type MessageMentionDTO struct {
	AccountID    string `json:"account_id"`
	NameSnapshot string `json:"name_snapshot"`
}

type SessionMessageDTO struct {
	ID                 string              `json:"id"`
	TaskID             string              `json:"task_id"`
	Seq                int64               `json:"seq"`
	Kind               string              `json:"kind"`
	ReplyMode          string              `json:"reply_mode"`
	ParentMessageID    *string             `json:"parent_message_id"`
	Content            string              `json:"content"`
	Links              []string            `json:"links"`
	Mentions           []MessageMentionDTO `json:"mentions"`
	EventType          *string             `json:"event_type"`
	EventPayload       map[string]any      `json:"event_payload"`
	SenderID           *string             `json:"sender_id"`
	SenderNameSnapshot string              `json:"sender_name_snapshot"`
	SenderKindSnapshot string              `json:"sender_kind_snapshot"`
	SenderRoleSnapshot string              `json:"sender_role_snapshot"`
	ResolvedByID       *string             `json:"resolved_by_id"`
	ResolvedByName     *string             `json:"resolved_by_name"`
	ResolvedAt         *string             `json:"resolved_at"`
	RecalledAt         *string             `json:"recalled_at"`
	RecallableBySender bool                `json:"recallable_by_sender"`
	CreatedAt          string              `json:"created_at"`
}

func toSessionMessageDTO(m model.SessionMessage, recallable bool) SessionMessageDTO {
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
	mentions := make([]MessageMentionDTO, 0, len(m.Mentions))
	for _, mn := range m.Mentions {
		mentions = append(mentions, MessageMentionDTO{
			AccountID:    mn.AccountID.String(),
			NameSnapshot: mn.NameSnapshot,
		})
	}
	content := m.Content
	if m.RecalledAt != nil {
		// PRD §5.4: DB retains original content & links, API/UI hides both on recalled messages
		content = ""
		links = []string{}
		recallable = false
	}
	return SessionMessageDTO{
		ID:                 m.ID.String(),
		TaskID:             m.TaskID.String(),
		Seq:                m.Seq,
		Kind:               string(m.Kind),
		ReplyMode:          string(m.ReplyMode),
		ParentMessageID:    parentID,
		Content:            content,
		Links:              links,
		Mentions:           mentions,
		EventType:          m.EventType,
		EventPayload:       m.EventPayload,
		SenderID:           senderID,
		SenderNameSnapshot: m.SenderNameSnapshot,
		SenderKindSnapshot: string(m.SenderKindSnapshot),
		SenderRoleSnapshot: string(m.SenderRoleSnapshot),
		ResolvedByID:       resolvedByID,
		ResolvedByName:     m.ResolvedByNameSnapshot,
		ResolvedAt:         resolvedAt,
		RecalledAt:         recalledAt,
		RecallableBySender: recallable,
		CreatedAt:          m.CreatedAt.UTC().Format(time.RFC3339),
	}
}
