package httpapi

import (
	"time"

	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/store"
)

type InboxItemDTO struct {
	ID                    string            `json:"id"`
	TaskID                string            `json:"task_id"`
	MessageID             string            `json:"message_id"`
	RecipientID           string            `json:"recipient_id"`
	ActionType            string            `json:"action_type"`
	RequesterID           *string           `json:"requester_id"`
	RequesterNameSnapshot string            `json:"requester_name_snapshot"`
	Status                string            `json:"status"`
	StatusReason          string            `json:"status_reason"`
	SupersededByName      *string           `json:"superseded_by_name"`
	CreatedAt             string            `json:"created_at"`
	ResolvedAt            *string           `json:"resolved_at"`
	Message               SessionMessageDTO `json:"message"`
}

func toInboxItemDTO(in store.InboxItemWithMessage) InboxItemDTO {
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
	return InboxItemDTO{
		ID:                    it.ID.String(),
		TaskID:                it.TaskID.String(),
		MessageID:             it.MessageID.String(),
		RecipientID:           it.RecipientID.String(),
		ActionType:            string(it.ActionType),
		RequesterID:           reqID,
		RequesterNameSnapshot: it.RequesterNameSnapshot,
		Status:                string(it.Status),
		StatusReason:          it.StatusReason,
		SupersededByName:      it.SupersededByName,
		CreatedAt:             it.CreatedAt.UTC().Format(time.RFC3339),
		ResolvedAt:            resolvedAt,
		Message:               toSessionMessageDTO(in.Message, false),
	}
}

type InboxSessionDTO struct {
	Task              TaskSummaryDTO `json:"task"`
	PendingCount      int            `json:"pending_count"`
	EarliestPendingAt string         `json:"earliest_pending_at"`
	WaitingOn         []string       `json:"waiting_on"`
	Items             []InboxItemDTO `json:"items"`
}

func toInboxSessionDTO(v service.InboxSessionView) InboxSessionDTO {
	items := make([]InboxItemDTO, 0, len(v.Items))
	for _, it := range v.Items {
		items = append(items, toInboxItemDTO(it))
	}
	waiting := v.WaitingOn
	if waiting == nil {
		waiting = []string{}
	}
	return InboxSessionDTO{
		Task:              toTaskSummaryDTO(v.Task),
		PendingCount:      v.PendingCount,
		EarliestPendingAt: v.EarliestPendingAt.UTC().Format(time.RFC3339),
		WaitingOn:         waiting,
		Items:             items,
	}
}
