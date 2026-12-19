package service

import (
	"context"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/domain/policy"
	"github.com/nosignal0k/flow/internal/domain/schedule"
	"github.com/nosignal0k/flow/internal/domain/statemachine"
	"github.com/nosignal0k/flow/internal/store"
)

type AllowedActions struct {
	EditCore             bool
	EditStartDateAny     bool
	EditStartDateEarlier bool
	ManageChecklist      bool
	EditCustomFields     bool
	ManageMembers        bool
	DirectComplete       bool
	Pause                bool
	Resume               bool
	Cancel               bool
	RequestReview        bool
	Review               bool
	RequestHandover      bool
}

type TaskSummaryView struct {
	Bundle        store.TaskBundle
	TeamToday     model.Date
	DaysRemaining int
	OverdueDays   int
	ViewerRole    string           // "owner" | "creator" | "participant" | "observer" | "admin_readonly"
	ViewerRoles   []model.CardRole // empty for admin_readonly
	CardColor     model.CardColor
	DualBadge     bool
}

type TaskDetailView struct {
	Summary        TaskSummaryView
	AllowedActions AllowedActions
}

type KanbanColumn struct {
	Items   []TaskSummaryView
	Total   int
	HasMore bool
}

type KanbanResult struct {
	Columns map[model.TaskStatus]KanbanColumn
}

type TimelineTaskView struct {
	Summary  TaskSummaryView
	Timeline schedule.TimelineResult
}

type ListTasksInput struct {
	TeamID          *uuid.UUID
	ProjectID       *uuid.UUID
	MyRole          string
	Due             string
	Priority        *model.TaskPriority
	MemberID        *uuid.UUID
	Status          *model.TaskStatus
	CompletedLimit  int
	CompletedOffset int
	CancelledLimit  int
	CancelledOffset int
}

type SearchTasksInput struct {
	Query     string
	TeamID    *uuid.UUID
	ProjectID *uuid.UUID
	Limit     int
}

type SearchTasksResult struct {
	Items []TaskSummaryView
	Total int
}

type ListTimelineInput struct {
	TeamID    *uuid.UUID
	ProjectID *uuid.UUID
	MyRole    string
	Due       string
	Priority  *model.TaskPriority
	MemberID  *uuid.UUID
	From      *model.Date
	To        *model.Date
}

type CreateTaskInput struct {
	ProjectID          uuid.UUID
	Title              string
	Priority           string
	OwnerID            *uuid.UUID
	ParticipantIDs     []uuid.UUID
	ObserverIDs        []uuid.UUID
	PlannedStartDate   *model.Date
	PlannedDueDate     model.Date
	Goal               string
	AcceptanceCriteria string
	Checklist          []string
	CustomFields       []model.CustomField
}

type UpdateTaskInput struct {
	Title              *string
	Priority           *string
	PlannedStartDate   *model.Date
	PlannedDueDate     *model.Date
	Goal               *string
	AcceptanceCriteria *string
	CustomFields       *[]model.CustomField
}

// AutoStartDueTasks transitions any unstarted tasks whose planned_start_date <= teamToday to in_progress.
// Invoked periodically by internal/scheduler and lazily on read endpoints for zero-delay accuracy.
func (s *Service) AutoStartDueTasks(ctx context.Context) (int, error) {
	return s.store.AutoStartDueTasks(ctx, s.now())
}

func viewerCardRoles(members []model.TaskMember, accountID uuid.UUID) policy.CardRoleSet {
	for _, m := range members {
		if m.AccountID == accountID {
			return policy.RolesFromList(m.Roles)
		}
	}
	return policy.CardRoleSet{}
}

func orderedRoleSlice(r policy.CardRoleSet) []model.CardRole {
	out := make([]model.CardRole, 0, 2)
	if r.Creator {
		out = append(out, model.CardRoleCreator)
	}
	if r.Owner {
		out = append(out, model.CardRoleOwner)
	}
	if r.Participant {
		out = append(out, model.CardRoleParticipant)
	}
	if r.Observer {
		out = append(out, model.CardRoleObserver)
	}
	return out
}

func primaryViewerRole(access policy.EffectiveCardAccess) string {
	if access.Level == policy.AccessAdminReadOnly {
		return "admin_readonly"
	}
	switch {
	case access.Roles.Owner:
		return string(model.CardRoleOwner)
	case access.Roles.Creator:
		return string(model.CardRoleCreator)
	case access.Roles.Participant:
		return string(model.CardRoleParticipant)
	case access.Roles.Observer:
		return string(model.CardRoleObserver)
	default:
		return "admin_readonly"
	}
}

func (s *Service) cardContextFor(actor model.Account, b store.TaskBundle, newStart *model.Date) policy.CardContext {
	return policy.CardContext{
		Actor:               actor,
		IsTeamAdmin:         b.Team.AdminAccountID == actor.ID,
		IsProjectAdmin:      b.Project.AdminAccountID == actor.ID,
		Roles:               viewerCardRoles(b.Members, actor.ID),
		TaskStatus:          b.Task.Status,
		StartLocked:         b.Task.StartLocked,
		CurrentPlannedStart: b.Task.PlannedStartDate,
		NewPlannedStart:     newStart,
	}
}

func (s *Service) buildTaskSummary(actor model.Account, b store.TaskBundle, now time.Time) (TaskSummaryView, policy.EffectiveCardAccess, error) {
	ctx := s.cardContextFor(actor, b, nil)
	access := s.policy.EvaluateCardAccess(ctx)
	if access.Level == policy.AccessNone {
		return TaskSummaryView{}, access, newErr(http.StatusNotFound, CodeNotFound, "task not found")
	}
	tz := b.Team.Timezone
	if tz == "" {
		tz = s.cfg.DefaultTimezone
	}
	teamToday, err := schedule.TodayInTimezone(now, tz)
	if err != nil {
		teamToday = model.DateFromTime(now.UTC())
	}
	var daysRem, overdueDays int
	if !b.Task.Status.IsTerminal() {
		daysRem, overdueDays = schedule.DaysRemainingOrOverdue(b.Task.PlannedDueDate, teamToday)
	}
	return TaskSummaryView{
		Bundle:        b,
		TeamToday:     teamToday,
		DaysRemaining: daysRem,
		OverdueDays:   overdueDays,
		ViewerRole:    primaryViewerRole(access),
		ViewerRoles:   orderedRoleSlice(access.Roles),
		CardColor:     access.Color,
		DualBadge:     access.DualBadge,
	}, access, nil
}

func computeAllowedActions(access policy.EffectiveCardAccess, task model.Task) AllowedActions {
	if access.Level != policy.AccessMember {
		return AllowedActions{}
	}
	r := access.Roles
	nonTerm := !task.Status.IsTerminal()
	unstartedUnlocked := task.Status == model.TaskStatusUnstarted && !task.StartLocked
	activeNotPaused := task.Status == model.TaskStatusUnstarted ||
		task.Status == model.TaskStatusInProgress ||
		task.Status == model.TaskStatusPendingReview

	return AllowedActions{
		EditCore:             r.Creator && nonTerm,
		EditStartDateAny:     r.Creator && unstartedUnlocked,
		EditStartDateEarlier: (r.Owner || r.Participant) && !r.Creator && unstartedUnlocked,
		ManageChecklist:      (r.Creator || r.Owner || r.Participant) && nonTerm,
		EditCustomFields:     (r.Creator || r.Owner || r.Participant) && nonTerm,
		ManageMembers:        (r.Creator || r.Owner) && nonTerm,
		DirectComplete:       r.Creator && activeNotPaused,
		Pause:                r.Creator && activeNotPaused,
		Resume:               r.Creator && task.Status == model.TaskStatusPaused,
		Cancel:               r.Creator && nonTerm,
		RequestReview:        (r.Owner || r.Participant) && !r.Creator && task.Status == model.TaskStatusInProgress,
		Review:               r.Creator && task.Status == model.TaskStatusPendingReview,
		RequestHandover:      r.Owner && nonTerm,
	}
}

