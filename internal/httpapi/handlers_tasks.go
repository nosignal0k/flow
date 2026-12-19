package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/service"
)

type ListTasksRequest struct {
	TeamID          string `query:"team_id"`
	ProjectID       string `query:"project_id"`
	MyRole          string `query:"my_role"`
	Due             string `query:"due"`
	Priority        string `query:"priority"`
	MemberID        string `query:"member_id"`
	Status          string `query:"status"`
	CompletedLimit  int    `query:"completed_limit" default:"5"`
	CompletedOffset int    `query:"completed_offset" default:"0"`
	CancelledLimit  int    `query:"cancelled_limit" default:"5"`
	CancelledOffset int    `query:"cancelled_offset" default:"0"`
}

type ListTasksResponse struct {
	Body struct {
		Columns KanbanColumnsDTO `json:"columns"`
	}
}

type SearchTasksRequest struct {
	Q         string `query:"q"`
	TeamID    string `query:"team_id"`
	ProjectID string `query:"project_id"`
	Limit     int    `query:"limit" default:"50"`
}

type SearchTasksResponse struct {
	Body struct {
		Items []TaskSummaryDTO `json:"items"`
		Total int              `json:"total"`
	}
}

type ListTimelineRequest struct {
	TeamID    string `query:"team_id"`
	ProjectID string `query:"project_id"`
	MyRole    string `query:"my_role"`
	Due       string `query:"due"`
	Priority  string `query:"priority"`
	MemberID  string `query:"member_id"`
	From      string `query:"from"`
	To        string `query:"to"`
}

type ListTimelineResponse struct {
	Body struct {
		Items []TimelineTaskDTO `json:"items"`
	}
}

type CreateTaskRequest struct {
	Body struct {
		ProjectID          string           `json:"project_id"`
		Title              string           `json:"title" minLength:"1" maxLength:"200"`
		Priority           string           `json:"priority,omitempty"`
		OwnerID            *string          `json:"owner_id,omitempty"`
		ParticipantIDs     []string         `json:"participant_ids,omitempty"`
		ObserverIDs        []string         `json:"observer_ids,omitempty"`
		PlannedStartDate   *string          `json:"planned_start_date,omitempty"`
		PlannedDueDate     string           `json:"planned_due_date"`
		Goal               string           `json:"goal" minLength:"1"`
		AcceptanceCriteria string           `json:"acceptance_criteria,omitempty"`
		Checklist          []string         `json:"checklist,omitempty"`
		CustomFields       []CustomFieldDTO `json:"custom_fields,omitempty"`
	}
}

type TaskIDRequest struct {
	ID string `path:"id"`
}

type TaskDetailResponse struct {
	Body struct {
		Task TaskDetailDTO `json:"task"`
	}
}

type UpdateTaskRequest struct {
	ID   string `path:"id"`
	Body struct {
		Title              *string           `json:"title,omitempty"`
		Priority           *string           `json:"priority,omitempty"`
		PlannedStartDate   *string           `json:"planned_start_date,omitempty"`
		PlannedDueDate     *string           `json:"planned_due_date,omitempty"`
		Goal               *string           `json:"goal,omitempty"`
		AcceptanceCriteria *string           `json:"acceptance_criteria,omitempty"`
		CustomFields       *[]CustomFieldDTO `json:"custom_fields,omitempty"`
	}
}

type AddChecklistItemRequest struct {
	ID   string `path:"id"`
	Body struct {
		Title string `json:"title" minLength:"1" maxLength:"200"`
	}
}

type UpdateChecklistItemRequest struct {
	ID     string `path:"id"`
	ItemID string `path:"item_id"`
	Body   struct {
		Title   *string `json:"title,omitempty"`
		Checked *bool   `json:"checked,omitempty"`
	}
}

type DeleteChecklistItemRequest struct {
	ID     string `path:"id"`
	ItemID string `path:"item_id"`
}

type ChecklistItemResponse struct {
	Body struct {
		Item ChecklistItemDTO `json:"item"`
	}
}

type AddTaskMemberRequest struct {
	ID   string `path:"id"`
	Body struct {
		AccountID string `json:"account_id"`
		Role      string `json:"role" enum:"participant,observer"`
	}
}

type TaskMembersResponse struct {
	Body struct {
		Members []TaskMemberDTO `json:"members"`
	}
}

type RemoveTaskMemberRequest struct {
	ID        string `path:"id"`
	AccountID string `path:"account_id"`
}

