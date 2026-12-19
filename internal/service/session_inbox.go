package service

import (
	"context"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/domain/policy"
	"github.com/nosignal0k/flow/internal/domain/statemachine"
	"github.com/nosignal0k/flow/internal/store"
)

type SendMessageInput struct {
	Content    string
	Links      []string
	MentionIDs []uuid.UUID
	ReplyMode  string // "all" (default when mentions present) | "any"
}

type MessageView struct {
	Message            model.SessionMessage
	RecallableBySender bool
}

type TaskMessagesResult struct {
	Messages       []MessageView
	MyPendingItems []store.InboxItemWithMessage
}

type ReplyInboxItemResult struct {
	Message            MessageView
	DowngradedFromRace bool
	ResolvedByName     *string
}

type InboxSessionView struct {
	Task              TaskSummaryView
	PendingCount      int
	EarliestPendingAt time.Time
	WaitingOn         []string
	Items             []store.InboxItemWithMessage
}

type InboxResult struct {
	Sessions     []InboxSessionView
	TotalPending int
}

// validateLinks strictly enforces the http://, https://, mailto: protocol allowlist on backend.
func validateLinks(rawLinks []string) ([]string, error) {
	if len(rawLinks) > 20 {
		return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "at most 20 links allowed per message")
	}
	out := make([]string, 0, len(rawLinks))
	for _, raw := range rawLinks {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if len(s) > 2048 {
			return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "link URL exceeds 2048 characters")
		}
		for _, r := range s {
			if r < 0x20 || r == 0x7f {
				return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "link URL contains invalid control characters")
			}
		}
		if strings.HasPrefix(s, "//") {
			return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "protocol-relative URLs are not allowed")
		}
		u, err := url.Parse(s)
		if err != nil {
			return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "invalid URL in links")
		}
		scheme := strings.ToLower(u.Scheme)
		switch scheme {
		case "http", "https":
			if u.Host == "" {
				return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "http/https link must include a host")
			}
		case "mailto":
			if strings.TrimSpace(u.Opaque) == "" {
				return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "mailto link must include an address")
			}
		default:
			return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "link protocol must be http, https, or mailto")
		}
		out = append(out, s)
	}
	return out, nil
}

func computeRecallableBySender(msg model.SessionMessage, handled bool) bool {
	if msg.RecalledAt != nil || msg.SenderID == nil {
		return false
	}
	switch msg.Kind {
	case model.MessageKindPlain, model.MessageKindArchivedLateReply:
		return true
	case model.MessageKindQuestion, model.MessageKindHandoverRequest:
		return !handled && msg.ResolvedAt == nil
	default:
		return false
	}
}

func senderKindForAccount(a model.Account) model.SenderKindSnapshot {
	if a.Kind == model.AccountKindAgent {
		return model.SenderKindAgent
	}
	return model.SenderKindHuman
}

// GetTaskMessagesWithPending returns the task's session messages with recallability flags plus the caller's pending inbox items on this task.
func (s *Service) GetTaskMessagesWithPending(ctx context.Context, p Principal, taskID uuid.UUID, afterSeq int64, limit int) (TaskMessagesResult, error) {
	_, _ = s.AutoStartDueTasks(ctx)
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskMessagesResult{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionViewCard); err != nil {
		return TaskMessagesResult{}, mapPolicyErr(err)
	}
	msgs, err := s.store.ListTaskMessages(ctx, taskID, afterSeq, limit)
	if err != nil {
		return TaskMessagesResult{}, mapStoreErr(err, "task not found", "conflict")
	}
	handled, err := s.store.ListMessageHandledFlags(ctx, taskID)
	if err != nil {
		return TaskMessagesResult{}, mapStoreErr(err, "not found", "conflict")
	}
	views := make([]MessageView, 0, len(msgs))
	for _, m := range msgs {
		views = append(views, MessageView{
			Message:            m,
			RecallableBySender: computeRecallableBySender(m, handled[m.ID]),
		})
	}
	pending, err := s.store.ListPendingInboxForTaskRecipient(ctx, taskID, p.Account.ID)
	if err != nil {
		return TaskMessagesResult{}, mapStoreErr(err, "not found", "conflict")
	}
	return TaskMessagesResult{
		Messages:       views,
		MyPendingItems: pending,
	}, nil
}