func (s *Service) buildTaskDetail(actor model.Account, b store.TaskBundle, now time.Time) (TaskDetailView, error) {
	summary, access, err := s.buildTaskSummary(actor, b, now)
	if err != nil {
		return TaskDetailView{}, err
	}
	return TaskDetailView{
		Summary:        summary,
		AllowedActions: computeAllowedActions(access, b.Task),
	}, nil
}

func newSystemEvent(taskID uuid.UUID, actor *model.Account, roles policy.CardRoleSet, eventType string, payload map[string]any, now time.Time) model.SessionMessage {
	ev := eventType
	if payload == nil {
		payload = map[string]any{}
	}
	msg := model.SessionMessage{
		ID:                 model.NewID(),
		TaskID:             taskID,
		Kind:               model.MessageKindSystemEvent,
		ReplyMode:          model.ReplyModeNone,
		EventType:          &ev,
		EventPayload:       payload,
		SenderNameSnapshot: "System",
		SenderKindSnapshot: model.SenderKindSystem,
		SenderRoleSnapshot: model.SenderRoleSystem,
		CreatedAt:          now,
	}
	if actor != nil {
		id := actor.ID
		msg.SenderID = &id
		msg.SenderNameSnapshot = actor.DisplayName
		if actor.Kind == model.AccountKindAgent {
			msg.SenderKindSnapshot = model.SenderKindAgent
		} else {
			msg.SenderKindSnapshot = model.SenderKindHuman
		}
		msg.SenderRoleSnapshot = roles.SenderRoleSnapshot()
	}
	return msg
}

func validateCustomFields(fields []model.CustomField) ([]model.CustomField, error) {
	if len(fields) > 50 {
		return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "at most 50 custom fields allowed per card")
	}
	out := make([]model.CustomField, 0, len(fields))
	for _, f := range fields {
		k := strings.TrimSpace(f.Key)
		v := strings.TrimSpace(f.Value)
		if k == "" || len([]rune(k)) > 64 {
			return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "custom field key must be 1-64 characters")
		}
		if len([]rune(v)) > 500 {
			return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "custom field value must be <= 500 characters")
		}
		out = append(out, model.CustomField{Key: k, Value: v})
	}
	return out, nil
}

// CreateTask creates a new task card (and its 1:1 Session audit history) in a project.
func (s *Service) CreateTask(ctx context.Context, p Principal, in CreateTaskInput, meta RequestMeta) (TaskDetailView, error) {
	proj, err := s.store.GetProject(ctx, in.ProjectID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "project not found", "conflict")
	}
	team, err := s.store.GetTeam(ctx, proj.TeamID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "team not found", "conflict")
	}

	isMember, err := s.store.IsProjectMember(ctx, in.ProjectID, p.Account.ID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "not found", "conflict")
	}
	if err := s.policy.CanCreateTask(p.Account, isMember); err != nil {
		return TaskDetailView{}, mapPolicyErr(err)
	}

	title := strings.TrimSpace(in.Title)
	if title == "" || len([]rune(title)) > 200 {
		return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "title must be 1-200 characters")
	}
	goal := strings.TrimSpace(in.Goal)
	if goal == "" || len([]rune(goal)) > 20000 {
		return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "goal is required and must be <= 20000 characters")
	}
	ac := strings.TrimSpace(in.AcceptanceCriteria)
	if len([]rune(ac)) > 20000 {
		return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "acceptance_criteria must be <= 20000 characters")
	}

	priority := model.TaskPriorityP2
	if strings.TrimSpace(in.Priority) != "" {
		pr := model.TaskPriority(strings.TrimSpace(in.Priority))
		if !pr.Valid() {
			return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "priority must be P0, P1, P2, or P3")
		}
		priority = pr
	}

	customFields, err := validateCustomFields(in.CustomFields)
	if err != nil {
		return TaskDetailView{}, err
	}
	if len(in.Checklist) > 100 {
		return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "at most 100 checklist items allowed")
	}

	// Resolve owner (defaults to Creator); must be active project member
	ownerID := p.Account.ID
	if in.OwnerID != nil {
		ownerID = *in.OwnerID
	}
	ownerAcc, err := s.store.GetAccountByID(ctx, ownerID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "owner account not found", "conflict")
	}
	if !ownerAcc.IsActive() {
		return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "owner account must be active")
	}
	ownerInProj, err := s.store.IsProjectMember(ctx, in.ProjectID, ownerID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "not found", "conflict")
	}
	if !ownerInProj {
		return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeNotProjectMember, "owner must be a member of the project")
	}

	// Validate optional participants and observers (strictly active project members)
	seenOther := map[uuid.UUID]model.CardRole{}
	for _, pid := range in.ParticipantIDs {
		if pid == p.Account.ID || pid == ownerID {
			continue
		}
		if _, exists := seenOther[pid]; exists {
			continue
		}
		if err := s.verifyActiveProjectMember(ctx, in.ProjectID, pid); err != nil {
			return TaskDetailView{}, err
		}
		seenOther[pid] = model.CardRoleParticipant
	}
	for _, oid := range in.ObserverIDs {
		if oid == p.Account.ID || oid == ownerID {
			continue
		}
		if _, exists := seenOther[oid]; exists {
			continue // participant wins if present in both slices
		}
		if err := s.verifyActiveProjectMember(ctx, in.ProjectID, oid); err != nil {
			return TaskDetailView{}, err
		}
		seenOther[oid] = model.CardRoleObserver
	}

	now := s.now()
	teamToday, err := schedule.TodayInTimezone(now, team.Timezone)
	if err != nil {
		return TaskDetailView{}, newErr(http.StatusInternalServerError, CodeInternalError, "invalid team timezone")
	}

	startDate := teamToday
	if in.PlannedStartDate != nil && !in.PlannedStartDate.IsZero() {
		startDate = *in.PlannedStartDate
	}
	if in.PlannedDueDate.IsZero() {
		return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "planned_due_date is required")
	}

	initRes, err := statemachine.InitTask(statemachine.CreateInput{
		PlannedStartDate: startDate,
		PlannedDueDate:   in.PlannedDueDate,
		Today:            teamToday,
		CreatorID:        p.Account.ID,
		OwnerID:          ownerID,
	})
	if err != nil {
		return TaskDetailView{}, mapStateMachineErr(err)
	}

	taskID := model.NewID()
	task := model.Task{
		ID:                 taskID,
		ProjectID:          in.ProjectID,
		Title:              title,
		Priority:           priority,
		Status:             initRes.Status,
		PlannedStartDate:   startDate,
		PlannedDueDate:     in.PlannedDueDate,
		StartLocked:        initRes.StartLocked,
		Goal:               goal,
		AcceptanceCriteria: ac,
		CustomFields:       customFields,
		CreatorID:          p.Account.ID,
		OwnerID:            ownerID,
		LastReviewLinks:    []string{},
		InitialAssignAcked: initRes.InitialAssignAcked,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	memberRows := []store.TaskMemberRow{
		{TaskID: taskID, AccountID: p.Account.ID, Role: model.CardRoleCreator, JoinedAt: now},
		{TaskID: taskID, AccountID: ownerID, Role: model.CardRoleOwner, JoinedAt: now},
	}
	for uid, role := range seenOther {
		memberRows = append(memberRows, store.TaskMemberRow{
			TaskID:    taskID,
			AccountID: uid,
			Role:      role,
			JoinedAt:  now,
		})
	}

	checklist := make([]model.TaskChecklistItem, 0, len(in.Checklist))
	for i, rawTitle := range in.Checklist {
		ct := strings.TrimSpace(rawTitle)
		if ct == "" || len([]rune(ct)) > 200 {
			return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "checklist item title must be 1-200 characters")
		}
		checklist = append(checklist, model.TaskChecklistItem{
			ID:        model.NewID(),
			TaskID:    taskID,
			Title:     ct,
			Checked:   false,
			Position:  i + 1,
			UpdatedBy: p.Account.ID,
			UpdatedAt: now,
		})
	}

	creatorRoles := policy.CardRoleSet{Creator: true, Owner: p.Account.ID == ownerID}
	msgs := []model.SessionMessage{
		newSystemEvent(taskID, &p.Account, creatorRoles, "task.created", map[string]any{}, now),
	}
	var inbox []model.InboxItem
	if initRes.SendAssignmentNotice {
		assignMsgID := model.NewID()
		senderID := p.Account.ID
		senderKind := model.SenderKindHuman
		if p.Account.Kind == model.AccountKindAgent {
			senderKind = model.SenderKindAgent
		}
		msgs = append(msgs, model.SessionMessage{
			ID:        assignMsgID,
			TaskID:    taskID,
			Kind:      model.MessageKindAssignmentNotice,
			ReplyMode: model.ReplyModeNone,
			Content:   "",
			Links:     []string{},
			Mentions: []model.MessageMention{
				{AccountID: ownerAcc.ID, NameSnapshot: ownerAcc.DisplayName},
			},
			SenderID:           &senderID,
			SenderNameSnapshot: p.Account.DisplayName,
			SenderKindSnapshot: senderKind,
			SenderRoleSnapshot: creatorRoles.SenderRoleSnapshot(),
			CreatedAt:          now,
		})
		inbox = append(inbox, model.InboxItem{
			ID:                    model.NewID(),
			TaskID:                taskID,
			MessageID:             assignMsgID,
			RecipientID:           ownerAcc.ID,
			ActionType:            model.InboxActionAcknowledge,
			RequesterID:           &senderID,
			RequesterNameSnapshot: p.Account.DisplayName,
			Status:                model.InboxStatusPending,
			CreatedAt:             now,
		})
	}

	if _, err := s.store.CreateTask(ctx, task, memberRows, checklist, msgs, inbox); err != nil {
		return TaskDetailView{}, mapStoreErr(err, "project not found", "task conflict")
	}

	bundle, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	audience := s.taskAudience(ctx, bundle)
	s.publishEvents(audience, "task.updated", map[string]any{"task_id": taskID.String()})
	s.enqueueWebhookEvent(ctx, audience, "task.created", map[string]any{
		"task_id":    taskID.String(),
		"project_id": bundle.Project.ID.String(),
		"title":      bundle.Task.Title,
		"status":     string(bundle.Task.Status),
		"creator_id": bundle.Task.CreatorID.String(),
		"owner_id":   bundle.Task.OwnerID.String(),
	})
	if initRes.SendAssignmentNotice {
		s.publishEvents([]uuid.UUID{ownerAcc.ID}, "inbox.changed", map[string]any{"task_id": taskID.String()})
		s.enqueueWebhookEvent(ctx, []uuid.UUID{ownerAcc.ID}, "inbox.item_created", map[string]any{
			"task_id":     taskID.String(),
			"action_type": string(model.InboxActionAcknowledge),
			"requester":   p.Account.DisplayName,
		})
	}
	return s.buildTaskDetail(p.Account, bundle, now)
}

