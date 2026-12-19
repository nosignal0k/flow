package service

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/webhook"
)

type CreateWebhookInput struct {
	AccountID *uuid.UUID
	URL       string
	Events    []string
	Enabled   *bool
}

type UpdateWebhookInput struct {
	URL          *string
	Events       []string // nil = unchanged
	Enabled      *bool
	RotateSecret bool
}

type WebhookMutationResult struct {
	Webhook         model.Webhook
	PlaintextSecret *string // Non-nil ONLY on creation or when RotateSecret == true
}

func (s *Service) canManageAccountWebhooks(ctx context.Context, actor model.Account, targetAccountID uuid.UUID) error {
	if !actor.IsActive() {
		return newErr(http.StatusUnauthorized, CodeUnauthorized, "account is disabled")
	}
	if actor.IsGlobalAdmin || actor.ID == targetAccountID {
		return nil
	}
	target, err := s.store.GetAccountByID(ctx, targetAccountID)
	if err != nil {
		return mapStoreErr(err, "target account not found", "conflict")
	}
	if target.Kind == model.AccountKindAgent && target.AgentOwnerID != nil && *target.AgentOwnerID == actor.ID {
		return nil
	}
	return newErr(http.StatusForbidden, CodeForbidden, "you can only manage webhooks for yourself or Agents you own")
}

func validateWebhookEvents(events []string) ([]string, error) {
	if len(events) == 0 {
		return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "at least one webhook event subscription is required")
	}
	seen := make(map[string]struct{}, len(events))
	out := make([]string, 0, len(events))
	for _, raw := range events {
		ev := strings.TrimSpace(raw)
		if !model.IsSupportedWebhookEvent(ev) {
			return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "unsupported webhook event: "+ev)
		}
		if _, dup := seen[ev]; dup {
			continue
		}
		seen[ev] = struct{}{}
		out = append(out, ev)
	}
	return out, nil
}

// ListWebhooks returns webhooks manageable by the caller (self + owned Agents; Global Admin sees all).
func (s *Service) ListWebhooks(ctx context.Context, p Principal, accountIDFilter *uuid.UUID) ([]model.Webhook, error) {
	if !p.Account.IsActive() {
		return nil, newErr(http.StatusUnauthorized, CodeUnauthorized, "account is disabled")
	}
	if accountIDFilter != nil {
		if err := s.canManageAccountWebhooks(ctx, p.Account, *accountIDFilter); err != nil {
			return nil, err
		}
		return s.store.ListWebhooks(ctx, []uuid.UUID{*accountIDFilter}, false)
	}
	if p.Account.IsGlobalAdmin {
		return s.store.ListWebhooks(ctx, nil, true)
	}

	// Self + owned Agents
	ids := []uuid.UUID{p.Account.ID}
	ownerID := p.Account.ID
	if agents, err := s.store.ListAgents(ctx, &ownerID, p.Account.ID, false); err == nil {
		for _, a := range agents {
			ids = append(ids, a.Account.ID)
		}
	}
	return s.store.ListWebhooks(ctx, ids, false)
}

// CreateWebhook creates a new webhook subscription and returns its plaintext signing secret ONCE.
func (s *Service) CreateWebhook(ctx context.Context, p Principal, in CreateWebhookInput, meta RequestMeta) (WebhookMutationResult, error) {
	targetID := p.Account.ID
	if in.AccountID != nil {
		targetID = *in.AccountID
	}
	if err := s.canManageAccountWebhooks(ctx, p.Account, targetID); err != nil {
		return WebhookMutationResult{}, err
	}
	targetAcc, err := s.store.GetAccountByID(ctx, targetID)
	if err != nil {
		return WebhookMutationResult{}, mapStoreErr(err, "target account not found", "conflict")
	}
	if !targetAcc.IsActive() {
		return WebhookMutationResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "target account must be active")
	}

	parsedURL, err := webhook.ValidateURL(in.URL, s.cfg.WebhookAllowPrivate)
	if err != nil {
		return WebhookMutationResult{}, newErr(http.StatusUnprocessableEntity, CodeWebhookURLBlocked, err.Error())
	}
	events, err := validateWebhookEvents(in.Events)
	if err != nil {
		return WebhookMutationResult{}, err
	}

	secret, err := webhook.GenerateSecret()
	if err != nil {
		return WebhookMutationResult{}, newErr(http.StatusInternalServerError, CodeInternalError, "generate webhook secret failed")
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}

	wh := model.Webhook{
		ID:        model.NewID(),
		AccountID: targetID,
		URL:       parsedURL.String(),
		Secret:    secret,
		Events:    events,
		Enabled:   enabled,
		CreatedBy: p.Account.ID,
		CreatedAt: s.now(),
	}
	created, err := s.store.CreateWebhook(ctx, wh)
	if err != nil {
		return WebhookMutationResult{}, mapStoreErr(err, "account not found", "webhook conflict")
	}

	s.audit(ctx, &p.Account.ID, "webhook.created", "webhook", created.ID.String(), meta, map[string]any{
		"account_id": targetID.String(),
		"url":        created.URL,
		"events":     created.Events,
	})
	plain := secret
	return WebhookMutationResult{Webhook: created, PlaintextSecret: &plain}, nil
}