// SendSessionMessage sends a plain message or @ question (reply_mode all/any) in a task Session.
func (s *Service) SendSessionMessage(ctx context.Context, p Principal, taskID uuid.UUID, in SendMessageInput) (MessageView, error) {
	_, _ = s.AutoStartDueTasks(ctx)
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return MessageView{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionSendPlainMessage); err != nil {
		return MessageView{}, mapPolicyErr(err)
	}
	if b.Task.Status.IsTerminal() {
		return MessageView{}, newErr(http.StatusConflict, CodeTaskTerminal, "cannot post messages on a completed or cancelled task")
	}

	content := strings.TrimSpace(in.Content)
	if content == "" || len([]rune(content)) > 20000 {
		return MessageView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "content must be 1-20000 characters")
	}
	links, err := validateLinks(in.Links)
	if err != nil {
		return MessageView{}, err
	}

	// Deduplicate mention IDs
	mentionIDs := make([]uuid.UUID, 0, len(in.MentionIDs))
	seenMention := make(map[uuid.UUID]struct{}, len(in.MentionIDs))
	for _, uid := range in.MentionIDs {
		if uid == p.Account.ID {
			continue
		}
		if _, dup := seenMention[uid]; dup {
			continue
		}
		seenMention[uid] = struct{}{}
		mentionIDs = append(mentionIDs, uid)
	}

	now := s.now()
	msgKind := model.MessageKindPlain
	replyMode := model.ReplyModeNone
	var roleUpserts []store.MemberUpsertOp
	var eventsBefore []model.SessionMessage
	var mentions []model.MessageMention
	var inboxItems []model.InboxItem
	var recipientIDs []uuid.UUID
	msgID := model.NewID()

	if len(mentionIDs) > 0 {
		if b.Task.Status == model.TaskStatusPaused {
			return MessageView{}, newErr(http.StatusConflict, CodeTaskPaused, "cannot create @ requests while task is paused")
		}
		// Prevent Agent-to-Agent infinite @ ping-pong loops
		if p.Account.Kind == model.AccountKindAgent && !s.allowAgentMention(taskID, p.Account.ID) {
			return MessageView{}, newErr(http.StatusTooManyRequests, CodeAgentMentionRateLimited, "agent @ mention rate limit exceeded for this task")
		}

		msgKind = model.MessageKindQuestion
		rm := strings.TrimSpace(in.ReplyMode)
		switch rm {
		case "", "all":
			replyMode = model.ReplyModeAll
		case "any":
			replyMode = model.ReplyModeAny
		default:
			return MessageView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "reply_mode must be all or any")
		}

		canInvite := s.policy.AuthorizeCardAction(cardCtx, policy.ActionInviteProjectMemberToCard) == nil
		senderID := p.Account.ID

		for _, uid := range mentionIDs {
			targetRoles := viewerCardRoles(b.Members, uid)
			targetAcc, err := s.store.GetAccountByID(ctx, uid)
			if err != nil {
				return MessageView{}, mapStoreErr(err, "mentioned account not found", "conflict")
			}
			if !targetAcc.IsActive() {
				return MessageView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "cannot mention a disabled account")
			}

			switch {
			case targetRoles.Creator || targetRoles.Owner || targetRoles.Participant:
				// Existing active participant/owner/creator: any active card member may @
			case targetRoles.Observer:
				// PRD §2.3 & §2.4: only Creator/Owner may @ an Observer to act -> auto-promotes to Participant!
				if !canInvite {
					return MessageView{}, newErr(http.StatusForbidden, CodeMentionNotAllowed, "only creator or owner can @ an observer to promote them to participant")
				}
				roleUpserts = append(roleUpserts, store.MemberUpsertOp{
					AccountID:      uid,
					Role:           model.CardRoleParticipant,
					RemoveObserver: true,
				})
				eventsBefore = append(eventsBefore, newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.observer_promoted", map[string]any{
					"target": targetAcc.DisplayName,
				}, now))
			default:
				// Not yet on card: only Creator/Owner may pull in an active project member as Participant!
				if !canInvite {
					return MessageView{}, newErr(http.StatusForbidden, CodeMentionNotAllowed, "only creator or owner can @ project members not yet on the card")
				}
				inProj, err := s.store.IsProjectMember(ctx, b.Task.ProjectID, uid)
				if err != nil {
					return MessageView{}, mapStoreErr(err, "not found", "conflict")
				}
				if !inProj {
					return MessageView{}, newErr(http.StatusUnprocessableEntity, CodeNotProjectMember, "mentioned user must be a member of the project")
				}
				roleUpserts = append(roleUpserts, store.MemberUpsertOp{
					AccountID: uid,
					Role:      model.CardRoleParticipant,
				})
				eventsBefore = append(eventsBefore, newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.member_added", map[string]any{
					"target": targetAcc.DisplayName,
					"role":   string(model.CardRoleParticipant),
				}, now))
			}

			mentions = append(mentions, model.MessageMention{
				AccountID:    uid,
				NameSnapshot: targetAcc.DisplayName,
			})
			inboxItems = append(inboxItems, model.InboxItem{
				ID:                    model.NewID(),
				TaskID:                taskID,
				MessageID:             msgID,
				RecipientID:           uid,
				ActionType:            model.InboxActionReply,
				RequesterID:           &senderID,
				RequesterNameSnapshot: p.Account.DisplayName,
				Status:                model.InboxStatusPending,
				CreatedAt:             now,
			})
			recipientIDs = append(recipientIDs, uid)
		}
	}

	senderID := p.Account.ID
	msg := model.SessionMessage{
		ID:                 msgID,
		TaskID:             taskID,
		Kind:               msgKind,
		ReplyMode:          replyMode,
		Content:            content,
		Links:              links,
		Mentions:           mentions,
		SenderID:           &senderID,
		SenderNameSnapshot: p.Account.DisplayName,
		SenderKindSnapshot: senderKindForAccount(p.Account),
		SenderRoleSnapshot: cardCtx.Roles.SenderRoleSnapshot(),
		CreatedAt:          now,
	}

	created, err := s.store.CreateSessionMessageAndInbox(ctx, taskID, roleUpserts, eventsBefore, msg, inboxItems, now)
	if err != nil {
		return MessageView{}, mapStoreErr(err, "task not found", "conflict")
	}

	// Reload bundle if members were promoted/added so SSE reaches newly added members too!
	if len(roleUpserts) > 0 {
		if refreshed, err := s.store.GetTaskBundle(ctx, taskID); err == nil {
			b = refreshed
		}
	}
	audience := s.taskAudience(ctx, b)
	s.publishEvents(audience, "session.message_created", map[string]any{
		"task_id":    taskID.String(),
		"message_id": created.ID.String(),
		"seq":        created.Seq,
	})
	s.enqueueWebhookEvent(ctx, audience, "session.message_created", map[string]any{
		"task_id":     taskID.String(),
		"message_id":  created.ID.String(),
		"seq":         created.Seq,
		"kind":        string(created.Kind),
		"sender_id":   p.Account.ID.String(),
		"sender_name": p.Account.DisplayName,
	})
	if len(roleUpserts) > 0 {
		s.publishEvents(audience, "task.updated", map[string]any{"task_id": taskID.String()})
		s.enqueueWebhookEvent(ctx, audience, "task.member_changed", map[string]any{
			"task_id": taskID.String(),
			"action":  "mention_invited",
		})
	}
	if len(recipientIDs) > 0 {
		s.publishEvents(recipientIDs, "inbox.changed", map[string]any{"task_id": taskID.String()})
		for _, it := range inboxItems {
			s.enqueueWebhookEvent(ctx, []uuid.UUID{it.RecipientID}, "inbox.item_created", map[string]any{
				"task_id":     taskID.String(),
				"item_id":     it.ID.String(),
				"message_id":  created.ID.String(),
				"action_type": string(it.ActionType),
				"requester":   p.Account.DisplayName,
			})
		}
	}

	return MessageView{
		Message:            created,
		RecallableBySender: computeRecallableBySender(created, false),
	}, nil
}

