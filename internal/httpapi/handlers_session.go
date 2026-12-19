package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/service"
)

type ListInboxRequest struct {
	Sort      string `query:"sort" default:"ddl"`
	TeamID    string `query:"team_id"`
	ProjectID string `query:"project_id"`
}

type ListInboxResponse struct {
	Body struct {
		Sessions     []InboxSessionDTO `json:"sessions"`
		TotalPending int               `json:"total_pending"`
	}
}

type SendMessageRequest struct {
	ID   string `path:"id"`
	Body struct {
		Content    string   `json:"content" minLength:"1"`
		Links      []string `json:"links,omitempty"`
		MentionIDs []string `json:"mention_ids,omitempty"`
		ReplyMode  string   `json:"reply_mode,omitempty"`
	}
}

type MessageResponse struct {
	Body struct {
		Message SessionMessageDTO `json:"message"`
	}
}

type MessageIDRequest struct {
	ID string `path:"id"`
}

type InboxItemIDRequest struct {
	ID string `path:"id"`
}

type InboxItemResponse struct {
	Body struct {
		Item InboxItemDTO `json:"item"`
	}
}

type ReplyInboxItemRequest struct {
	ID   string `path:"id"`
	Body struct {
		Content string   `json:"content" minLength:"1"`
		Links   []string `json:"links,omitempty"`
	}
}

type ReplyInboxItemResponse struct {
	Body struct {
		Message            SessionMessageDTO `json:"message"`
		DowngradedFromRace bool              `json:"downgraded_from_race"`
		ResolvedByName     *string           `json:"resolved_by_name"`
	}
}

type RequestReviewRequest struct {
	ID   string `path:"id"`
	Body struct {
		DeliverySummary string   `json:"delivery_summary" minLength:"1"`
		Links           []string `json:"links,omitempty"`
	}
}

type ApproveReviewRequest struct {
	ID   string `path:"id"`
	Body struct {
		Comment string `json:"comment,omitempty"`
	}
}

type RejectReviewRequest struct {
	ID   string `path:"id"`
	Body struct {
		Reason string `json:"reason" minLength:"1"`
	}
}

type RequestHandoverRequest struct {
	ID   string `path:"id"`
	Body struct {
		TargetAccountID string `json:"target_account_id"`
		Note            string `json:"note,omitempty"`
	}
}

type RejectHandoverRequest struct {
	ID   string `path:"id"`
	Body struct {
		Reason string `json:"reason,omitempty"`
	}
}