func (s *Service) verifyActiveProjectMember(ctx context.Context, projectID, accountID uuid.UUID) error {
	acc, err := s.store.GetAccountByID(ctx, accountID)
	if err != nil {
		return mapStoreErr(err, "member account not found", "conflict")
	}
	if !acc.IsActive() {
		return newErr(http.StatusUnprocessableEntity, CodeValidationError, "member account must be active")
	}
	inProj, err := s.store.IsProjectMember(ctx, projectID, accountID)
	if err != nil {
		return mapStoreErr(err, "not found", "conflict")
	}
	if !inProj {
		return newErr(http.StatusUnprocessableEntity, CodeNotProjectMember, "member must belong to the project")
	}
	return nil
}

// GetTaskDetail returns full card details, members, checklist, pause intervals, and computed allowed_actions.
func (s *Service) GetTaskDetail(ctx context.Context, p Principal, taskID uuid.UUID) (TaskDetailView, error) {
	_, _ = s.AutoStartDueTasks(ctx)
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	return s.buildTaskDetail(p.Account, b, s.now())
}

// UpdateTask updates core fields, planned_start_date, and/or custom_fields with per-field PolicyEngine checks and audit events.
func (s *Service) UpdateTask(ctx context.Context, p Principal, taskID uuid.UUID, in UpdateTaskInput) (TaskDetailView, error) {
	_, _ = s.AutoStartDueTasks(ctx)
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}

	cardCtx := s.cardContextFor(p.Account, b, in.PlannedStartDate)
	access := s.policy.EvaluateCardAccess(cardCtx)
	if access.Level == policy.AccessNone {
		return TaskDetailView{}, newErr(http.StatusNotFound, CodeNotFound, "task not found")
	}
	if access.Level == policy.AccessAdminReadOnly {
		return TaskDetailView{}, newErr(http.StatusForbidden, CodeForbidden, "admin read-only access cannot edit task")
	}
	if !access.Roles.Creator && !access.Roles.Owner && !access.Roles.Participant {
		return TaskDetailView{}, newErr(http.StatusForbidden, CodeForbidden, "observer cannot edit task")
	}
	if b.Task.Status.IsTerminal() {
		return TaskDetailView{}, newErr(http.StatusConflict, CodeTaskTerminal, "cannot modify a completed or cancelled task")
	}

	now := s.now()
	teamToday, err := schedule.TodayInTimezone(now, b.Team.Timezone)
	if err != nil {
		teamToday = model.DateFromTime(now.UTC())
	}

	task := b.Task
	var events []model.SessionMessage

	if in.Title != nil {
		if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionEditTitlePriorityDDL); err != nil {
			return TaskDetailView{}, mapPolicyErr(err)
		}
		v := strings.TrimSpace(*in.Title)
		if v == "" || len([]rune(v)) > 200 {
			return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "title must be 1-200 characters")
		}
		if v != task.Title {
			events = append(events, newSystemEvent(taskID, &p.Account, access.Roles, "task.title_changed", map[string]any{
				"from": task.Title,
				"to":   v,
			}, now))
			task.Title = v
		}
	}

	if in.Priority != nil {
		if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionEditTitlePriorityDDL); err != nil {
			return TaskDetailView{}, mapPolicyErr(err)
		}
		pr := model.TaskPriority(strings.TrimSpace(*in.Priority))
		if !pr.Valid() {
			return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "priority must be P0, P1, P2, or P3")
		}
		if pr != task.Priority {
			events = append(events, newSystemEvent(taskID, &p.Account, access.Roles, "task.priority_changed", map[string]any{
				"from": string(task.Priority),
				"to":   string(pr),
			}, now))
			task.Priority = pr
		}
	}

	if in.Goal != nil {
		if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionEditGoalAndCriteria); err != nil {
			return TaskDetailView{}, mapPolicyErr(err)
		}
		v := strings.TrimSpace(*in.Goal)
		if v == "" || len([]rune(v)) > 20000 {
			return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "goal is required and must be <= 20000 characters")
		}
		if v != task.Goal {
			events = append(events, newSystemEvent(taskID, &p.Account, access.Roles, "task.goal_changed", map[string]any{}, now))
			task.Goal = v
		}
	}

	if in.AcceptanceCriteria != nil {
		if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionEditGoalAndCriteria); err != nil {
			return TaskDetailView{}, mapPolicyErr(err)
		}
		v := strings.TrimSpace(*in.AcceptanceCriteria)
		if len([]rune(v)) > 20000 {
			return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "acceptance_criteria must be <= 20000 characters")
		}
		if v != task.AcceptanceCriteria {
			events = append(events, newSystemEvent(taskID, &p.Account, access.Roles, "task.acceptance_criteria_changed", map[string]any{}, now))
			task.AcceptanceCriteria = v
		}
	}

	// Validate planned_due_date permission first if supplied, and evaluate combined start/due date consistency
	targetDue := task.PlannedDueDate
	dueChanged := false
	if in.PlannedDueDate != nil {
		if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionEditTitlePriorityDDL); err != nil {
			return TaskDetailView{}, mapPolicyErr(err)
		}
		if in.PlannedDueDate.IsZero() {
			return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "invalid planned_due_date")
		}
		targetDue = *in.PlannedDueDate
		dueChanged = !targetDue.Equal(task.PlannedDueDate)
	}

	if in.PlannedStartDate != nil && !in.PlannedStartDate.Equal(task.PlannedStartDate) {
		if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionEditPlannedStartDate); err != nil {
			return TaskDetailView{}, mapPolicyErr(err)
		}
		snap := statemachine.Snapshot{
			Status:           task.Status,
			PlannedStartDate: task.PlannedStartDate,
			PlannedDueDate:   targetDue,
			StartLocked:      task.StartLocked,
		}
		upd, err := statemachine.UpdateStartDate(snap, *in.PlannedStartDate, teamToday)
		if err != nil {
			return TaskDetailView{}, mapStateMachineErr(err)
		}
		events = append(events, newSystemEvent(taskID, &p.Account, access.Roles, "task.start_date_changed", map[string]any{
			"from": task.PlannedStartDate.String(),
			"to":   upd.PlannedStartDate.String(),
		}, now))
		task.PlannedStartDate = upd.PlannedStartDate
		task.Status = upd.Status
		task.StartLocked = upd.StartLocked
		if upd.StartedNow {
			events = append(events, newSystemEvent(taskID, nil, policy.CardRoleSet{}, "task.auto_started", map[string]any{}, now))
		}
	}

	if dueChanged {
		if targetDue.Before(task.PlannedStartDate) {
			return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "planned_due_date must not be earlier than planned_start_date")
		}
		events = append(events, newSystemEvent(taskID, &p.Account, access.Roles, "task.due_date_changed", map[string]any{
			"from": task.PlannedDueDate.String(),
			"to":   targetDue.String(),
		}, now))
		task.PlannedDueDate = targetDue
	}

	if in.CustomFields != nil {
		if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionEditCustomFields); err != nil {
			return TaskDetailView{}, mapPolicyErr(err)
		}
		cf, err := validateCustomFields(*in.CustomFields)
		if err != nil {
			return TaskDetailView{}, err
		}
		if !reflect.DeepEqual(cf, task.CustomFields) {
			events = append(events, newSystemEvent(taskID, &p.Account, access.Roles, "task.custom_fields_updated", map[string]any{}, now))
			task.CustomFields = cf
		}
	}

	if len(events) > 0 {
		task.UpdatedAt = now
		if _, err := s.store.UpdateTaskFields(ctx, task, events); err != nil {
			return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
		}
	}

	updatedBundle, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	if len(events) > 0 {
		audience := s.taskAudience(ctx, updatedBundle)
		s.publishEvents(audience, "task.updated", map[string]any{"task_id": taskID.String()})
		if updatedBundle.Task.Status != b.Task.Status {
			s.enqueueWebhookEvent(ctx, audience, "task.status_changed", map[string]any{
				"task_id":     taskID.String(),
				"from_status": string(b.Task.Status),
				"to_status":   string(updatedBundle.Task.Status),
			})
		}
	}
	return s.buildTaskDetail(p.Account, updatedBundle, now)
}