// RecallSessionMessage performs soft-recall (retaining original content in DB while hiding from API/UI).
func (s *Service) RecallSessionMessage(ctx context.Context, p Principal, messageID uuid.UUID) (MessageView, error) {
	msg, err := s.store.GetSessionMessage(ctx, messageID)
	if err != nil {
		return MessageView{}, mapStoreErr(err, "message not found", "conflict")
	}
	b, err := s.store.GetTaskBundle(ctx, msg.TaskID)
	if err != nil {
		return MessageView{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionRecallOwnMessage); err != nil {
		return MessageView{}, mapPolicyErr(err)
	}
	if msg.SenderID == nil || *msg.SenderID != p.Account.ID {
		return MessageView{}, newErr(http.StatusForbidden, CodeForbidden, "you can only recall your own messages")
	}
	switch msg.Kind {
	case model.MessageKindPlain, model.MessageKindArchivedLateReply, model.MessageKindQuestion, model.MessageKindHandoverRequest:
	default:
		return MessageView{}, newErr(http.StatusConflict, CodeRecallBlocked, "this message type cannot be recalled")
	}

	recalled, affectedRecipients, err := s.store.RecallSessionMessage(ctx, messageID, p.Account.ID, s.now())
	if err != nil {
		return MessageView{}, mapStoreErr(err, "message not found", "conflict")
	}

	audience := s.taskAudience(ctx, b)
	s.publishEvents(audience, "session.message_recalled", map[string]any{
		"task_id":    msg.TaskID.String(),
		"message_id": recalled.ID.String(),
	})
	s.enqueueWebhookEvent(ctx, audience, "session.message_recalled", map[string]any{
		"task_id":    msg.TaskID.String(),
		"message_id": recalled.ID.String(),
	})
	if len(affectedRecipients) > 0 {
		s.publishEvents(affectedRecipients, "inbox.changed", map[string]any{"task_id": msg.TaskID.String()})
	}
	return MessageView{Message: recalled, RecallableBySender: false}, nil
}

// ReplyInboxItem resolves a pending @ reply item with FOR UPDATE any-mode race handling & graceful draft downgrade.
func (s *Service) ReplyInboxItem(ctx context.Context, p Principal, itemID uuid.UUID, content string, rawLinks []string) (ReplyInboxItemResult, error) {
	content = strings.TrimSpace(content)
	if content == "" || len([]rune(content)) > 20000 {
		return ReplyInboxItemResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "content must be 1-20000 characters")
	}
	links, err := validateLinks(rawLinks)
	if err != nil {
		return ReplyInboxItemResult{}, err
	}

	item, err := s.store.GetInboxItem(ctx, itemID)
	if err != nil {
		return ReplyInboxItemResult{}, mapStoreErr(err, "inbox item not found", "conflict")
	}
	if item.RecipientID != p.Account.ID {
		return ReplyInboxItemResult{}, newErr(http.StatusNotFound, CodeNotFound, "inbox item not found")
	}
	if item.ActionType != model.InboxActionReply {
		return ReplyInboxItemResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "this inbox item does not accept a reply")
	}

	b, err := s.store.GetTaskBundle(ctx, item.TaskID)
	if err != nil {
		return ReplyInboxItemResult{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionSendPlainMessage); err != nil {
		return ReplyInboxItemResult{}, mapPolicyErr(err)
	}
	if b.Task.Status.IsTerminal() {
		return ReplyInboxItemResult{}, newErr(http.StatusConflict, CodeTaskTerminal, "task is already completed or cancelled")
	}
	if b.Task.Status == model.TaskStatusPaused {
		return ReplyInboxItemResult{}, newErr(http.StatusConflict, CodeTaskPaused, "task is paused")
	}

	parentMsg, err := s.store.GetSessionMessage(ctx, item.MessageID)
	if err != nil {
		return ReplyInboxItemResult{}, mapStoreErr(err, "parent message not found", "conflict")
	}

	now := s.now()
	senderID := p.Account.ID
	replyMsgID := model.NewID()
	var mentions []model.MessageMention
	var ackItem *model.InboxItem
	if parentMsg.SenderID != nil && *parentMsg.SenderID != p.Account.ID {
		reqID := *parentMsg.SenderID
		mentions = []model.MessageMention{{AccountID: reqID, NameSnapshot: parentMsg.SenderNameSnapshot}}
		ackItem = &model.InboxItem{
			ID:                    model.NewID(),
			TaskID:                item.TaskID,
			MessageID:             replyMsgID,
			RecipientID:           reqID,
			ActionType:            model.InboxActionAcknowledge,
			RequesterID:           &senderID,
			RequesterNameSnapshot: p.Account.DisplayName,
			Status:                model.InboxStatusPending,
			CreatedAt:             now,
		}
	}

	replyMsg := model.SessionMessage{
		ID:                 replyMsgID,
		TaskID:             item.TaskID,
		Kind:               model.MessageKindReply,
		ReplyMode:          model.ReplyModeNone,
		Content:            content,
		Links:              links,
		Mentions:           mentions,
		SenderID:           &senderID,
		SenderNameSnapshot: p.Account.DisplayName,
		SenderKindSnapshot: senderKindForAccount(p.Account),
		SenderRoleSnapshot: cardCtx.Roles.SenderRoleSnapshot(),
		CreatedAt:          now,
	}

	lateMsg := model.SessionMessage{
		ID:                 model.NewID(),
		TaskID:             item.TaskID,
		Kind:               model.MessageKindArchivedLateReply,
		ReplyMode:          model.ReplyModeNone,
		Content:            content,
		Links:              links,
		Mentions:           []model.MessageMention{},
		SenderID:           &senderID,
		SenderNameSnapshot: p.Account.DisplayName,
		SenderKindSnapshot: senderKindForAccount(p.Account),
		SenderRoleSnapshot: cardCtx.Roles.SenderRoleSnapshot(),
		CreatedAt:          now,
	}

	res, err := s.store.ReplyInboxItem(ctx, store.ReplyInboxParams{
		ItemID:      itemID,
		RecipientID: p.Account.ID,
		ReplyMsg:    replyMsg,
		LateMsg:     lateMsg,
		AckItem:     ackItem,
		Now:         now,
	})
	if err != nil {
		return ReplyInboxItemResult{}, mapStoreErr(err, "inbox item not found", "conflict")
	}

	audience := s.taskAudience(ctx, b)
	s.publishEvents(audience, "session.message_created", map[string]any{
		"task_id":    item.TaskID.String(),
		"message_id": res.Message.ID.String(),
		"seq":        res.Message.Seq,
	})
	s.enqueueWebhookEvent(ctx, audience, "session.message_created", map[string]any{
		"task_id":              item.TaskID.String(),
		"message_id":           res.Message.ID.String(),
		"seq":                  res.Message.Seq,
		"kind":                 string(res.Message.Kind),
		"sender_id":            p.Account.ID.String(),
		"sender_name":          p.Account.DisplayName,
		"downgraded_from_race": res.DowngradedFromRace,
	})

	if !res.DowngradedFromRace {
		inboxTargets := []uuid.UUID{p.Account.ID}
		if res.AckRecipientID != nil {
			inboxTargets = append(inboxTargets, *res.AckRecipientID)
			s.enqueueWebhookEvent(ctx, []uuid.UUID{*res.AckRecipientID}, "inbox.item_created", map[string]any{
				"task_id":     item.TaskID.String(),
				"message_id":  res.Message.ID.String(),
				"action_type": string(model.InboxActionAcknowledge),
				"requester":   p.Account.DisplayName,
			})
		}
		for _, sup := range res.Superseded {
			inboxTargets = append(inboxTargets, sup.RecipientID)
			s.publishEvents([]uuid.UUID{sup.RecipientID}, "session.item_superseded", map[string]any{
				"task_id":          item.TaskID.String(),
				"message_id":       res.ParentMessageID.String(),
				"item_id":          sup.ItemID.String(),
				"resolved_by_name": p.Account.DisplayName,
			})
		}
		s.publishEvents(inboxTargets, "inbox.changed", map[string]any{"task_id": item.TaskID.String()})
	}

	var resolvedBy *string
	if res.ResolvedByName != "" {
		w := res.ResolvedByName
		resolvedBy = &w
	}
	return ReplyInboxItemResult{
		Message: MessageView{
			Message:            res.Message,
			RecallableBySender: computeRecallableBySender(res.Message, false),
		},
		DowngradedFromRace: res.DowngradedFromRace,
		ResolvedByName:     resolvedBy,
	}, nil
}