type ListTaskMessagesRequest struct {
	ID       string `path:"id"`
	AfterSeq int64  `query:"after_seq" default:"0"`
	Limit    int    `query:"limit" default:"100"`
}

type ListTaskMessagesResponse struct {
	Body struct {
		Messages       []SessionMessageDTO `json:"messages"`
		MyPendingItems []InboxItemDTO      `json:"my_pending_items"`
	}
}

func parseOptionalUUID(raw, field string) (*uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id, err := parseUUIDParam(raw, field)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

func parseDateParam(raw, field string) (model.Date, error) {
	d, err := model.ParseDate(strings.TrimSpace(raw))
	if err != nil {
		return model.Date{}, &APIError{
			Title:  http.StatusText(http.StatusUnprocessableEntity),
			Status: http.StatusUnprocessableEntity,
			Detail: "invalid YYYY-MM-DD date for " + field,
			Code:   service.CodeValidationError,
		}
	}
	return d, nil
}

func parseOptionalDate(raw *string, field string) (*model.Date, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	d, err := parseDateParam(*raw, field)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func parseOptionalPriority(raw string) (*model.TaskPriority, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	pr := model.TaskPriority(raw)
	if !pr.Valid() {
		return nil, &APIError{
			Title:  http.StatusText(http.StatusUnprocessableEntity),
			Status: http.StatusUnprocessableEntity,
			Detail: "priority must be P0, P1, P2, or P3",
			Code:   service.CodeValidationError,
		}
	}
	return &pr, nil
}

func parseOptionalStatus(raw string) (*model.TaskStatus, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	st := model.TaskStatus(raw)
	if !st.Valid() {
		return nil, &APIError{
			Title:  http.StatusText(http.StatusUnprocessableEntity),
			Status: http.StatusUnprocessableEntity,
			Detail: "invalid task status",
			Code:   service.CodeValidationError,
		}
	}
	return &st, nil
}

func (s *Server) registerTaskRoutes() {
	// 1. Kanban / filtered list
	huma.Register(s.api, huma.Operation{
		OperationID: "list-tasks",
		Method:      http.MethodGet,
		Path:        "/api/v1/tasks",
		Summary:     "List accessible tasks grouped into 6 Kanban columns with filters and history pagination",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *ListTasksRequest) (*ListTasksResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		teamID, err := parseOptionalUUID(in.TeamID, "team_id")
		if err != nil {
			return nil, err
		}
		projID, err := parseOptionalUUID(in.ProjectID, "project_id")
		if err != nil {
			return nil, err
		}
		memberID, err := parseOptionalUUID(in.MemberID, "member_id")
		if err != nil {
			return nil, err
		}
		priority, err := parseOptionalPriority(in.Priority)
		if err != nil {
			return nil, err
		}
		status, err := parseOptionalStatus(in.Status)
		if err != nil {
			return nil, err
		}

		res, err := s.svc.ListTasksKanban(ctx, p, service.ListTasksInput{
			TeamID:          teamID,
			ProjectID:       projID,
			MyRole:          strings.TrimSpace(in.MyRole),
			Due:             strings.TrimSpace(in.Due),
			Priority:        priority,
			MemberID:        memberID,
			Status:          status,
			CompletedLimit:  in.CompletedLimit,
			CompletedOffset: in.CompletedOffset,
			CancelledLimit:  in.CancelledLimit,
			CancelledOffset: in.CancelledOffset,
		})
		if err != nil {
			return nil, mapServiceErr(err)
		}

		resp := &ListTasksResponse{}
		resp.Body.Columns = KanbanColumnsDTO{
			Unstarted:     toKanbanColumnDTO(res.Columns[model.TaskStatusUnstarted]),
			InProgress:    toKanbanColumnDTO(res.Columns[model.TaskStatusInProgress]),
			PendingReview: toKanbanColumnDTO(res.Columns[model.TaskStatusPendingReview]),
			Paused:        toKanbanColumnDTO(res.Columns[model.TaskStatusPaused]),
			Completed:     toKanbanColumnDTO(res.Columns[model.TaskStatusCompleted]),
			Cancelled:     toKanbanColumnDTO(res.Columns[model.TaskStatusCancelled]),
		}
		return resp, nil
	})

	// 2. Independent fuzzy title search across ALL statuses (including collapsed completed/cancelled history)
	huma.Register(s.api, huma.Operation{
		OperationID: "search-tasks",
		Method:      http.MethodGet,
		Path:        "/api/v1/tasks/search",
		Summary:     "Fuzzy search accessible tasks by title across all statuses including completed and cancelled history",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *SearchTasksRequest) (*SearchTasksResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		teamID, err := parseOptionalUUID(in.TeamID, "team_id")
		if err != nil {
			return nil, err
		}
		projID, err := parseOptionalUUID(in.ProjectID, "project_id")
		if err != nil {
			return nil, err
		}

		res, err := s.svc.SearchTasks(ctx, p, service.SearchTasksInput{
			Query:     in.Q,
			TeamID:    teamID,
			ProjectID: projID,
			Limit:     in.Limit,
		})
		if err != nil {
			return nil, mapServiceErr(err)
		}

		resp := &SearchTasksResponse{}
		resp.Body.Items = make([]TaskSummaryDTO, 0, len(res.Items))
		for _, it := range res.Items {
			resp.Body.Items = append(resp.Body.Items, toTaskSummaryDTO(it))
		}
		resp.Body.Total = res.Total
		return resp, nil
	})

	// 3. Calendar / Gantt timeline view (strictly unstarted / in_progress / pending_review)
	huma.Register(s.api, huma.Operation{
		OperationID: "list-tasks-timeline",
		Method:      http.MethodGet,
		Path:        "/api/v1/tasks/timeline",
		Summary:     "List active tasks (unstarted/in_progress/pending_review) with blue/gray/red Calendar and Gantt segments",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *ListTimelineRequest) (*ListTimelineResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		teamID, err := parseOptionalUUID(in.TeamID, "team_id")
		if err != nil {
			return nil, err
		}
		projID, err := parseOptionalUUID(in.ProjectID, "project_id")
		if err != nil {
			return nil, err
		}
		memberID, err := parseOptionalUUID(in.MemberID, "member_id")
		if err != nil {
			return nil, err
		}
		priority, err := parseOptionalPriority(in.Priority)
		if err != nil {
			return nil, err
		}
		var fromDate, toDate *model.Date
		if strings.TrimSpace(in.From) != "" {
			d, err := parseDateParam(in.From, "from")
			if err != nil {
				return nil, err
			}
			fromDate = &d
		}
		if strings.TrimSpace(in.To) != "" {
			d, err := parseDateParam(in.To, "to")
			if err != nil {
				return nil, err
			}
			toDate = &d
		}

		items, err := s.svc.ListTasksTimeline(ctx, p, service.ListTimelineInput{
			TeamID:    teamID,
			ProjectID: projID,
			MyRole:    strings.TrimSpace(in.MyRole),
			Due:       strings.TrimSpace(in.Due),
			Priority:  priority,
			MemberID:  memberID,
			From:      fromDate,
			To:        toDate,
		})
		if err != nil {
			return nil, mapServiceErr(err)
		}

		resp := &ListTimelineResponse{}
		resp.Body.Items = make([]TimelineTaskDTO, 0, len(items))
		for _, it := range items {
			resp.Body.Items = append(resp.Body.Items, toTimelineTaskDTO(it))
		}
		return resp, nil
	})

	// 4. Create task
	huma.Register(s.api, huma.Operation{
		OperationID:   "create-task",
		Method:        http.MethodPost,
		Path:          "/api/v1/tasks",
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a task card in a project (caller must be an active project member)",
		Tags:          []string{"Tasks"},
	}, func(ctx context.Context, in *CreateTaskRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		projectID, err := parseUUIDParam(in.Body.ProjectID, "project_id")
		if err != nil {
			return nil, err
		}
		var ownerID *uuid.UUID
		if in.Body.OwnerID != nil && strings.TrimSpace(*in.Body.OwnerID) != "" {
			id, err := parseUUIDParam(*in.Body.OwnerID, "owner_id")
			if err != nil {
				return nil, err
			}
			ownerID = &id
		}
		partIDs := make([]uuid.UUID, 0, len(in.Body.ParticipantIDs))
		for _, raw := range in.Body.ParticipantIDs {
			id, err := parseUUIDParam(raw, "participant_ids")
			if err != nil {
				return nil, err
			}
			partIDs = append(partIDs, id)
		}
		obsIDs := make([]uuid.UUID, 0, len(in.Body.ObserverIDs))
		for _, raw := range in.Body.ObserverIDs {
			id, err := parseUUIDParam(raw, "observer_ids")
			if err != nil {
				return nil, err
			}
			obsIDs = append(obsIDs, id)
		}
		startDate, err := parseOptionalDate(in.Body.PlannedStartDate, "planned_start_date")
		if err != nil {
			return nil, err
		}
		dueDate, err := parseDateParam(in.Body.PlannedDueDate, "planned_due_date")
		if err != nil {
			return nil, err
		}
		cf := make([]model.CustomField, 0, len(in.Body.CustomFields))
		for _, f := range in.Body.CustomFields {
			cf = append(cf, model.CustomField{Key: f.Key, Value: f.Value})
		}

		detail, err := s.svc.CreateTask(ctx, p, service.CreateTaskInput{
			ProjectID:          projectID,
			Title:              in.Body.Title,
			Priority:           in.Body.Priority,
			OwnerID:            ownerID,
			ParticipantIDs:     partIDs,
			ObserverIDs:        obsIDs,
			PlannedStartDate:   startDate,
			PlannedDueDate:     dueDate,
			Goal:               in.Body.Goal,
			AcceptanceCriteria: in.Body.AcceptanceCriteria,
			Checklist:          in.Body.Checklist,
			CustomFields:       cf,
		}, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	// 5. Get task detail
	huma.Register(s.api, huma.Operation{
		OperationID: "get-task",
		Method:      http.MethodGet,
		Path:        "/api/v1/tasks/{id}",
		Summary:     "Get task card details, members, checklist, pause intervals, and viewer allowed actions",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *TaskIDRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.GetTaskDetail(ctx, p, id)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	// 6. Update task fields
	huma.Register(s.api, huma.Operation{
		OperationID: "update-task",
		Method:      http.MethodPatch,
		Path:        "/api/v1/tasks/{id}",
		Summary:     "Update task fields with strict per-field PolicyEngine enforcement and audit timeline events",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *UpdateTaskRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		startDate, err := parseOptionalDate(in.Body.PlannedStartDate, "planned_start_date")
		if err != nil {
			return nil, err
		}
		dueDate, err := parseOptionalDate(in.Body.PlannedDueDate, "planned_due_date")
		if err != nil {
			return nil, err
		}
		var cfPtr *[]model.CustomField
		if in.Body.CustomFields != nil {
			cf := make([]model.CustomField, 0, len(*in.Body.CustomFields))
			for _, f := range *in.Body.CustomFields {
				cf = append(cf, model.CustomField{Key: f.Key, Value: f.Value})
			}
			cfPtr = &cf
		}

		detail, err := s.svc.UpdateTask(ctx, p, id, service.UpdateTaskInput{
			Title:              in.Body.Title,
			Priority:           in.Body.Priority,
			PlannedStartDate:   startDate,
			PlannedDueDate:     dueDate,
			Goal:               in.Body.Goal,
			AcceptanceCriteria: in.Body.AcceptanceCriteria,
			CustomFields:       cfPtr,
		})
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	// 7. Checklist CRUD
	huma.Register(s.api, huma.Operation{
		OperationID:   "add-task-checklist-item",
		Method:        http.MethodPost,
		Path:          "/api/v1/tasks/{id}/checklist",
		DefaultStatus: http.StatusCreated,
		Summary:       "Add a checklist item to a task (Creator, Owner, or Participant)",
		Tags:          []string{"Tasks"},
	}, func(ctx context.Context, in *AddChecklistItemRequest) (*ChecklistItemResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		taskID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		item, err := s.svc.AddChecklistItem(ctx, p, taskID, in.Body.Title)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ChecklistItemResponse{}
		resp.Body.Item = toChecklistItemDTO(item)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "update-task-checklist-item",
		Method:      http.MethodPatch,
		Path:        "/api/v1/tasks/{id}/checklist/{item_id}",
		Summary:     "Rename or toggle a checklist item (Creator, Owner, or Participant)",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *UpdateChecklistItemRequest) (*ChecklistItemResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		taskID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		itemID, err := parseUUIDParam(in.ItemID, "item_id")
		if err != nil {
			return nil, err
		}
		item, err := s.svc.UpdateChecklistItem(ctx, p, taskID, itemID, in.Body.Title, in.Body.Checked)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ChecklistItemResponse{}
		resp.Body.Item = toChecklistItemDTO(item)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "delete-task-checklist-item",
		Method:        http.MethodDelete,
		Path:          "/api/v1/tasks/{id}/checklist/{item_id}",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Delete a checklist item (Creator, Owner, or Participant)",
		Tags:          []string{"Tasks"},
	}, func(ctx context.Context, in *DeleteChecklistItemRequest) (*struct{}, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		taskID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		itemID, err := parseUUIDParam(in.ItemID, "item_id")
		if err != nil {
			return nil, err
		}
		if err := s.svc.DeleteChecklistItem(ctx, p, taskID, itemID); err != nil {
			return nil, mapServiceErr(err)
		}
		return nil, nil
	})

	// 8. Card members
	huma.Register(s.api, huma.Operation{
		OperationID:   "add-task-member",
		Method:        http.MethodPost,
		Path:          "/api/v1/tasks/{id}/members",
		DefaultStatus: http.StatusCreated,
		Summary:       "Add an active project member as Participant or Observer (Creator or Owner)",
		Tags:          []string{"Tasks"},
	}, func(ctx context.Context, in *AddTaskMemberRequest) (*TaskMembersResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		taskID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		accID, err := parseUUIDParam(in.Body.AccountID, "account_id")
		if err != nil {
			return nil, err
		}
		members, err := s.svc.AddTaskMember(ctx, p, taskID, accID, model.CardRole(in.Body.Role))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskMembersResponse{}
		resp.Body.Members = make([]TaskMemberDTO, 0, len(members))
		for _, m := range members {
			resp.Body.Members = append(resp.Body.Members, toTaskMemberDTO(m))
		}
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "remove-task-member",
		Method:        http.MethodDelete,
		Path:          "/api/v1/tasks/{id}/members/{account_id}",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove a Participant or Observer from a task (Creator or Owner)",
		Tags:          []string{"Tasks"},
	}, func(ctx context.Context, in *RemoveTaskMemberRequest) (*struct{}, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		taskID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		accID, err := parseUUIDParam(in.AccountID, "account_id")
		if err != nil {
			return nil, err
		}
		if err := s.svc.RemoveTaskMember(ctx, p, taskID, accID); err != nil {
			return nil, mapServiceErr(err)
		}
		return nil, nil
	})

	// 9. State transitions (Creator only)
	huma.Register(s.api, huma.Operation{
		OperationID: "pause-task",
		Method:      http.MethodPost,
		Path:        "/api/v1/tasks/{id}/pause",
		Summary:     "Pause a task, open a pause interval, and expire pending Inbox items (Creator only)",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *TaskIDRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.PauseTask(ctx, p, id)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "resume-task",
		Method:      http.MethodPost,
		Path:        "/api/v1/tasks/{id}/resume",
		Summary:     "Resume a paused task without auto-extending DDL (Creator only)",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *TaskIDRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.ResumeTask(ctx, p, id)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "complete-task",
		Method:      http.MethodPost,
		Path:        "/api/v1/tasks/{id}/complete",
		Summary:     "Directly mark a task as completed (Creator only)",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *TaskIDRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.DirectCompleteTask(ctx, p, id)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "cancel-task",
		Method:      http.MethodPost,
		Path:        "/api/v1/tasks/{id}/cancel",
		Summary:     "Cancel a task and expire pending Inbox items (Creator only)",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *TaskIDRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.CancelTask(ctx, p, id)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	// 10. Audit Timeline / Session Messages
	huma.Register(s.api, huma.Operation{
		OperationID: "list-task-messages",
		Method:      http.MethodGet,
		Path:        "/api/v1/tasks/{id}/messages",
		Summary:     "List task Session messages and structured audit timeline with frozen sender snapshots",
		Tags:        []string{"Tasks", "Session"},
	}, func(ctx context.Context, in *ListTaskMessagesRequest) (*ListTaskMessagesResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		taskID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		res, err := s.svc.GetTaskMessagesWithPending(ctx, p, taskID, in.AfterSeq, in.Limit)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListTaskMessagesResponse{}
		resp.Body.Messages = make([]SessionMessageDTO, 0, len(res.Messages))
		for _, mv := range res.Messages {
			resp.Body.Messages = append(resp.Body.Messages, toSessionMessageDTO(mv.Message, mv.RecallableBySender))
		}
		resp.Body.MyPendingItems = make([]InboxItemDTO, 0, len(res.MyPendingItems))
		for _, it := range res.MyPendingItems {
			resp.Body.MyPendingItems = append(resp.Body.MyPendingItems, toInboxItemDTO(it))
		}
		return resp, nil
	})
}