// --- Checklist CRUD ---

func (s *Service) AddChecklistItem(ctx context.Context, p Principal, taskID uuid.UUID, title string) (model.TaskChecklistItem, error) {
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return model.TaskChecklistItem{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionManageChecklist); err != nil {
		return model.TaskChecklistItem{}, mapPolicyErr(err)
	}
	if b.Task.Status.IsTerminal() {
		return model.TaskChecklistItem{}, newErr(http.StatusConflict, CodeTaskTerminal, "cannot modify checklist on a completed or cancelled task")
	}
	title = strings.TrimSpace(title)
	if title == "" || len([]rune(title)) > 200 {
		return model.TaskChecklistItem{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "checklist item title must be 1-200 characters")
	}
	now := s.now()
	item := model.TaskChecklistItem{
		ID:        model.NewID(),
		TaskID:    taskID,
		Title:     title,
		Checked:   false,
		UpdatedBy: p.Account.ID,
		UpdatedAt: now,
	}
	ev := newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.checklist_added", map[string]any{"title": title}, now)
	created, err := s.store.AddChecklistItem(ctx, item, ev)
	if err != nil {
		return model.TaskChecklistItem{}, mapStoreErr(err, "task not found", "conflict")
	}
	return created, nil
}

func (s *Service) UpdateChecklistItem(ctx context.Context, p Principal, taskID, itemID uuid.UUID, title *string, checked *bool) (model.TaskChecklistItem, error) {
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return model.TaskChecklistItem{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionManageChecklist); err != nil {
		return model.TaskChecklistItem{}, mapPolicyErr(err)
	}
	if b.Task.Status.IsTerminal() {
		return model.TaskChecklistItem{}, newErr(http.StatusConflict, CodeTaskTerminal, "cannot modify checklist on a completed or cancelled task")
	}
	existing, err := s.store.GetChecklistItem(ctx, taskID, itemID)
	if err != nil {
		return model.TaskChecklistItem{}, mapStoreErr(err, "checklist item not found", "conflict")
	}

	now := s.now()
	var events []model.SessionMessage
	var cleanTitle *string
	effectiveTitle := existing.Title
	if title != nil {
		v := strings.TrimSpace(*title)
		if v == "" || len([]rune(v)) > 200 {
			return model.TaskChecklistItem{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "checklist item title must be 1-200 characters")
		}
		cleanTitle = &v
		if v != existing.Title {
			effectiveTitle = v
			events = append(events, newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.checklist_updated", map[string]any{"title": v}, now))
		}
	}
	if checked != nil && *checked != existing.Checked {
		events = append(events, newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.checklist_toggled", map[string]any{
			"title":   effectiveTitle,
			"checked": *checked,
		}, now))
	}

	updated, err := s.store.UpdateChecklistItem(ctx, taskID, itemID, cleanTitle, checked, p.Account.ID, now, events)
	if err != nil {
		return model.TaskChecklistItem{}, mapStoreErr(err, "checklist item not found", "conflict")
	}
	return updated, nil
}