// AcknowledgeInboxItem clears a one-way notice (assignment_notice, reply ack, review_reject) without triggering new @ items.
func (s *Service) AcknowledgeInboxItem(ctx context.Context, p Principal, itemID uuid.UUID) (store.InboxItemWithMessage, error) {
	item, err := s.store.GetInboxItem(ctx, itemID)
	if err != nil {
		return store.InboxItemWithMessage{}, mapStoreErr(err, "inbox item not found", "conflict")
	}
	if item.RecipientID != p.Account.ID {
		return store.InboxItemWithMessage{}, newErr(http.StatusNotFound, CodeNotFound, "inbox item not found")
	}
	if item.ActionType != model.InboxActionAcknowledge {
		return store.InboxItemWithMessage{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "this inbox item cannot be acknowledged")
	}
	updated, err := s.store.AcknowledgeInboxItem(ctx, itemID, p.Account.ID, s.now())
	if err != nil {
		return store.InboxItemWithMessage{}, mapStoreErr(err, "inbox item not found", "conflict")
	}
	msg, _ := s.store.GetSessionMessage(ctx, updated.MessageID)
	s.publishEvents([]uuid.UUID{p.Account.ID}, "inbox.changed", map[string]any{"task_id": updated.TaskID.String()})
	return store.InboxItemWithMessage{Item: updated, Message: msg}, nil
}

