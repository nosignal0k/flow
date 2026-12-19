package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/service"
)

type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func objSchema(props map[string]any, required ...string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	s := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func strProp(desc string, enumVals ...string) map[string]any {
	p := map[string]any{"type": "string", "description": desc}
	if len(enumVals) > 0 {
		p["enum"] = enumVals
	}
	return p
}

func intProp(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

func boolProp(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}

func strArrayProp(desc string) map[string]any {
	return map[string]any{
		"type":        "array",
		"items":       map[string]any{"type": "string"},
		"description": desc,
	}
}

func customFieldsProp() map[string]any {
	return map[string]any{
		"type":        "array",
		"description": "Ordered key-value custom metadata fields on the task card",
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"key":   map[string]any{"type": "string"},
				"value": map[string]any{"type": "string"},
			},
			"required": []string{"key", "value"},
		},
	}
}

func toolDefinitions() []toolDef {
	return []toolDef{
		{
			Name:        "flow_get_me",
			Description: "Get the authenticated caller account (human or Agent) along with accessible teams and projects.",
			InputSchema: objSchema(nil),
		},
		{
			Name:        "flow_list_inbox",
			Description: "List pending Inbox sessions requiring the caller's action (reply, acknowledge, review, or accept_handover).",
			InputSchema: objSchema(map[string]any{
				"sort":       strProp("Sort mode: ddl (earliest due date, then highest priority) or priority (highest priority, then earliest due date)", "ddl", "priority"),
				"team_id":    strProp("Optional team UUID filter"),
				"project_id": strProp("Optional project UUID filter"),
			}),
		},
		{
			Name:        "flow_list_tasks",
			Description: "List tasks visible to the caller grouped by the 6 Kanban status columns.",
			InputSchema: objSchema(map[string]any{
				"team_id":         strProp("Optional team UUID filter"),
				"project_id":      strProp("Optional project UUID filter"),
				"my_role":         strProp("Optional card role filter", "owner", "creator", "participant", "observer", "admin_readonly"),
				"due":             strProp("Optional due filter", "overdue", "today", "this_week", "future"),
				"priority":        strProp("Optional priority filter", "P0", "P1", "P2", "P3"),
				"member_id":       strProp("Optional task member account UUID filter"),
				"status":          strProp("Optional single status filter", "unstarted", "in_progress", "pending_review", "completed", "paused", "cancelled"),
				"completed_limit": intProp("Max completed tasks to return (default 20)"),
				"cancelled_limit": intProp("Max cancelled tasks to return (default 20)"),
			}),
		},
		{
			Name:        "flow_search_tasks",
			Description: "Search visible tasks by title, goal, acceptance criteria, or custom field values.",
			InputSchema: objSchema(map[string]any{
				"q":          strProp("Search query string"),
				"team_id":    strProp("Optional team UUID filter"),
				"project_id": strProp("Optional project UUID filter"),
				"limit":      intProp("Max results to return (default 20, max 50)"),
			}, "q"),
		},
		{
			Name:        "flow_get_task",
			Description: "Get full task details including goal, acceptance criteria, checklist, members, pause intervals, and allowed_actions.",
			InputSchema: objSchema(map[string]any{
				"task_id": strProp("Task UUID"),
			}, "task_id"),
		},
		{
			Name:        "flow_get_session_messages",
			Description: "Read a task's chronological Session messages (system audit events + chat + @ requests) and the caller's pending inbox items on this task.",
			InputSchema: objSchema(map[string]any{
				"task_id":   strProp("Task UUID"),
				"after_seq": intProp("Optional sequence cursor; return messages with seq > after_seq"),
				"limit":     intProp("Max messages to return (default 100)"),
			}, "task_id"),
		},
		{
			Name:        "flow_create_task",
			Description: "Create a new task card in a project the caller belongs to.",
			InputSchema: objSchema(map[string]any{
				"project_id":          strProp("Target project UUID"),
				"title":               strProp("Task title (1-200 chars)"),
				"goal":                strProp("Task goal / description (1-20000 chars)"),
				"planned_due_date":    strProp("Planned due date (YYYY-MM-DD)"),
				"priority":            strProp("Task priority (default P2)", "P0", "P1", "P2", "P3"),
				"owner_id":            strProp("Optional owner account UUID (defaults to caller; must be project member)"),
				"participant_ids":     strArrayProp("Optional initial participant account UUIDs"),
				"observer_ids":        strArrayProp("Optional initial observer account UUIDs"),
				"planned_start_date":  strProp("Optional planned start date (YYYY-MM-DD; defaults to team today)"),
				"acceptance_criteria": strProp("Optional acceptance criteria"),
				"checklist":           strArrayProp("Optional initial checklist item titles"),
				"custom_fields":       customFieldsProp(),
			}, "project_id", "title", "goal", "planned_due_date"),
		},
		{
			Name:        "flow_update_task",
			Description: "Update task fields (subject to Creator/Owner/Participant PolicyEngine rules and planned_start_date locking).",
			InputSchema: objSchema(map[string]any{
				"task_id":             strProp("Task UUID"),
				"title":               strProp("New title"),
				"priority":            strProp("New priority", "P0", "P1", "P2", "P3"),
				"planned_start_date":  strProp("New planned start date (YYYY-MM-DD)"),
				"planned_due_date":    strProp("New planned due date (YYYY-MM-DD)"),
				"goal":                strProp("New goal"),
				"acceptance_criteria": strProp("New acceptance criteria"),
				"custom_fields":       customFieldsProp(),
			}, "task_id"),
		},
		{
			Name:        "flow_manage_checklist",
			Description: "Add, update, or delete a checklist item on a task card.",
			InputSchema: objSchema(map[string]any{
				"task_id": strProp("Task UUID"),
				"action":  strProp("Checklist mutation action", "add", "update", "delete"),
				"item_id": strProp("Checklist item UUID (required for update and delete)"),
				"title":   strProp("Checklist item title (required for add, optional for update)"),
				"checked": boolProp("Checklist checked state (for update)"),
			}, "task_id", "action"),
		},
		{
			Name:        "flow_manage_task_members",
			Description: "Add or remove a Participant or Observer on a task card (Creator or Owner only).",
			InputSchema: objSchema(map[string]any{
				"task_id":    strProp("Task UUID"),
				"action":     strProp("Member management action", "add", "remove"),
				"account_id": strProp("Target account UUID"),
				"role":       strProp("Role to assign when action=add", "participant", "observer"),
			}, "task_id", "action", "account_id"),
		},
		{
			Name:        "flow_send_message",
			Description: "Send a plain message or an @ question (reply_mode all or any) in a task Session.",
			InputSchema: objSchema(map[string]any{
				"task_id":     strProp("Task UUID"),
				"content":     strProp("Message text (1-20000 chars)"),
				"links":       strArrayProp("Optional http/https/mailto reference URLs"),
				"mention_ids": strArrayProp("Optional account UUIDs to @ mention (creates pending Inbox items)"),
				"reply_mode":  strProp("Reply mode when mention_ids is non-empty: all (default) or any", "all", "any"),
			}, "task_id", "content"),
		},
		{
			Name:        "flow_reply_inbox_item",
			Description: "Reply to a pending @ question Inbox item (supports atomic any-mode race resolution and graceful archived_late_reply downgrade).",
			InputSchema: objSchema(map[string]any{
				"item_id": strProp("Pending Inbox item UUID"),
				"content": strProp("Reply content (1-20000 chars)"),
				"links":   strArrayProp("Optional http/https/mailto reference URLs"),
			}, "item_id", "content"),
		},
		{
			Name:        "flow_acknowledge_inbox_item",
			Description: "Acknowledge and clear a one-way Inbox notification item (assignment notice, reply ack, or review rejection).",
			InputSchema: objSchema(map[string]any{
				"item_id": strProp("Pending Inbox item UUID"),
			}, "item_id"),
		},
		{
			Name:        "flow_recall_message",
			Description: "Soft-recall a message previously sent by the caller (blocked if an @ question or handover request was already handled).",
			InputSchema: objSchema(map[string]any{
				"message_id": strProp("Session message UUID"),
			}, "message_id"),
		},
		{
			Name:        "flow_request_review",
			Description: "Submit an in_progress task for Creator review with a delivery summary and optional links (Owner or Participant only).",
			InputSchema: objSchema(map[string]any{
				"task_id":          strProp("Task UUID"),
				"delivery_summary": strProp("Delivery summary describing completed work"),
				"links":            strArrayProp("Optional http/https/mailto deliverable links"),
			}, "task_id", "delivery_summary"),
		},
		{
			Name:        "flow_approve_review",
			Description: "Approve a pending_review task and mark it completed (Creator only). Supply either task_id or item_id.",
			InputSchema: objSchema(map[string]any{
				"task_id": strProp("Task UUID (optional if item_id is supplied)"),
				"item_id": strProp("Review Inbox item UUID (optional if task_id is supplied)"),
				"comment": strProp("Optional approval comment"),
			}),
		},
		{
			Name:        "flow_reject_review",
			Description: "Reject a pending_review task and return it to in_progress with a mandatory reason (Creator only). Supply either task_id or item_id.",
			InputSchema: objSchema(map[string]any{
				"task_id": strProp("Task UUID (optional if item_id is supplied)"),
				"item_id": strProp("Review Inbox item UUID (optional if task_id is supplied)"),
				"reason":  strProp("Mandatory rejection reason"),
			}, "reason"),
		},
		{
			Name:        "flow_request_handover",
			Description: "Request Owner handover to an existing active Participant on the task (Owner only).",
			InputSchema: objSchema(map[string]any{
				"task_id":           strProp("Task UUID"),
				"target_account_id": strProp("Existing Participant account UUID"),
				"note":              strProp("Optional handover note"),
			}, "task_id", "target_account_id"),
		},
		{
			Name:        "flow_accept_handover",
			Description: "Accept a pending Owner handover Inbox request.",
			InputSchema: objSchema(map[string]any{
				"item_id": strProp("Pending accept_handover Inbox item UUID"),
			}, "item_id"),
		},
		{
			Name:        "flow_reject_handover",
			Description: "Reject a pending Owner handover Inbox request.",
			InputSchema: objSchema(map[string]any{
				"item_id": strProp("Pending accept_handover Inbox item UUID"),
				"reason":  strProp("Optional rejection reason"),
			}, "item_id"),
		},
		{
			Name:        "flow_task_lifecycle",
			Description: "Execute a Creator lifecycle transition on a task: pause, resume, complete (direct complete), or cancel.",
			InputSchema: objSchema(map[string]any{
				"task_id": strProp("Task UUID"),
				"action":  strProp("Lifecycle action", "pause", "resume", "complete", "cancel"),
			}, "task_id", "action"),
		},
	}
}