func (s *Service) DeleteChecklistItem(ctx context.Context, p Principal, taskID, itemID uuid.UUID) error {
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionManageChecklist); err != nil {
		return mapPolicyErr(err)
	}
	if b.Task.Status.IsTerminal() {
		return newErr(http.StatusConflict, CodeTaskTerminal, "cannot modify checklist on a completed or cancelled task")
	}
	existing, err := s.store.GetChecklistItem(ctx, taskID, itemID)
	if err != nil {
		return mapStoreErr(err, "checklist item not found", "conflict")
	}
	now := s.now()
	ev := newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.checklist_deleted", map[string]any{"title": existing.Title}, now)
	if err := s.store.DeleteChecklistItem(ctx, taskID, itemID, now, ev); err != nil {
		return mapStoreErr(err, "checklist item not found", "conflict")
	}
	return nil
}

// --- Card Members ---

func (s *Service) AddTaskMember(ctx context.Context, p Principal, taskID, accountID uuid.UUID, role model.CardRole) ([]model.TaskMember, error) {
	if role != model.CardRoleParticipant && role != model.CardRoleObserver {
		return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "role must be participant or observer")
	}
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return nil, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionInviteProjectMemberToCard); err != nil {
		return nil, mapPolicyErr(err)
	}
	if b.Task.Status.IsTerminal() {
		return nil, newErr(http.StatusConflict, CodeTaskTerminal, "cannot modify members on a completed or cancelled task")
	}
	if err := s.verifyActiveProjectMember(ctx, b.Task.ProjectID, accountID); err != nil {
		return nil, err
	}
	targetAcc, err := s.store.GetAccountByID(ctx, accountID)
	if err != nil {
		return nil, mapStoreErr(err, "account not found", "conflict")
	}

	existingRoles := viewerCardRoles(b.Members, accountID)
	if existingRoles.Creator || existingRoles.Owner {
		return nil, newErr(http.StatusConflict, CodeConflict, "account is already creator or owner on this task")
	}
	if role == model.CardRoleParticipant && existingRoles.Participant {
		return nil, newErr(http.StatusConflict, CodeConflict, "account is already a participant on this task")
	}
	if role == model.CardRoleObserver && (existingRoles.Observer || existingRoles.Participant) {
		return nil, newErr(http.StatusConflict, CodeConflict, "account already holds a role on this task")
	}

	now := s.now()
	removeObserver := role == model.CardRoleParticipant && existingRoles.Observer
	var ev model.SessionMessage
	if removeObserver {
		ev = newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.observer_promoted", map[string]any{
			"target": targetAcc.DisplayName,
		}, now)
	} else {
		ev = newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.member_added", map[string]any{
			"target": targetAcc.DisplayName,
			"role":   string(role),
		}, now)
	}

	if err := s.store.UpsertTaskMember(ctx, taskID, accountID, role, removeObserver, now, ev); err != nil {
		return nil, mapStoreErr(err, "task not found", "conflict")
	}
	updated, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return nil, mapStoreErr(err, "task not found", "conflict")
	}
	audience := s.taskAudience(ctx, updated)
	s.publishEvents(audience, "task.updated", map[string]any{"task_id": taskID.String()})
	s.enqueueWebhookEvent(ctx, audience, "task.member_changed", map[string]any{
		"task_id":    taskID.String(),
		"action":     "added",
		"account_id": accountID.String(),
		"role":       string(role),
	})
	return updated.Members, nil
}

func (s *Service) RemoveTaskMember(ctx context.Context, p Principal, taskID, accountID uuid.UUID) error {
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionRemoveParticipantOrObserver); err != nil {
		return mapPolicyErr(err)
	}
	if b.Task.Status.IsTerminal() {
		return newErr(http.StatusConflict, CodeTaskTerminal, "cannot modify members on a completed or cancelled task")
	}
	targetRoles := viewerCardRoles(b.Members, accountID)
	if targetRoles.Creator || targetRoles.Owner {
		return newErr(http.StatusConflict, CodeConflict, "cannot remove creator or owner from task")
	}
	if !targetRoles.Participant && !targetRoles.Observer {
		return newErr(http.StatusNotFound, CodeNotFound, "member not found on task")
	}

	targetName := accountID.String()
	for _, m := range b.Members {
		if m.AccountID == accountID {
			targetName = m.DisplayName
			break
		}
	}
	removedRole := string(model.CardRoleObserver)
	if targetRoles.Participant {
		removedRole = string(model.CardRoleParticipant)
	}

	now := s.now()
	ev := newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.member_removed", map[string]any{
		"target": targetName,
		"role":   removedRole,
	}, now)
	if err := s.store.RemoveTaskMember(ctx, taskID, accountID, now, ev); err != nil {
		return mapStoreErr(err, "member not found on task", "conflict")
	}
	s.publishEvents([]uuid.UUID{accountID}, "task.access_revoked", map[string]any{"task_id": taskID.String()})
	s.publishEvents([]uuid.UUID{accountID}, "inbox.changed", map[string]any{"task_id": taskID.String()})
	if refreshed, err := s.store.GetTaskBundle(ctx, taskID); err == nil {
		audience := s.taskAudience(ctx, refreshed)
		s.publishEvents(audience, "task.updated", map[string]any{"task_id": taskID.String()})
		s.enqueueWebhookEvent(ctx, audience, "task.member_changed", map[string]any{
			"task_id":    taskID.String(),
			"action":     "removed",
			"account_id": accountID.String(),
			"role":       removedRole,
		})
	}
	return nil
}

// --- State Transitions (Pause / Resume / Direct Complete / Cancel) ---

func taskSnapshot(t model.Task) statemachine.Snapshot {
	return statemachine.Snapshot{
		Status:             t.Status,
		PausedFromStatus:   t.PausedFromStatus,
		PlannedStartDate:   t.PlannedStartDate,
		PlannedDueDate:     t.PlannedDueDate,
		StartLocked:        t.StartLocked,
		AcceptanceCriteria: t.AcceptanceCriteria,
		CreatorID:          t.CreatorID,
		OwnerID:            t.OwnerID,
		InitialAssignAcked: t.InitialAssignAcked,
	}
}

func (s *Service) PauseTask(ctx context.Context, p Principal, taskID uuid.UUID) (TaskDetailView, error) {
	_, _ = s.AutoStartDueTasks(ctx)
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionPauseResumeCancel); err != nil {
		return TaskDetailView{}, mapPolicyErr(err)
	}
	res, err := statemachine.Pause(taskSnapshot(b.Task))
	if err != nil {
		return TaskDetailView{}, mapStateMachineErr(err)
	}

	now := s.now()
	teamToday, err := schedule.TodayInTimezone(now, b.Team.Timezone)
	if err != nil {
		teamToday = model.DateFromTime(now.UTC())
	}

	prevStatus := b.Task.Status
	task := b.Task
	task.Status = res.Status
	task.PausedFromStatus = res.PausedFromStatus
	task.UpdatedAt = now

	pi := &model.TaskPauseInterval{
		ID:         model.NewID(),
		TaskID:     taskID,
		PausedAt:   now,
		PausedDate: teamToday,
		PausedBy:   p.Account.ID,
	}
	ev := newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.paused", map[string]any{
		"from_status": string(prevStatus),
	}, now)

	if _, err := s.store.TransitionTaskState(ctx, store.StateTransitionParams{
		Task:                     task,
		OpenPauseInterval:        pi,
		ExpirePendingInboxReason: res.ExpireReason,
		Now:                      now,
		Messages:                 []model.SessionMessage{ev},
	}); err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	updated, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	audience := s.taskAudience(ctx, updated)
	s.publishEvents(audience, "task.updated", map[string]any{"task_id": taskID.String()})
	s.publishEvents(audience, "inbox.changed", map[string]any{"task_id": taskID.String()})
	s.enqueueWebhookEvent(ctx, audience, "task.status_changed", map[string]any{
		"task_id":     taskID.String(),
		"from_status": string(prevStatus),
		"to_status":   string(updated.Task.Status),
	})
	return s.buildTaskDetail(p.Account, updated, now)
}