// --- Review Workflow (Request / Approve / Reject) ---

func (s *Service) RequestReview(ctx context.Context, p Principal, taskID uuid.UUID, deliverySummary string, rawLinks []string) (TaskDetailView, error) {
	_, _ = s.AutoStartDueTasks(ctx)
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionRequestReview); err != nil {
		return TaskDetailView{}, mapPolicyErr(err)
	}
	links, err := validateLinks(rawLinks)
	if err != nil {
		return TaskDetailView{}, err
	}
	res, err := statemachine.RequestReview(taskSnapshot(b.Task), deliverySummary)
	if err != nil {
		return TaskDetailView{}, mapStateMachineErr(err)
	}

	now := s.now()
	applicantID := p.Account.ID
	summary := strings.TrimSpace(deliverySummary)
	task := b.Task
	task.Status = res.Status
	task.LastReviewApplicantID = &applicantID
	task.LastReviewSummary = summary
	task.LastReviewLinks = links
	task.UpdatedAt = now

	revMsgID := model.NewID()
	msgs := []model.SessionMessage{
		newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.review_requested", map[string]any{}, now),
		{
			ID:                 revMsgID,
			TaskID:             taskID,
			Kind:               model.MessageKindReviewRequest,
			ReplyMode:          model.ReplyModeNone,
			Content:            summary,
			Links:              links,
			Mentions:           []model.MessageMention{{AccountID: task.CreatorID, NameSnapshot: b.CreatorName}},
			SenderID:           &applicantID,
			SenderNameSnapshot: p.Account.DisplayName,
			SenderKindSnapshot: senderKindForAccount(p.Account),
			SenderRoleSnapshot: cardCtx.Roles.SenderRoleSnapshot(),
			CreatedAt:          now,
		},
	}
	inboxItem := model.InboxItem{
		ID:                    model.NewID(),
		TaskID:                taskID,
		MessageID:             revMsgID,
		RecipientID:           task.CreatorID,
		ActionType:            model.InboxActionReview,
		RequesterID:           &applicantID,
		RequesterNameSnapshot: p.Account.DisplayName,
		Status:                model.InboxStatusPending,
		CreatedAt:             now,
	}

	createdMsg, err := s.store.RequestReviewTx(ctx, store.ReviewRequestParams{
		Task:      task,
		Messages:  msgs,
		InboxItem: inboxItem,
	})
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}

	updated, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	audience := s.taskAudience(ctx, updated)
	s.publishEvents(audience, "task.updated", map[string]any{"task_id": taskID.String()})
	s.publishEvents(audience, "session.message_created", map[string]any{
		"task_id":    taskID.String(),
		"message_id": createdMsg.ID.String(),
		"seq":        createdMsg.Seq,
	})
	s.publishEvents([]uuid.UUID{task.CreatorID}, "inbox.changed", map[string]any{"task_id": taskID.String()})
	s.enqueueWebhookEvent(ctx, audience, "task.status_changed", map[string]any{
		"task_id":     taskID.String(),
		"from_status": string(b.Task.Status),
		"to_status":   string(updated.Task.Status),
	})
	s.enqueueWebhookEvent(ctx, audience, "task.review_requested", map[string]any{
		"task_id":        taskID.String(),
		"applicant_id":   p.Account.ID.String(),
		"applicant_name": p.Account.DisplayName,
		"message_id":     createdMsg.ID.String(),
	})
	s.enqueueWebhookEvent(ctx, []uuid.UUID{task.CreatorID}, "inbox.item_created", map[string]any{
		"task_id":     taskID.String(),
		"item_id":     inboxItem.ID.String(),
		"message_id":  createdMsg.ID.String(),
		"action_type": string(model.InboxActionReview),
		"requester":   p.Account.DisplayName,
	})
	return s.buildTaskDetail(p.Account, updated, now)
}

func (s *Service) ApproveReviewByTask(ctx context.Context, p Principal, taskID uuid.UUID, comment string) (TaskDetailView, error) {
	return s.approveReview(ctx, p, taskID, nil, comment)
}

func (s *Service) ApproveReviewByItem(ctx context.Context, p Principal, itemID uuid.UUID, comment string) (TaskDetailView, error) {
	item, err := s.store.GetInboxItem(ctx, itemID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "inbox item not found", "conflict")
	}
	if item.RecipientID != p.Account.ID {
		return TaskDetailView{}, newErr(http.StatusNotFound, CodeNotFound, "inbox item not found")
	}
	if item.ActionType != model.InboxActionReview {
		return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "inbox item is not a review request")
	}
	return s.approveReview(ctx, p, item.TaskID, &itemID, comment)
}

func (s *Service) approveReview(ctx context.Context, p Principal, taskID uuid.UUID, itemID *uuid.UUID, comment string) (TaskDetailView, error) {
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionApproveOrRejectReview); err != nil {
		return TaskDetailView{}, mapPolicyErr(err)
	}
	res, err := statemachine.ApproveReview(taskSnapshot(b.Task))
	if err != nil {
		return TaskDetailView{}, mapStateMachineErr(err)
	}

	now := s.now()
	task := b.Task
	task.Status = res.Status
	task.CompletedAt = &now
	task.UpdatedAt = now

	cleanComment := strings.TrimSpace(comment)
	ev := newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.review_approved", map[string]any{
		"comment": cleanComment,
	}, now)

	_, appended, err := s.store.ResolveReviewTx(ctx, store.ReviewResolveParams{
		Task:                     task,
		InboxItemID:              itemID,
		Approve:                  true,
		ExpirePendingInboxReason: res.ExpireReason,
		Messages:                 []model.SessionMessage{ev},
		Now:                      now,
	})
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}

	updated, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	audience := s.taskAudience(ctx, updated)
	s.publishEvents(audience, "task.updated", map[string]any{"task_id": taskID.String()})
	if len(appended) > 0 {
		last := appended[len(appended)-1]
		s.publishEvents(audience, "session.message_created", map[string]any{
			"task_id":    taskID.String(),
			"message_id": last.ID.String(),
			"seq":        last.Seq,
		})
	}
	s.publishEvents(audience, "inbox.changed", map[string]any{"task_id": taskID.String()})
	s.enqueueWebhookEvent(ctx, audience, "task.status_changed", map[string]any{
		"task_id":     taskID.String(),
		"from_status": string(b.Task.Status),
		"to_status":   string(updated.Task.Status),
	})
	return s.buildTaskDetail(p.Account, updated, now)
}