// UpdateWebhook updates URL, subscribed events, enabled toggle, and/or rotates the signing secret.
func (s *Service) UpdateWebhook(ctx context.Context, p Principal, webhookID uuid.UUID, in UpdateWebhookInput, meta RequestMeta) (WebhookMutationResult, error) {
	existing, err := s.store.GetWebhook(ctx, webhookID)
	if err != nil {
		return WebhookMutationResult{}, mapStoreErr(err, "webhook not found", "conflict")
	}
	if err := s.canManageAccountWebhooks(ctx, p.Account, existing.AccountID); err != nil {
		return WebhookMutationResult{}, err
	}

	var urlPtr *string
	if in.URL != nil {
		parsedURL, err := webhook.ValidateURL(*in.URL, s.cfg.WebhookAllowPrivate)
		if err != nil {
			return WebhookMutationResult{}, newErr(http.StatusUnprocessableEntity, CodeWebhookURLBlocked, err.Error())
		}
		u := parsedURL.String()
		urlPtr = &u
	}

	var events []string
	if in.Events != nil {
		validated, err := validateWebhookEvents(in.Events)
		if err != nil {
			return WebhookMutationResult{}, err
		}
		events = validated
	}

	var newSecretPtr *string
	if in.RotateSecret {
		sec, err := webhook.GenerateSecret()
		if err != nil {
			return WebhookMutationResult{}, newErr(http.StatusInternalServerError, CodeInternalError, "generate webhook secret failed")
		}
		newSecretPtr = &sec
	}

	updated, err := s.store.UpdateWebhook(ctx, webhookID, urlPtr, events, in.Enabled, newSecretPtr)
	if err != nil {
		return WebhookMutationResult{}, mapStoreErr(err, "webhook not found", "conflict")
	}

	s.audit(ctx, &p.Account.ID, "webhook.updated", "webhook", webhookID.String(), meta, map[string]any{
		"rotated_secret": in.RotateSecret,
		"enabled":        updated.Enabled,
	})
	return WebhookMutationResult{Webhook: updated, PlaintextSecret: newSecretPtr}, nil
}

// DeleteWebhook deletes a webhook and its delivery log cascade.
func (s *Service) DeleteWebhook(ctx context.Context, p Principal, webhookID uuid.UUID, meta RequestMeta) error {
	existing, err := s.store.GetWebhook(ctx, webhookID)
	if err != nil {
		return mapStoreErr(err, "webhook not found", "conflict")
	}
	if err := s.canManageAccountWebhooks(ctx, p.Account, existing.AccountID); err != nil {
		return err
	}
	if err := s.store.DeleteWebhook(ctx, webhookID); err != nil {
		return mapStoreErr(err, "webhook not found", "conflict")
	}
	s.audit(ctx, &p.Account.ID, "webhook.deleted", "webhook", webhookID.String(), meta, map[string]any{
		"account_id": existing.AccountID.String(),
	})
	return nil
}

// TestWebhook enqueues a synthetic `webhook.test` delivery into the Outbox and wakes the delivery worker.
func (s *Service) TestWebhook(ctx context.Context, p Principal, webhookID uuid.UUID, meta RequestMeta) (model.WebhookDelivery, error) {
	existing, err := s.store.GetWebhook(ctx, webhookID)
	if err != nil {
		return model.WebhookDelivery{}, mapStoreErr(err, "webhook not found", "conflict")
	}
	if err := s.canManageAccountWebhooks(ctx, p.Account, existing.AccountID); err != nil {
		return model.WebhookDelivery{}, err
	}
	targetAcc, err := s.store.GetAccountByID(ctx, existing.AccountID)
	if err != nil {
		return model.WebhookDelivery{}, mapStoreErr(err, "target account not found", "conflict")
	}
	if !targetAcc.IsActive() {
		return model.WebhookDelivery{}, newErr(http.StatusConflict, CodeConflict, "cannot test webhook for disabled account")
	}
	now := s.now()
	payload, _ := json.Marshal(map[string]any{
		"event":      "webhook.test",
		"webhook_id": existing.ID.String(),
		"account_id": existing.AccountID.String(),
		"timestamp":  now.UTC().Format(time.RFC3339),
		"message":    "Test webhook delivery from flow",
	})
	deliv, err := s.store.EnqueueSingleWebhookDelivery(ctx, webhookID, "webhook.test", payload, now)
	if err != nil {
		return model.WebhookDelivery{}, mapStoreErr(err, "webhook not found", "conflict")
	}
	if s.webhookWaker != nil {
		s.webhookWaker.Wake()
	}
	s.audit(ctx, &p.Account.ID, "webhook.tested", "webhook", webhookID.String(), meta, map[string]any{
		"delivery_id": deliv.ID.String(),
	})
	return deliv, nil
}

// ListWebhookDeliveries returns recent outbox delivery attempts for a webhook.
func (s *Service) ListWebhookDeliveries(ctx context.Context, p Principal, webhookID uuid.UUID, limit int) ([]model.WebhookDelivery, error) {
	existing, err := s.store.GetWebhook(ctx, webhookID)
	if err != nil {
		return nil, mapStoreErr(err, "webhook not found", "conflict")
	}
	if err := s.canManageAccountWebhooks(ctx, p.Account, existing.AccountID); err != nil {
		return nil, err
	}
	return s.store.ListWebhookDeliveries(ctx, webhookID, limit)
}