func (s *Service) ResumeTask(ctx context.Context, p Principal, taskID uuid.UUID) (TaskDetailView, error) {
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionPauseResumeCancel); err != nil {
		return TaskDetailView{}, mapPolicyErr(err)
	}

	now := s.now()
	teamToday, err := schedule.TodayInTimezone(now, b.Team.Timezone)
	if err != nil {
		teamToday = model.DateFromTime(now.UTC())
	}

	res, err := statemachine.Resume(taskSnapshot(b.Task), teamToday)
	if err != nil {
		return TaskDetailView{}, mapStateMachineErr(err)
	}

	task := b.Task
	task.Status = res.Status
	task.PausedFromStatus = nil
	task.StartLocked = res.StartLocked
	task.UpdatedAt = now
	// PRD §4.2 #4: PlannedDueDate (DDL) is NEVER auto-extended on resume.

	msgs := []model.SessionMessage{
		newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.resumed", map[string]any{
			"to_status": string(res.Status),
		}, now),
	}
	if res.AutoStartedOnResume {
		msgs = append(msgs, newSystemEvent(taskID, nil, policy.CardRoleSet{}, "task.auto_started", map[string]any{}, now))
	}

	var inbox []model.InboxItem
	if res.ReissueAssignNotice && task.CreatorID != task.OwnerID {
		assignMsgID := model.NewID()
		creatorID := p.Account.ID
		senderKind := model.SenderKindHuman
		if p.Account.Kind == model.AccountKindAgent {
			senderKind = model.SenderKindAgent
		}
		msgs = append(msgs, model.SessionMessage{
			ID:        assignMsgID,
			TaskID:    taskID,
			Kind:      model.MessageKindAssignmentNotice,
			ReplyMode: model.ReplyModeNone,
			Content:   "",
			Links:     []string{},
			Mentions: []model.MessageMention{
				{AccountID: task.OwnerID, NameSnapshot: b.OwnerName},
			},
			SenderID:           &creatorID,
			SenderNameSnapshot: p.Account.DisplayName,
			SenderKindSnapshot: senderKind,
			SenderRoleSnapshot: cardCtx.Roles.SenderRoleSnapshot(),
			CreatedAt:          now,
		})
		inbox = append(inbox, model.InboxItem{
			ID:                    model.NewID(),
			TaskID:                taskID,
			MessageID:             assignMsgID,
			RecipientID:           task.OwnerID,
			ActionType:            model.InboxActionAcknowledge,
			RequesterID:           &creatorID,
			RequesterNameSnapshot: p.Account.DisplayName,
			Status:                model.InboxStatusPending,
			CreatedAt:             now,
		})
	}

	if res.ReissueReviewRequest && task.LastReviewApplicantID != nil {
		applicantID := *task.LastReviewApplicantID
		applicantAcc, err := s.store.GetAccountByID(ctx, applicantID)
		if err == nil {
			applicantRoles := viewerCardRoles(b.Members, applicantID)
			senderKind := model.SenderKindHuman
			if applicantAcc.Kind == model.AccountKindAgent {
				senderKind = model.SenderKindAgent
			}
			revMsgID := model.NewID()
			msgs = append(msgs, model.SessionMessage{
				ID:        revMsgID,
				TaskID:    taskID,
				Kind:      model.MessageKindReviewRequest,
				ReplyMode: model.ReplyModeNone,
				Content:   task.LastReviewSummary,
				Links:     task.LastReviewLinks,
				Mentions: []model.MessageMention{
					{AccountID: task.CreatorID, NameSnapshot: b.CreatorName},
				},
				SenderID:           &applicantID,
				SenderNameSnapshot: applicantAcc.DisplayName,
				SenderKindSnapshot: senderKind,
				SenderRoleSnapshot: applicantRoles.SenderRoleSnapshot(),
				CreatedAt:          now,
			})
			inbox = append(inbox, model.InboxItem{
				ID:                    model.NewID(),
				TaskID:                taskID,
				MessageID:             revMsgID,
				RecipientID:           task.CreatorID,
				ActionType:            model.InboxActionReview,
				RequesterID:           &applicantID,
				RequesterNameSnapshot: applicantAcc.DisplayName,
				Status:                model.InboxStatusPending,
				CreatedAt:             now,
			})
		}
	}

	resumedBy := p.Account.ID
	if _, err := s.store.TransitionTaskState(ctx, store.StateTransitionParams{
		Task:                  task,
		ClosePauseResumedAt:   &now,
		ClosePauseResumedDate: &teamToday,
		ClosePauseResumedBy:   &resumedBy,
		Now:                   now,
		Messages:              msgs,
		InboxItems:            inbox,
	}); err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	updated, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	audience := s.taskAudience(ctx, updated)
	s.publishEvents(audience, "task.updated", map[string]any{"task_id": taskID.String()})
	s.enqueueWebhookEvent(ctx, audience, "task.status_changed", map[string]any{
		"task_id":     taskID.String(),
		"from_status": string(model.TaskStatusPaused),
		"to_status":   string(updated.Task.Status),
	})
	if len(inbox) > 0 {
		s.publishEvents(audience, "inbox.changed", map[string]any{"task_id": taskID.String()})
		for _, it := range inbox {
			s.enqueueWebhookEvent(ctx, []uuid.UUID{it.RecipientID}, "inbox.item_created", map[string]any{
				"task_id":     taskID.String(),
				"item_id":     it.ID.String(),
				"action_type": string(it.ActionType),
			})
		}
	}
	return s.buildTaskDetail(p.Account, updated, now)
}

func (s *Service) DirectCompleteTask(ctx context.Context, p Principal, taskID uuid.UUID) (TaskDetailView, error) {
	_, _ = s.AutoStartDueTasks(ctx)
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionDirectComplete); err != nil {
		return TaskDetailView{}, mapPolicyErr(err)
	}
	res, err := statemachine.DirectComplete(taskSnapshot(b.Task))
	if err != nil {
		return TaskDetailView{}, mapStateMachineErr(err)
	}

	now := s.now()
	task := b.Task
	task.Status = res.Status
	task.PausedFromStatus = nil
	task.CompletedAt = &now
	task.UpdatedAt = now

	ev := newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.completed_directly", map[string]any{}, now)
	if _, err := s.store.TransitionTaskState(ctx, store.StateTransitionParams{
		Task:                     task,
		ExpirePendingInboxReason: res.ExpireReason,
		Now:                      now,
		Messages:                 []model.SessionMessage{ev},
	}); err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	updated, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	audience := s.taskAudience(ctx, updated)
	s.publishEvents(audience, "task.updated", map[string]any{"task_id": taskID.String()})
	s.publishEvents(audience, "inbox.changed", map[string]any{"task_id": taskID.String()})
	s.enqueueWebhookEvent(ctx, audience, "task.status_changed", map[string]any{
		"task_id":     taskID.String(),
		"from_status": string(b.Task.Status),
		"to_status":   string(model.TaskStatusCompleted),
	})
	return s.buildTaskDetail(p.Account, updated, now)
}