func (s *Service) RejectReviewByTask(ctx context.Context, p Principal, taskID uuid.UUID, reason string) (TaskDetailView, error) {
	return s.rejectReview(ctx, p, taskID, nil, reason)
}

func (s *Service) RejectReviewByItem(ctx context.Context, p Principal, itemID uuid.UUID, reason string) (TaskDetailView, error) {
	item, err := s.store.GetInboxItem(ctx, itemID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "inbox item not found", "conflict")
	}
	if item.RecipientID != p.Account.ID {
		return TaskDetailView{}, newErr(http.StatusNotFound, CodeNotFound, "inbox item not found")
	}
	if item.ActionType != model.InboxActionReview {
		return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "inbox item is not a review request")
	}
	return s.rejectReview(ctx, p, item.TaskID, &itemID, reason)
}

func (s *Service) rejectReview(ctx context.Context, p Principal, taskID uuid.UUID, itemID *uuid.UUID, reason string) (TaskDetailView, error) {
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionApproveOrRejectReview); err != nil {
		return TaskDetailView{}, mapPolicyErr(err)
	}
	res, err := statemachine.RejectReview(taskSnapshot(b.Task), reason)
	if err != nil {
		return TaskDetailView{}, mapStateMachineErr(err)
	}

	now := s.now()
	cleanReason := strings.TrimSpace(reason)
	task := b.Task
	task.Status = res.Status
	task.UpdatedAt = now

	// Applicant to notify (fallback to Owner if applicant not set)
	applicantID := task.OwnerID
	applicantName := b.OwnerName
	if task.LastReviewApplicantID != nil {
		applicantID = *task.LastReviewApplicantID
		if acc, err := s.store.GetAccountByID(ctx, applicantID); err == nil {
			applicantName = acc.DisplayName
		}
	}

	senderID := p.Account.ID
	rejMsgID := model.NewID()
	msgs := []model.SessionMessage{
		newSystemEvent(taskID, &p.Account, cardCtx.Roles, "task.review_rejected", map[string]any{
			"reason": cleanReason,
		}, now),
		{
			ID:                 rejMsgID,
			TaskID:             taskID,
			Kind:               model.MessageKindReviewReject,
			ReplyMode:          model.ReplyModeNone,
			Content:            cleanReason,
			Links:              []string{},
			Mentions:           []model.MessageMention{{AccountID: applicantID, NameSnapshot: applicantName}},
			SenderID:           &senderID,
			SenderNameSnapshot: p.Account.DisplayName,
			SenderKindSnapshot: senderKindForAccount(p.Account),
			SenderRoleSnapshot: cardCtx.Roles.SenderRoleSnapshot(),
			CreatedAt:          now,
		},
	}

	var newInbox []model.InboxItem
	if applicantID != p.Account.ID {
		newInbox = append(newInbox, model.InboxItem{
			ID:                    model.NewID(),
			TaskID:                taskID,
			MessageID:             rejMsgID,
			RecipientID:           applicantID,
			ActionType:            model.InboxActionAcknowledge,
			RequesterID:           &senderID,
			RequesterNameSnapshot: p.Account.DisplayName,
			Status:                model.InboxStatusPending,
			CreatedAt:             now,
		})
	}

	_, appended, err := s.store.ResolveReviewTx(ctx, store.ReviewResolveParams{
		Task:          task,
		InboxItemID:   itemID,
		Approve:       false,
		Messages:      msgs,
		NewInboxItems: newInbox,
		Now:           now,
	})
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}

	updated, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	audience := s.taskAudience(ctx, updated)
	s.publishEvents(audience, "task.updated", map[string]any{"task_id": taskID.String()})
	if len(appended) > 0 {
		last := appended[len(appended)-1]
		s.publishEvents(audience, "session.message_created", map[string]any{
			"task_id":    taskID.String(),
			"message_id": last.ID.String(),
			"seq":        last.Seq,
		})
	}
	s.publishEvents([]uuid.UUID{p.Account.ID, applicantID}, "inbox.changed", map[string]any{"task_id": taskID.String()})
	s.enqueueWebhookEvent(ctx, audience, "task.status_changed", map[string]any{
		"task_id":     taskID.String(),
		"from_status": string(b.Task.Status),
		"to_status":   string(updated.Task.Status),
	})
	s.enqueueWebhookEvent(ctx, audience, "task.review_rejected", map[string]any{
		"task_id":       taskID.String(),
		"reviewer_id":   p.Account.ID.String(),
		"reviewer_name": p.Account.DisplayName,
		"reason":        cleanReason,
	})
	if len(newInbox) > 0 {
		s.enqueueWebhookEvent(ctx, []uuid.UUID{applicantID}, "inbox.item_created", map[string]any{
			"task_id":     taskID.String(),
			"item_id":     newInbox[0].ID.String(),
			"message_id":  rejMsgID.String(),
			"action_type": string(model.InboxActionAcknowledge),
			"requester":   p.Account.DisplayName,
		})
	}
	return s.buildTaskDetail(p.Account, updated, now)
}