func (s *Server) registerSessionAndInboxRoutes() {
	// 1. Inbox list
	huma.Register(s.api, huma.Operation{
		OperationID: "list-inbox",
		Method:      http.MethodGet,
		Path:        "/api/v1/inbox",
		Summary:     "List pending Inbox sessions grouped by task with DDL or Priority sorting",
		Tags:        []string{"Inbox"},
	}, func(ctx context.Context, in *ListInboxRequest) (*ListInboxResponse, error) {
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
		res, err := s.svc.ListInbox(ctx, p, in.Sort, teamID, projID)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListInboxResponse{}
		resp.Body.Sessions = make([]InboxSessionDTO, 0, len(res.Sessions))
		for _, sv := range res.Sessions {
			resp.Body.Sessions = append(resp.Body.Sessions, toInboxSessionDTO(sv))
		}
		resp.Body.TotalPending = res.TotalPending
		return resp, nil
	})

	// 2. Post Session message (plain or @ question with reply_mode all/any)
	huma.Register(s.api, huma.Operation{
		OperationID:   "send-task-message",
		Method:        http.MethodPost,
		Path:          "/api/v1/tasks/{id}/messages",
		DefaultStatus: http.StatusCreated,
		Summary:       "Send a plain message or @ question (all/any mode) in a task Session",
		Tags:          []string{"Session"},
	}, func(ctx context.Context, in *SendMessageRequest) (*MessageResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		taskID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		mentionIDs := make([]uuid.UUID, 0, len(in.Body.MentionIDs))
		for _, raw := range in.Body.MentionIDs {
			uid, err := parseUUIDParam(raw, "mention_ids")
			if err != nil {
				return nil, err
			}
			mentionIDs = append(mentionIDs, uid)
		}
		mv, err := s.svc.SendSessionMessage(ctx, p, taskID, service.SendMessageInput{
			Content:    in.Body.Content,
			Links:      in.Body.Links,
			MentionIDs: mentionIDs,
			ReplyMode:  in.Body.ReplyMode,
		})
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &MessageResponse{}
		resp.Body.Message = toSessionMessageDTO(mv.Message, mv.RecallableBySender)
		return resp, nil
	})

	// 3. Soft-recall message
	huma.Register(s.api, huma.Operation{
		OperationID: "recall-message",
		Method:      http.MethodPost,
		Path:        "/api/v1/messages/{id}/recall",
		Summary:     "Soft-recall own plain message (anytime) or unhandled @ message (preserves DB content)",
		Tags:        []string{"Session"},
	}, func(ctx context.Context, in *MessageIDRequest) (*MessageResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		msgID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		mv, err := s.svc.RecallSessionMessage(ctx, p, msgID)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &MessageResponse{}
		resp.Body.Message = toSessionMessageDTO(mv.Message, mv.RecallableBySender)
		return resp, nil
	})

	// 4. Reply to pending @ Inbox item (with FOR UPDATE any-mode race downgrade)
	huma.Register(s.api, huma.Operation{
		OperationID: "reply-inbox-item",
		Method:      http.MethodPost,
		Path:        "/api/v1/inbox/items/{id}/reply",
		Summary:     "Reply to a pending @ Inbox item with any-mode race arbitration and draft downgrade",
		Tags:        []string{"Inbox"},
	}, func(ctx context.Context, in *ReplyInboxItemRequest) (*ReplyInboxItemResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		itemID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		res, err := s.svc.ReplyInboxItem(ctx, p, itemID, in.Body.Content, in.Body.Links)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ReplyInboxItemResponse{}
		resp.Body.Message = toSessionMessageDTO(res.Message.Message, res.Message.RecallableBySender)
		resp.Body.DowngradedFromRace = res.DowngradedFromRace
		resp.Body.ResolvedByName = res.ResolvedByName
		return resp, nil
	})

	// 5. Acknowledge one-way notice
	huma.Register(s.api, huma.Operation{
		OperationID: "acknowledge-inbox-item",
		Method:      http.MethodPost,
		Path:        "/api/v1/inbox/items/{id}/acknowledge",
		Summary:     "Acknowledge a one-way notice (assignment, reply, or review rejection)",
		Tags:        []string{"Inbox"},
	}, func(ctx context.Context, in *InboxItemIDRequest) (*InboxItemResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		itemID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		it, err := s.svc.AcknowledgeInboxItem(ctx, p, itemID)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &InboxItemResponse{}
		resp.Body.Item = toInboxItemDTO(it)
		return resp, nil
	})

	// 6. Approve / Reject review by Inbox item ID
	huma.Register(s.api, huma.Operation{
		OperationID: "approve-inbox-review",
		Method:      http.MethodPost,
		Path:        "/api/v1/inbox/items/{id}/approve",
		Summary:     "Approve a review request from Inbox and mark the task completed (Creator only)",
		Tags:        []string{"Inbox", "Tasks"},
	}, func(ctx context.Context, in *ApproveReviewRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		itemID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.ApproveReviewByItem(ctx, p, itemID, in.Body.Comment)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "reject-inbox-review",
		Method:      http.MethodPost,
		Path:        "/api/v1/inbox/items/{id}/reject",
		Summary:     "Reject a review request from Inbox with mandatory reason (Creator only)",
		Tags:        []string{"Inbox", "Tasks"},
	}, func(ctx context.Context, in *RejectReviewRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		itemID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.RejectReviewByItem(ctx, p, itemID, in.Body.Reason)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	// 7. Accept / Reject Owner handover by Inbox item ID
	huma.Register(s.api, huma.Operation{
		OperationID: "accept-inbox-handover",
		Method:      http.MethodPost,
		Path:        "/api/v1/inbox/items/{id}/accept-handover",
		Summary:     "Accept Owner handover request and atomically swap Owner and Participant roles",
		Tags:        []string{"Inbox", "Tasks"},
	}, func(ctx context.Context, in *InboxItemIDRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		itemID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.AcceptHandoverByItem(ctx, p, itemID)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "reject-inbox-handover",
		Method:      http.MethodPost,
		Path:        "/api/v1/inbox/items/{id}/reject-handover",
		Summary:     "Decline Owner handover request without changing the current Owner",
		Tags:        []string{"Inbox", "Tasks"},
	}, func(ctx context.Context, in *RejectHandoverRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		itemID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.RejectHandoverByItem(ctx, p, itemID, in.Body.Reason)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	// 8. Task-scoped Review & Handover endpoints
	huma.Register(s.api, huma.Operation{
		OperationID: "request-task-review",
		Method:      http.MethodPost,
		Path:        "/api/v1/tasks/{id}/request-review",
		Summary:     "Submit delivery summary and request completion review (Owner or Participant)",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *RequestReviewRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		taskID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.RequestReview(ctx, p, taskID, in.Body.DeliverySummary, in.Body.Links)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "approve-task-review",
		Method:      http.MethodPost,
		Path:        "/api/v1/tasks/{id}/review/approve",
		Summary:     "Approve pending review on a task and mark it completed (Creator only)",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *ApproveReviewRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		taskID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.ApproveReviewByTask(ctx, p, taskID, in.Body.Comment)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "reject-task-review",
		Method:      http.MethodPost,
		Path:        "/api/v1/tasks/{id}/review/reject",
		Summary:     "Reject pending review on a task with mandatory reason (Creator only)",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *RejectReviewRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		taskID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.RejectReviewByTask(ctx, p, taskID, in.Body.Reason)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "request-task-handover",
		Method:      http.MethodPost,
		Path:        "/api/v1/tasks/{id}/request-handover",
		Summary:     "Request Owner handover to an existing card Participant (current Owner only)",
		Tags:        []string{"Tasks"},
	}, func(ctx context.Context, in *RequestHandoverRequest) (*TaskDetailResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		taskID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		targetID, err := parseUUIDParam(in.Body.TargetAccountID, "target_account_id")
		if err != nil {
			return nil, err
		}
		detail, err := s.svc.RequestHandover(ctx, p, taskID, targetID, in.Body.Note)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TaskDetailResponse{}
		resp.Body.Task = toTaskDetailDTO(detail)
		return resp, nil
	})
}