func (s *Service) CancelTask(ctx context.Context, p Principal, taskID uuid.UUID) (TaskDetailView, error) {
	_, _ = s.AutoStartDueTasks(ctx)
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionPauseResumeCancel); err != nil {
		return TaskDetailView{}, mapPolicyErr(err)
	}
	res, err := statemachine.Cancel(taskSnapshot(b.Task))
	if err != nil {
		return TaskDetailView{}, mapStateMachineErr(err)
	}

	now := s.now()
	teamToday, err := schedule.TodayInTimezone(now, b.Team.Timezone)
	if err != nil {
		teamToday = model.DateFromTime(now.UTC())
	}

	prevStatus := b.Task.Status
	task := b.Task
	task.Status = res.Status
	task.PausedFromStatus = nil
	task.CancelledAt = &now
	task.UpdatedAt = now

	params := store.StateTransitionParams{
		Task:                     task,
		ExpirePendingInboxReason: res.ExpireReason,
		Now:                      now,
		Messages: []model.SessionMessage{
			newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.cancelled", map[string]any{
				"from_status": string(prevStatus),
			}, now),
		},
	}
	if res.ClosePauseInterval {
		by := p.Account.ID
		params.ClosePauseResumedAt = &now
		params.ClosePauseResumedDate = &teamToday
		params.ClosePauseResumedBy = &by
	}

	if _, err := s.store.TransitionTaskState(ctx, params); err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	updated, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	audience := s.taskAudience(ctx, updated)
	s.publishEvents(audience, "task.updated", map[string]any{"task_id": taskID.String()})
	s.publishEvents(audience, "inbox.changed", map[string]any{"task_id": taskID.String()})
	s.enqueueWebhookEvent(ctx, audience, "task.status_changed", map[string]any{
		"task_id":     taskID.String(),
		"from_status": string(prevStatus),
		"to_status":   string(model.TaskStatusCancelled),
	})
	return s.buildTaskDetail(p.Account, updated, now)
}

// --- Multi-View Queries (Kanban / Fuzzy Search / Calendar & Gantt Timeline / Audit Messages) ---

func matchesMyRole(summary TaskSummaryView, myRole string) bool {
	if myRole == "" {
		return true
	}
	if myRole == "admin_readonly" {
		return summary.ViewerRole == "admin_readonly"
	}
	for _, r := range summary.ViewerRoles {
		if string(r) == myRole {
			return true
		}
	}
	return false
}

func matchesDueFilter(summary TaskSummaryView, due string) bool {
	if due == "" {
		return true
	}
	if summary.Bundle.Task.Status.IsTerminal() {
		return false
	}
	ddl := summary.Bundle.Task.PlannedDueDate
	today := summary.TeamToday
	switch due {
	case "overdue":
		return today.After(ddl)
	case "today":
		return ddl.Equal(today)
	case "this_week":
		return !ddl.Before(today) && !ddl.After(today.AddDays(6))
	case "future":
		return ddl.After(today)
	default:
		return true
	}
}

func priorityRank(p model.TaskPriority) int {
	switch p {
	case model.TaskPriorityP0:
		return 0
	case model.TaskPriorityP1:
		return 1
	case model.TaskPriorityP2:
		return 2
	case model.TaskPriorityP3:
		return 3
	default:
		return 4
	}
}

func validateRoleAndDueFilters(myRole, due string) error {
	if myRole != "" {
		switch myRole {
		case "owner", "creator", "participant", "observer", "admin_readonly":
		default:
			return newErr(http.StatusUnprocessableEntity, CodeValidationError, "my_role must be owner, creator, participant, observer, or admin_readonly")
		}
	}
	if due != "" {
		switch due {
		case "overdue", "today", "this_week", "future":
		default:
			return newErr(http.StatusUnprocessableEntity, CodeValidationError, "due must be overdue, today, this_week, or future")
		}
	}
	return nil
}

// ListTasksKanban returns all 6 Kanban columns with filters and completed/cancelled history pagination.
func (s *Service) ListTasksKanban(ctx context.Context, p Principal, in ListTasksInput) (KanbanResult, error) {
	if err := validateRoleAndDueFilters(in.MyRole, in.Due); err != nil {
		return KanbanResult{}, err
	}
	_, _ = s.AutoStartDueTasks(ctx)

	bundles, err := s.store.ListAccessibleTasks(ctx, p.Account.ID, p.Account.IsGlobalAdmin, store.TaskQueryFilter{
		TeamID:    in.TeamID,
		ProjectID: in.ProjectID,
		Priority:  in.Priority,
		Status:    in.Status,
		MemberID:  in.MemberID,
	})
	if err != nil {
		return KanbanResult{}, mapStoreErr(err, "not found", "conflict")
	}

	now := s.now()
	grouped := map[model.TaskStatus][]TaskSummaryView{
		model.TaskStatusUnstarted:     {},
		model.TaskStatusInProgress:    {},
		model.TaskStatusPendingReview: {},
		model.TaskStatusPaused:        {},
		model.TaskStatusCompleted:     {},
		model.TaskStatusCancelled:     {},
	}

	for _, b := range bundles {
		summary, _, err := s.buildTaskSummary(p.Account, b, now)
		if err != nil {
			continue
		}
		if !matchesMyRole(summary, in.MyRole) || !matchesDueFilter(summary, in.Due) {
			continue
		}
		grouped[b.Task.Status] = append(grouped[b.Task.Status], summary)
	}

	// Sort active columns: planned_due_date ASC -> priority ASC (P0 first) -> created_at DESC
	for _, st := range []model.TaskStatus{
		model.TaskStatusUnstarted,
		model.TaskStatusInProgress,
		model.TaskStatusPendingReview,
		model.TaskStatusPaused,
	} {
		items := grouped[st]
		sort.Slice(items, func(i, j int) bool {
			di, dj := items[i].Bundle.Task.PlannedDueDate, items[j].Bundle.Task.PlannedDueDate
			if !di.Equal(dj) {
				return di.Before(dj)
			}
			pi, pj := priorityRank(items[i].Bundle.Task.Priority), priorityRank(items[j].Bundle.Task.Priority)
			if pi != pj {
				return pi < pj
			}
			return items[i].Bundle.Task.CreatedAt.After(items[j].Bundle.Task.CreatedAt)
		})
		grouped[st] = items
	}

	// Sort completed DESC by completed_at (fallback updated_at)
	sort.Slice(grouped[model.TaskStatusCompleted], func(i, j int) bool {
		ti := grouped[model.TaskStatusCompleted][i].Bundle.Task.UpdatedAt
		if grouped[model.TaskStatusCompleted][i].Bundle.Task.CompletedAt != nil {
			ti = *grouped[model.TaskStatusCompleted][i].Bundle.Task.CompletedAt
		}
		tj := grouped[model.TaskStatusCompleted][j].Bundle.Task.UpdatedAt
		if grouped[model.TaskStatusCompleted][j].Bundle.Task.CompletedAt != nil {
			tj = *grouped[model.TaskStatusCompleted][j].Bundle.Task.CompletedAt
		}
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return grouped[model.TaskStatusCompleted][i].Bundle.Task.ID.String() > grouped[model.TaskStatusCompleted][j].Bundle.Task.ID.String()
	})

	// Sort cancelled DESC by cancelled_at (fallback updated_at)
	sort.Slice(grouped[model.TaskStatusCancelled], func(i, j int) bool {
		ti := grouped[model.TaskStatusCancelled][i].Bundle.Task.UpdatedAt
		if grouped[model.TaskStatusCancelled][i].Bundle.Task.CancelledAt != nil {
			ti = *grouped[model.TaskStatusCancelled][i].Bundle.Task.CancelledAt
		}
		tj := grouped[model.TaskStatusCancelled][j].Bundle.Task.UpdatedAt
		if grouped[model.TaskStatusCancelled][j].Bundle.Task.CancelledAt != nil {
			tj = *grouped[model.TaskStatusCancelled][j].Bundle.Task.CancelledAt
		}
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return grouped[model.TaskStatusCancelled][i].Bundle.Task.ID.String() > grouped[model.TaskStatusCancelled][j].Bundle.Task.ID.String()
	})

	paginate := func(items []TaskSummaryView, offset, limit int) KanbanColumn {
		total := len(items)
		if limit <= 0 {
			limit = 5
		}
		if limit > 200 {
			limit = 200
		}
		if offset < 0 {
			offset = 0
		}
		if offset >= total {
			return KanbanColumn{Items: []TaskSummaryView{}, Total: total, HasMore: false}
		}
		end := offset + limit
		if end > total {
			end = total
		}
		return KanbanColumn{
			Items:   items[offset:end],
			Total:   total,
			HasMore: end < total,
		}
	}

	res := KanbanResult{Columns: make(map[model.TaskStatus]KanbanColumn, 6)}
	for _, st := range []model.TaskStatus{
		model.TaskStatusUnstarted,
		model.TaskStatusInProgress,
		model.TaskStatusPendingReview,
		model.TaskStatusPaused,
	} {
		items := grouped[st]
		res.Columns[st] = KanbanColumn{Items: items, Total: len(items), HasMore: false}
	}
	res.Columns[model.TaskStatusCompleted] = paginate(grouped[model.TaskStatusCompleted], in.CompletedOffset, in.CompletedLimit)
	res.Columns[model.TaskStatusCancelled] = paginate(grouped[model.TaskStatusCancelled], in.CancelledOffset, in.CancelledLimit)
	return res, nil
}