// --- Owner Handover Workflow ---

func (s *Service) RequestHandover(ctx context.Context, p Principal, taskID, targetAccountID uuid.UUID, note string) (TaskDetailView, error) {
	_, _ = s.AutoStartDueTasks(ctx)
	b, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	cardCtx := s.cardContextFor(p.Account, b, nil)
	if err := s.policy.AuthorizeCardAction(cardCtx, policy.ActionRequestOwnerHandover); err != nil {
		return TaskDetailView{}, mapPolicyErr(err)
	}
	if b.Task.Status.IsTerminal() {
		return TaskDetailView{}, newErr(http.StatusConflict, CodeTaskTerminal, "cannot hand over a completed or cancelled task")
	}
	if b.Task.Status == model.TaskStatusPaused {
		return TaskDetailView{}, newErr(http.StatusConflict, CodeTaskPaused, "cannot hand over a paused task")
	}

	// PRD §4.2 #6: handover target MUST be an existing active Participant on this card!
	targetRoles := viewerCardRoles(b.Members, targetAccountID)
	if !targetRoles.Participant || targetRoles.Owner {
		return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "handover target must be an existing participant on this task")
	}
	targetAcc, err := s.store.GetAccountByID(ctx, targetAccountID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "target account not found", "conflict")
	}
	if !targetAcc.IsActive() {
		return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "handover target account must be active")
	}

	now := s.now()
	senderID := p.Account.ID
	msgID := model.NewID()
	msg := model.SessionMessage{
		ID:                 msgID,
		TaskID:             taskID,
		Kind:               model.MessageKindHandoverRequest,
		ReplyMode:          model.ReplyModeNone,
		Content:            strings.TrimSpace(note),
		Links:              []string{},
		Mentions:           []model.MessageMention{{AccountID: targetAcc.ID, NameSnapshot: targetAcc.DisplayName}},
		SenderID:           &senderID,
		SenderNameSnapshot: p.Account.DisplayName,
		SenderKindSnapshot: senderKindForAccount(p.Account),
		SenderRoleSnapshot: cardCtx.Roles.SenderRoleSnapshot(),
		CreatedAt:          now,
	}
	inboxItem := model.InboxItem{
		ID:                    model.NewID(),
		TaskID:                taskID,
		MessageID:             msgID,
		RecipientID:           targetAcc.ID,
		ActionType:            model.InboxActionAcceptHandover,
		RequesterID:           &senderID,
		RequesterNameSnapshot: p.Account.DisplayName,
		Status:                model.InboxStatusPending,
		CreatedAt:             now,
	}

	createdMsg, err := s.store.CreateHandoverRequestTx(ctx, taskID, msg, inboxItem, now)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}

	updated, err := s.store.GetTaskBundle(ctx, taskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	audience := s.taskAudience(ctx, updated)
	s.publishEvents(audience, "session.message_created", map[string]any{
		"task_id":    taskID.String(),
		"message_id": createdMsg.ID.String(),
		"seq":        createdMsg.Seq,
	})
	s.publishEvents([]uuid.UUID{targetAcc.ID}, "inbox.changed", map[string]any{"task_id": taskID.String()})
	s.enqueueWebhookEvent(ctx, audience, "task.handover_requested", map[string]any{
		"task_id":           taskID.String(),
		"from_owner_id":     p.Account.ID.String(),
		"target_account_id": targetAcc.ID.String(),
		"message_id":        createdMsg.ID.String(),
	})
	s.enqueueWebhookEvent(ctx, []uuid.UUID{targetAcc.ID}, "inbox.item_created", map[string]any{
		"task_id":     taskID.String(),
		"item_id":     inboxItem.ID.String(),
		"message_id":  createdMsg.ID.String(),
		"action_type": string(model.InboxActionAcceptHandover),
		"requester":   p.Account.DisplayName,
	})
	return s.buildTaskDetail(p.Account, updated, now)
}

func (s *Service) AcceptHandoverByItem(ctx context.Context, p Principal, itemID uuid.UUID) (TaskDetailView, error) {
	return s.resolveHandover(ctx, p, itemID, true, "")
}

func (s *Service) RejectHandoverByItem(ctx context.Context, p Principal, itemID uuid.UUID, reason string) (TaskDetailView, error) {
	return s.resolveHandover(ctx, p, itemID, false, reason)
}