func parseReqUUID(raw, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid UUID for %s", field)
	}
	return id, nil
}

func parseOptUUID(raw *string, field string) (*uuid.UUID, error) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, nil
	}
	id, err := uuid.Parse(strings.TrimSpace(*raw))
	if err != nil {
		return nil, fmt.Errorf("invalid UUID for %s", field)
	}
	return &id, nil
}

func parseUUIDSlice(raws []string, field string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(raws))
	for _, r := range raws {
		id, err := parseReqUUID(r, field)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

func decodeArgs(raw json.RawMessage, dst any) error {
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("{}")
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("invalid tool arguments: %w", err)
	}
	return nil
}

var errUnknownTool = errors.New("unknown tool")

func (s *Server) callTool(ctx context.Context, p service.Principal, meta service.RequestMeta, name string, rawArgs json.RawMessage) (any, error) {
	switch name {
	case "flow_get_me":
		teams, err := s.svc.ListTeams(ctx, p)
		if err != nil {
			return nil, err
		}
		projects, err := s.svc.ListProjects(ctx, p, nil)
		if err != nil {
			return nil, err
		}
		tOut := make([]map[string]any, 0, len(teams))
		for _, t := range teams {
			tOut = append(tOut, presentTeam(t))
		}
		pOut := make([]map[string]any, 0, len(projects))
		for _, pr := range projects {
			pOut = append(pOut, presentProject(pr))
		}
		return map[string]any{
			"account":  presentAccount(p.Account),
			"teams":    tOut,
			"projects": pOut,
		}, nil

	case "flow_list_inbox":
		var a struct {
			Sort      string  `json:"sort"`
			TeamID    *string `json:"team_id"`
			ProjectID *string `json:"project_id"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		teamID, err := parseOptUUID(a.TeamID, "team_id")
		if err != nil {
			return nil, err
		}
		projectID, err := parseOptUUID(a.ProjectID, "project_id")
		if err != nil {
			return nil, err
		}
		res, err := s.svc.ListInbox(ctx, p, a.Sort, teamID, projectID)
		if err != nil {
			return nil, err
		}
		return presentInboxResult(res), nil

	case "flow_list_tasks":
		var a struct {
			TeamID         *string `json:"team_id"`
			ProjectID      *string `json:"project_id"`
			MyRole         string  `json:"my_role"`
			Due            string  `json:"due"`
			Priority       *string `json:"priority"`
			MemberID       *string `json:"member_id"`
			Status         *string `json:"status"`
			CompletedLimit int     `json:"completed_limit"`
			CancelledLimit int     `json:"cancelled_limit"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		teamID, err := parseOptUUID(a.TeamID, "team_id")
		if err != nil {
			return nil, err
		}
		projectID, err := parseOptUUID(a.ProjectID, "project_id")
		if err != nil {
			return nil, err
		}
		memberID, err := parseOptUUID(a.MemberID, "member_id")
		if err != nil {
			return nil, err
		}
		var prioPtr *model.TaskPriority
		if a.Priority != nil && strings.TrimSpace(*a.Priority) != "" {
			pr := model.TaskPriority(strings.TrimSpace(*a.Priority))
			if !pr.Valid() {
				return nil, fmt.Errorf("priority must be P0, P1, P2, or P3")
			}
			prioPtr = &pr
		}
		var statusPtr *model.TaskStatus
		if a.Status != nil && strings.TrimSpace(*a.Status) != "" {
			st := model.TaskStatus(strings.TrimSpace(*a.Status))
			if !st.Valid() {
				return nil, fmt.Errorf("invalid status %q", *a.Status)
			}
			statusPtr = &st
		}
		myRole := strings.TrimSpace(a.MyRole)
		if myRole == "all" {
			myRole = ""
		}
		due := strings.TrimSpace(a.Due)
		if due == "all" {
			due = ""
		}
		res, err := s.svc.ListTasksKanban(ctx, p, service.ListTasksInput{
			TeamID:         teamID,
			ProjectID:      projectID,
			MyRole:         myRole,
			Due:            due,
			Priority:       prioPtr,
			MemberID:       memberID,
			Status:         statusPtr,
			CompletedLimit: a.CompletedLimit,
			CancelledLimit: a.CancelledLimit,
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"columns": map[string]any{
				"unstarted":      presentKanbanColumn(res.Columns[model.TaskStatusUnstarted]),
				"in_progress":    presentKanbanColumn(res.Columns[model.TaskStatusInProgress]),
				"pending_review": presentKanbanColumn(res.Columns[model.TaskStatusPendingReview]),
				"paused":         presentKanbanColumn(res.Columns[model.TaskStatusPaused]),
				"completed":      presentKanbanColumn(res.Columns[model.TaskStatusCompleted]),
				"cancelled":      presentKanbanColumn(res.Columns[model.TaskStatusCancelled]),
			},
		}, nil

	case "flow_search_tasks":
		var a struct {
			Q         string  `json:"q"`
			TeamID    *string `json:"team_id"`
			ProjectID *string `json:"project_id"`
			Limit     int     `json:"limit"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		teamID, err := parseOptUUID(a.TeamID, "team_id")
		if err != nil {
			return nil, err
		}
		projectID, err := parseOptUUID(a.ProjectID, "project_id")
		if err != nil {
			return nil, err
		}
		res, err := s.svc.SearchTasks(ctx, p, service.SearchTasksInput{
			Query:     a.Q,
			TeamID:    teamID,
			ProjectID: projectID,
			Limit:     a.Limit,
		})
		if err != nil {
			return nil, err
		}
		items := make([]map[string]any, 0, len(res.Items))
		for _, it := range res.Items {
			items = append(items, presentTaskSummary(it))
		}
		return map[string]any{"items": items, "total": res.Total}, nil

	case "flow_get_task":
		var a struct {
			TaskID string `json:"task_id"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		taskID, err := parseReqUUID(a.TaskID, "task_id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.GetTaskDetail(ctx, p, taskID)
		if err != nil {
			return nil, err
		}
		return presentTaskDetail(detail), nil

	case "flow_get_session_messages":
		var a struct {
			TaskID   string `json:"task_id"`
			AfterSeq int64  `json:"after_seq"`
			Limit    int    `json:"limit"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		taskID, err := parseReqUUID(a.TaskID, "task_id")
		if err != nil {
			return nil, err
		}
		res, err := s.svc.GetTaskMessagesWithPending(ctx, p, taskID, a.AfterSeq, a.Limit)
		if err != nil {
			return nil, err
		}
		msgs := make([]map[string]any, 0, len(res.Messages))
		for _, mv := range res.Messages {
			msgs = append(msgs, presentSessionMessage(mv.Message, mv.RecallableBySender))
		}
		pending := make([]map[string]any, 0, len(res.MyPendingItems))
		for _, it := range res.MyPendingItems {
			pending = append(pending, presentInboxItem(it))
		}
		return map[string]any{
			"messages":         msgs,
			"my_pending_items": pending,
		}, nil

	case "flow_create_task":
		var a struct {
			ProjectID          string   `json:"project_id"`
			Title              string   `json:"title"`
			Priority           string   `json:"priority"`
			OwnerID            *string  `json:"owner_id"`
			ParticipantIDs     []string `json:"participant_ids"`
			ObserverIDs        []string `json:"observer_ids"`
			PlannedStartDate   *string  `json:"planned_start_date"`
			PlannedDueDate     string   `json:"planned_due_date"`
			Goal               string   `json:"goal"`
			AcceptanceCriteria string   `json:"acceptance_criteria"`
			Checklist          []string `json:"checklist"`
			CustomFields       []struct {
				Key   string `json:"key"`
				Value string `json:"value"`
			} `json:"custom_fields"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		projID, err := parseReqUUID(a.ProjectID, "project_id")
		if err != nil {
			return nil, err
		}
		ownerID, err := parseOptUUID(a.OwnerID, "owner_id")
		if err != nil {
			return nil, err
		}
		partIDs, err := parseUUIDSlice(a.ParticipantIDs, "participant_ids")
		if err != nil {
			return nil, err
		}
		obsIDs, err := parseUUIDSlice(a.ObserverIDs, "observer_ids")
		if err != nil {
			return nil, err
		}
		var startPtr *model.Date
		if a.PlannedStartDate != nil && strings.TrimSpace(*a.PlannedStartDate) != "" {
			d, err := model.ParseDate(*a.PlannedStartDate)
			if err != nil {
				return nil, fmt.Errorf("invalid planned_start_date: %w", err)
			}
			startPtr = &d
		}
		dueDate, err := model.ParseDate(a.PlannedDueDate)
		if err != nil {
			return nil, fmt.Errorf("invalid planned_due_date: %w", err)
		}
		cf := make([]model.CustomField, 0, len(a.CustomFields))
		for _, f := range a.CustomFields {
			cf = append(cf, model.CustomField{Key: f.Key, Value: f.Value})
		}
		detail, err := s.svc.CreateTask(ctx, p, service.CreateTaskInput{
			ProjectID:          projID,
			Title:              a.Title,
			Priority:           a.Priority,
			OwnerID:            ownerID,
			ParticipantIDs:     partIDs,
			ObserverIDs:        obsIDs,
			PlannedStartDate:   startPtr,
			PlannedDueDate:     dueDate,
			Goal:               a.Goal,
			AcceptanceCriteria: a.AcceptanceCriteria,
			Checklist:          a.Checklist,
			CustomFields:       cf,
		}, meta)
		if err != nil {
			return nil, err
		}
		return presentTaskDetail(detail), nil

	case "flow_update_task":
		var a struct {
			TaskID             string  `json:"task_id"`
			Title              *string `json:"title"`
			Priority           *string `json:"priority"`
			PlannedStartDate   *string `json:"planned_start_date"`
			PlannedDueDate     *string `json:"planned_due_date"`
			Goal               *string `json:"goal"`
			AcceptanceCriteria *string `json:"acceptance_criteria"`
			CustomFields       *[]struct {
				Key   string `json:"key"`
				Value string `json:"value"`
			} `json:"custom_fields"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		taskID, err := parseReqUUID(a.TaskID, "task_id")
		if err != nil {
			return nil, err
		}
		in := service.UpdateTaskInput{
			Title:              a.Title,
			Priority:           a.Priority,
			Goal:               a.Goal,
			AcceptanceCriteria: a.AcceptanceCriteria,
		}
		if a.PlannedStartDate != nil {
			d, err := model.ParseDate(*a.PlannedStartDate)
			if err != nil {
				return nil, fmt.Errorf("invalid planned_start_date: %w", err)
			}
			in.PlannedStartDate = &d
		}
		if a.PlannedDueDate != nil {
			d, err := model.ParseDate(*a.PlannedDueDate)
			if err != nil {
				return nil, fmt.Errorf("invalid planned_due_date: %w", err)
			}
			in.PlannedDueDate = &d
		}
		if a.CustomFields != nil {
			cf := make([]model.CustomField, 0, len(*a.CustomFields))
			for _, f := range *a.CustomFields {
				cf = append(cf, model.CustomField{Key: f.Key, Value: f.Value})
			}
			in.CustomFields = &cf
		}
		detail, err := s.svc.UpdateTask(ctx, p, taskID, in)
		if err != nil {
			return nil, err
		}
		return presentTaskDetail(detail), nil

	case "flow_manage_checklist":
		var a struct {
			TaskID  string  `json:"task_id"`
			Action  string  `json:"action"`
			ItemID  *string `json:"item_id"`
			Title   *string `json:"title"`
			Checked *bool   `json:"checked"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		taskID, err := parseReqUUID(a.TaskID, "task_id")
		if err != nil {
			return nil, err
		}
		switch strings.TrimSpace(a.Action) {
		case "add":
			title := ""
			if a.Title != nil {
				title = *a.Title
			}
			item, err := s.svc.AddChecklistItem(ctx, p, taskID, title)
			if err != nil {
				return nil, err
			}
			return map[string]any{"item": presentChecklistItem(item)}, nil
		case "update":
			itemID, err := parseOptUUID(a.ItemID, "item_id")
			if err != nil || itemID == nil {
				return nil, fmt.Errorf("item_id is required for checklist update")
			}
			item, err := s.svc.UpdateChecklistItem(ctx, p, taskID, *itemID, a.Title, a.Checked)
			if err != nil {
				return nil, err
			}
			return map[string]any{"item": presentChecklistItem(item)}, nil
		case "delete":
			itemID, err := parseOptUUID(a.ItemID, "item_id")
			if err != nil || itemID == nil {
				return nil, fmt.Errorf("item_id is required for checklist delete")
			}
			if err := s.svc.DeleteChecklistItem(ctx, p, taskID, *itemID); err != nil {
				return nil, err
			}
			return map[string]any{"deleted": true, "item_id": itemID.String()}, nil
		default:
			return nil, fmt.Errorf("action must be add, update, or delete")
		}

	case "flow_manage_task_members":
		var a struct {
			TaskID    string `json:"task_id"`
			Action    string `json:"action"`
			AccountID string `json:"account_id"`
			Role      string `json:"role"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		taskID, err := parseReqUUID(a.TaskID, "task_id")
		if err != nil {
			return nil, err
		}
		accID, err := parseReqUUID(a.AccountID, "account_id")
		if err != nil {
			return nil, err
		}
		switch strings.TrimSpace(a.Action) {
		case "add":
			members, err := s.svc.AddTaskMember(ctx, p, taskID, accID, model.CardRole(strings.TrimSpace(a.Role)))
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, 0, len(members))
			for _, m := range members {
				out = append(out, presentTaskMember(m))
			}
			return map[string]any{"members": out}, nil
		case "remove":
			if err := s.svc.RemoveTaskMember(ctx, p, taskID, accID); err != nil {
				return nil, err
			}
			return map[string]any{"removed": true, "account_id": accID.String()}, nil
		default:
			return nil, fmt.Errorf("action must be add or remove")
		}

	case "flow_send_message":
		var a struct {
			TaskID     string   `json:"task_id"`
			Content    string   `json:"content"`
			Links      []string `json:"links"`
			MentionIDs []string `json:"mention_ids"`
			ReplyMode  string   `json:"reply_mode"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		taskID, err := parseReqUUID(a.TaskID, "task_id")
		if err != nil {
			return nil, err
		}
		mIDs, err := parseUUIDSlice(a.MentionIDs, "mention_ids")
		if err != nil {
			return nil, err
		}
		mv, err := s.svc.SendSessionMessage(ctx, p, taskID, service.SendMessageInput{
			Content:    a.Content,
			Links:      a.Links,
			MentionIDs: mIDs,
			ReplyMode:  a.ReplyMode,
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{"message": presentSessionMessage(mv.Message, mv.RecallableBySender)}, nil

	case "flow_reply_inbox_item":
		var a struct {
			ItemID  string   `json:"item_id"`
			Content string   `json:"content"`
			Links   []string `json:"links"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		itemID, err := parseReqUUID(a.ItemID, "item_id")
		if err != nil {
			return nil, err
		}
		res, err := s.svc.ReplyInboxItem(ctx, p, itemID, a.Content, a.Links)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"message":              presentSessionMessage(res.Message.Message, res.Message.RecallableBySender),
			"downgraded_from_race": res.DowngradedFromRace,
			"resolved_by_name":     res.ResolvedByName,
		}, nil

	case "flow_acknowledge_inbox_item":
		var a struct {
			ItemID string `json:"item_id"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		itemID, err := parseReqUUID(a.ItemID, "item_id")
		if err != nil {
			return nil, err
		}
		it, err := s.svc.AcknowledgeInboxItem(ctx, p, itemID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"item": presentInboxItem(it)}, nil

	case "flow_recall_message":
		var a struct {
			MessageID string `json:"message_id"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		msgID, err := parseReqUUID(a.MessageID, "message_id")
		if err != nil {
			return nil, err
		}
		mv, err := s.svc.RecallSessionMessage(ctx, p, msgID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"message": presentSessionMessage(mv.Message, mv.RecallableBySender)}, nil

	case "flow_request_review":
		var a struct {
			TaskID          string   `json:"task_id"`
			DeliverySummary string   `json:"delivery_summary"`
			Links           []string `json:"links"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		taskID, err := parseReqUUID(a.TaskID, "task_id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.RequestReview(ctx, p, taskID, a.DeliverySummary, a.Links)
		if err != nil {
			return nil, err
		}
		return presentTaskDetail(detail), nil

	case "flow_approve_review":
		var a struct {
			TaskID  *string `json:"task_id"`
			ItemID  *string `json:"item_id"`
			Comment string  `json:"comment"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		itemID, err := parseOptUUID(a.ItemID, "item_id")
		if err != nil {
			return nil, err
		}
		taskID, err := parseOptUUID(a.TaskID, "task_id")
		if err != nil {
			return nil, err
		}
		var detail service.TaskDetailView
		switch {
		case itemID != nil:
			detail, err = s.svc.ApproveReviewByItem(ctx, p, *itemID, a.Comment)
		case taskID != nil:
			detail, err = s.svc.ApproveReviewByTask(ctx, p, *taskID, a.Comment)
		default:
			return nil, fmt.Errorf("task_id or item_id is required")
		}
		if err != nil {
			return nil, err
		}
		return presentTaskDetail(detail), nil

	case "flow_reject_review":
		var a struct {
			TaskID *string `json:"task_id"`
			ItemID *string `json:"item_id"`
			Reason string  `json:"reason"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		itemID, err := parseOptUUID(a.ItemID, "item_id")
		if err != nil {
			return nil, err
		}
		taskID, err := parseOptUUID(a.TaskID, "task_id")
		if err != nil {
			return nil, err
		}
		var detail service.TaskDetailView
		switch {
		case itemID != nil:
			detail, err = s.svc.RejectReviewByItem(ctx, p, *itemID, a.Reason)
		case taskID != nil:
			detail, err = s.svc.RejectReviewByTask(ctx, p, *taskID, a.Reason)
		default:
			return nil, fmt.Errorf("task_id or item_id is required")
		}
		if err != nil {
			return nil, err
		}
		return presentTaskDetail(detail), nil

	case "flow_request_handover":
		var a struct {
			TaskID          string `json:"task_id"`
			TargetAccountID string `json:"target_account_id"`
			Note            string `json:"note"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		taskID, err := parseReqUUID(a.TaskID, "task_id")
		if err != nil {
			return nil, err
		}
		targetID, err := parseReqUUID(a.TargetAccountID, "target_account_id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.RequestHandover(ctx, p, taskID, targetID, a.Note)
		if err != nil {
			return nil, err
		}
		return presentTaskDetail(detail), nil

	case "flow_accept_handover":
		var a struct {
			ItemID string `json:"item_id"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		itemID, err := parseReqUUID(a.ItemID, "item_id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.AcceptHandoverByItem(ctx, p, itemID)
		if err != nil {
			return nil, err
		}
		return presentTaskDetail(detail), nil

	case "flow_reject_handover":
		var a struct {
			ItemID string `json:"item_id"`
			Reason string `json:"reason"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		itemID, err := parseReqUUID(a.ItemID, "item_id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.RejectHandoverByItem(ctx, p, itemID, a.Reason)
		if err != nil {
			return nil, err
		}
		return presentTaskDetail(detail), nil

	case "flow_task_lifecycle":
		var a struct {
			TaskID string `json:"task_id"`
			Action string `json:"action"`
		}
		if err := decodeArgs(rawArgs, &a); err != nil {
			return nil, err
		}
		taskID, err := parseReqUUID(a.TaskID, "task_id")
		if err != nil {
			return nil, err
		}
		var detail service.TaskDetailView
		switch strings.TrimSpace(a.Action) {
		case "pause":
			detail, err = s.svc.PauseTask(ctx, p, taskID)
		case "resume":
			detail, err = s.svc.ResumeTask(ctx, p, taskID)
		case "complete":
			detail, err = s.svc.DirectCompleteTask(ctx, p, taskID)
		case "cancel":
			detail, err = s.svc.CancelTask(ctx, p, taskID)
		default:
			return nil, fmt.Errorf("action must be pause, resume, complete, or cancel")
		}
		if err != nil {
			return nil, err
		}
		return presentTaskDetail(detail), nil

	default:
		return nil, errUnknownTool
	}
}

func formatToolError(err error) map[string]any {
	var appErr *service.AppError
	if errors.As(err, &appErr) {
		return map[string]any{
			"error": map[string]any{
				"code":   appErr.Code,
				"status": appErr.Status,
				"detail": appErr.Detail,
			},
		}
	}
	return map[string]any{
		"error": map[string]any{
			"code":   service.CodeValidationError,
			"status": http.StatusUnprocessableEntity,
			"detail": err.Error(),
		},
	}
}