// SearchTasks performs independent fuzzy title search across ALL statuses (including collapsed completed/cancelled cards).
func (s *Service) SearchTasks(ctx context.Context, p Principal, in SearchTasksInput) (SearchTasksResult, error) {
	q := strings.TrimSpace(in.Query)
	if q == "" {
		return SearchTasksResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "query parameter q is required")
	}
	_, _ = s.AutoStartDueTasks(ctx)

	bundles, err := s.store.ListAccessibleTasks(ctx, p.Account.ID, p.Account.IsGlobalAdmin, store.TaskQueryFilter{
		TeamID:    in.TeamID,
		ProjectID: in.ProjectID,
		SearchQ:   q,
	})
	if err != nil {
		return SearchTasksResult{}, mapStoreErr(err, "not found", "conflict")
	}

	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	now := s.now()
	all := make([]TaskSummaryView, 0, len(bundles))
	for _, b := range bundles {
		summary, _, err := s.buildTaskSummary(p.Account, b, now)
		if err != nil {
			continue
		}
		all = append(all, summary)
	}
	total := len(all)
	if len(all) > limit {
		all = all[:limit]
	}
	return SearchTasksResult{Items: all, Total: total}, nil
}

// ListTasksTimeline computes Calendar/Gantt segments strictly for unstarted, in_progress, and pending_review tasks.
func (s *Service) ListTasksTimeline(ctx context.Context, p Principal, in ListTimelineInput) ([]TimelineTaskView, error) {
	if err := validateRoleAndDueFilters(in.MyRole, in.Due); err != nil {
		return nil, err
	}
	_, _ = s.AutoStartDueTasks(ctx)

	bundles, err := s.store.ListAccessibleTasks(ctx, p.Account.ID, p.Account.IsGlobalAdmin, store.TaskQueryFilter{
		TeamID:    in.TeamID,
		ProjectID: in.ProjectID,
		Priority:  in.Priority,
		MemberID:  in.MemberID,
	})
	if err != nil {
		return nil, mapStoreErr(err, "not found", "conflict")
	}

	now := s.now()
	out := make([]TimelineTaskView, 0)
	for _, b := range bundles {
		if !schedule.VisibleOnTimeline(b.Task.Status) {
			continue
		}
		summary, _, err := s.buildTaskSummary(p.Account, b, now)
		if err != nil {
			continue
		}
		if !matchesMyRole(summary, in.MyRole) || !matchesDueFilter(summary, in.Due) {
			continue
		}

		// Convert completed (resumed) historical pause intervals to PauseRange slice
		pauseRanges := make([]schedule.PauseRange, 0, len(b.PauseIntervals))
		for _, pi := range b.PauseIntervals {
			if pi.ResumedDate != nil {
				pauseRanges = append(pauseRanges, schedule.PauseRange{
					Start: pi.PausedDate,
					End:   *pi.ResumedDate,
				})
			}
		}

		tl := schedule.ComputeTimelineSegments(
			b.Task.PlannedStartDate,
			b.Task.PlannedDueDate,
			summary.TeamToday,
			pauseRanges,
		)

		// Optional date window overlap filter [from, to]
		if in.From != nil && !in.From.IsZero() && tl.EndDate.Before(*in.From) {
			continue
		}
		if in.To != nil && !in.To.IsZero() && tl.StartDate.After(*in.To) {
			continue
		}

		out = append(out, TimelineTaskView{
			Summary:  summary,
			Timeline: tl,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		si, sj := out[i].Timeline.StartDate, out[j].Timeline.StartDate
		if !si.Equal(sj) {
			return si.Before(sj)
		}
		di, dj := out[i].Timeline.PlannedDueDate, out[j].Timeline.PlannedDueDate
		if !di.Equal(dj) {
			return di.Before(dj)
		}
		return priorityRank(out[i].Summary.Bundle.Task.Priority) < priorityRank(out[j].Summary.Bundle.Task.Priority)
	})
	return out, nil
}

// ListTaskMessages returns the card's session audit timeline (readable by card members and admin_readonly grey-card viewers).
func (s *Service) ListTaskMessages(ctx context.Context, p Principal, taskID uuid.UUID, afterSeq int64, limit int) ([]model.SessionMessage, error) {
	_, _ = s.AutoStartDueTasks(ctx)
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return nil, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionViewCard); err != nil {
		return nil, mapPolicyErr(err)
	}
	msgs, err := s.store.ListTaskMessages(ctx, taskID, afterSeq, limit)
	if err != nil {
		return nil, mapStoreErr(err, "task not found", "conflict")
	}
	return msgs, nil
}

// ListTaskInboxItems exposes task inbox items for service-level verification and M3 Inbox integration.
func (s *Service) ListTaskInboxItems(ctx context.Context, taskID uuid.UUID) ([]model.InboxItem, error) {
	return s.store.ListTaskInboxItems(ctx, taskID)
}