func (s *Service) resolveHandover(ctx context.Context, p Principal, itemID uuid.UUID, accept bool, reason string) (TaskDetailView, error) {
	item, err := s.store.GetInboxItem(ctx, itemID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "inbox item not found", "conflict")
	}
	if item.RecipientID != p.Account.ID {
		return TaskDetailView{}, newErr(http.StatusNotFound, CodeNotFound, "inbox item not found")
	}
	if item.ActionType != model.InboxActionAcceptHandover {
		return TaskDetailView{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "inbox item is not a handover request")
	}

	b, err := s.store.GetTaskBundle(ctx, item.TaskID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	if b.Task.Status.IsTerminal() {
		return TaskDetailView{}, newErr(http.StatusConflict, CodeTaskTerminal, "task is already completed or cancelled")
	}
	if b.Task.Status == model.TaskStatusPaused {
		return TaskDetailView{}, newErr(http.StatusConflict, CodeTaskPaused, "task is paused")
	}

	targetRoles := viewerCardRoles(b.Members, p.Account.ID)
	now := s.now()
	var ev model.SessionMessage
	if accept {
		ev = newSystemEvent(b.Task.ID, &p.Account, targetRoles, "task.owner_changed", map[string]any{
			"target": p.Account.DisplayName,
			"from":   b.OwnerName,
		}, now)
	} else {
		ev = newSystemEvent(b.Task.ID, &p.Account, targetRoles, "task.handover_rejected", map[string]any{
			"target": p.Account.DisplayName,
			"reason": strings.TrimSpace(reason),
		}, now)
	}

	_, evMsg, err := s.store.ResolveHandoverTx(ctx, store.HandoverResolveParams{
		ItemID:            itemID,
		TaskID:            b.Task.ID,
		TargetID:          p.Account.ID,
		Accept:            accept,
		OldOwnerID:        b.Task.OwnerID,
		OldOwnerIsCreator: b.Task.OwnerID == b.Task.CreatorID,
		EventMsg:          ev,
		Now:               now,
	})
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "inbox item not found", "conflict")
	}

	updated, err := s.store.GetTaskBundle(ctx, b.Task.ID)
	if err != nil {
		return TaskDetailView{}, mapStoreErr(err, "task not found", "conflict")
	}
	audience := s.taskAudience(ctx, updated)
	s.publishEvents(audience, "task.updated", map[string]any{"task_id": b.Task.ID.String()})
	s.publishEvents(audience, "session.message_created", map[string]any{
		"task_id":    b.Task.ID.String(),
		"message_id": evMsg.ID.String(),
		"seq":        evMsg.Seq,
	})
	s.publishEvents([]uuid.UUID{p.Account.ID, b.Task.OwnerID}, "inbox.changed", map[string]any{"task_id": b.Task.ID.String()})
	if accept {
		s.enqueueWebhookEvent(ctx, audience, "task.member_changed", map[string]any{
			"task_id":       b.Task.ID.String(),
			"action":        "owner_changed",
			"from_owner_id": b.Task.OwnerID.String(),
			"to_owner_id":   p.Account.ID.String(),
		})
	}
	return s.buildTaskDetail(p.Account, updated, now)
}

// --- Inbox Aggregation & Dual Sort ---

func (s *Service) ListInbox(ctx context.Context, p Principal, sortMode string, teamID, projectID *uuid.UUID) (InboxResult, error) {
	sm := strings.TrimSpace(sortMode)
	switch sm {
	case "", "ddl", "due_asc_priority_desc":
		sm = "ddl"
	case "priority", "priority_desc_due_asc":
		sm = "priority"
	default:
		return InboxResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "sort must be ddl or priority")
	}

	_, _ = s.AutoStartDueTasks(ctx)

	pending, err := s.store.ListPendingInboxForAccount(ctx, p.Account.ID)
	if err != nil {
		return InboxResult{}, mapStoreErr(err, "not found", "conflict")
	}

	grouped := make(map[uuid.UUID][]store.InboxItemWithMessage)
	taskOrder := make([]uuid.UUID, 0)
	for _, it := range pending {
		if _, ok := grouped[it.Item.TaskID]; !ok {
			taskOrder = append(taskOrder, it.Item.TaskID)
		}
		grouped[it.Item.TaskID] = append(grouped[it.Item.TaskID], it)
	}

	now := s.now()
	sessions := make([]InboxSessionView, 0, len(taskOrder))
	totalPending := 0

	for _, tid := range taskOrder {
		b, err := s.store.GetTaskBundle(ctx, tid)
		if err != nil {
			continue
		}
		if teamID != nil && b.Team.ID != *teamID {
			continue
		}
		if projectID != nil && b.Project.ID != *projectID {
			continue
		}
		summary, _, err := s.buildTaskSummary(p.Account, b, now)
		if err != nil {
			continue
		}
		items := grouped[tid]
		sort.Slice(items, func(i, j int) bool { return items[i].Item.CreatedAt.Before(items[j].Item.CreatedAt) })

		seenWait := make(map[string]struct{}, len(items))
		waitingOn := make([]string, 0, len(items))
		for _, it := range items {
			name := it.Item.RequesterNameSnapshot
			if name != "" {
				if _, dup := seenWait[name]; !dup {
					seenWait[name] = struct{}{}
					waitingOn = append(waitingOn, name)
				}
			}
		}

		sessions = append(sessions, InboxSessionView{
			Task:              summary,
			PendingCount:      len(items),
			EarliestPendingAt: items[0].Item.CreatedAt,
			WaitingOn:         waitingOn,
			Items:             items,
		})
		totalPending += len(items)
	}

	sort.Slice(sessions, func(i, j int) bool {
		di, dj := sessions[i].Task.Bundle.Task.PlannedDueDate, sessions[j].Task.Bundle.Task.PlannedDueDate
		pi, pj := priorityRank(sessions[i].Task.Bundle.Task.Priority), priorityRank(sessions[j].Task.Bundle.Task.Priority)
		if sm == "priority" {
			if pi != pj {
				return pi < pj
			}
			if !di.Equal(dj) {
				return di.Before(dj)
			}
		} else {
			if !di.Equal(dj) {
				return di.Before(dj)
			}
			if pi != pj {
				return pi < pj
			}
		}
		return sessions[i].EarliestPendingAt.Before(sessions[j].EarliestPendingAt)
	})

	return InboxResult{
		Sessions:     sessions,
		TotalPending: totalPending,
	}, nil
}
