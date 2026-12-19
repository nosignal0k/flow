package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/webhook"
)

type WebhookDTO struct {
	ID                 string   `json:"id"`
	AccountID          string   `json:"account_id"`
	AccountUsername    string   `json:"account_username"`
	AccountDisplayName string   `json:"account_display_name"`
	AccountKind        string   `json:"account_kind"`
	URL                string   `json:"url"`
	SecretMasked       string   `json:"secret_masked"`
	Events             []string `json:"events"`
	Enabled            bool     `json:"enabled"`
	CreatedBy          string   `json:"created_by"`
	CreatedAt          string   `json:"created_at"`
}

func toWebhookDTO(wh model.Webhook) WebhookDTO {
	events := wh.Events
	if events == nil {
		events = []string{}
	}
	return WebhookDTO{
		ID:                 wh.ID.String(),
		AccountID:          wh.AccountID.String(),
		AccountUsername:    wh.AccountUsername,
		AccountDisplayName: wh.AccountDisplayName,
		AccountKind:        string(wh.AccountKind),
		URL:                wh.URL,
		SecretMasked:       webhook.MaskSecret(wh.Secret),
		Events:             events,
		Enabled:            wh.Enabled,
		CreatedBy:          wh.CreatedBy.String(),
		CreatedAt:          wh.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type WebhookDeliveryDTO struct {
	ID             string         `json:"id"`
	WebhookID      string         `json:"webhook_id"`
	EventType      string         `json:"event_type"`
	Payload        map[string]any `json:"payload"`
	Status         string         `json:"status"`
	AttemptCount   int            `json:"attempt_count"`
	NextRetryAt    string         `json:"next_retry_at"`
	LastHTTPStatus *int           `json:"last_http_status"`
	LastError      *string        `json:"last_error"`
	DeliveredAt    *string        `json:"delivered_at"`
	CreatedAt      string         `json:"created_at"`
}

func toWebhookDeliveryDTO(d model.WebhookDelivery) WebhookDeliveryDTO {
	var payload map[string]any
	if len(d.Payload) > 0 {
		_ = json.Unmarshal(d.Payload, &payload)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	var deliveredAt *string
	if d.DeliveredAt != nil {
		s := d.DeliveredAt.UTC().Format(time.RFC3339)
		deliveredAt = &s
	}
	return WebhookDeliveryDTO{
		ID:             d.ID.String(),
		WebhookID:      d.WebhookID.String(),
		EventType:      d.EventType,
		Payload:        payload,
		Status:         string(d.Status),
		AttemptCount:   d.AttemptCount,
		NextRetryAt:    d.NextRetryAt.UTC().Format(time.RFC3339),
		LastHTTPStatus: d.LastHTTPStatus,
		LastError:      d.LastError,
		DeliveredAt:    deliveredAt,
		CreatedAt:      d.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type ListWebhooksRequest struct {
	AccountID string `query:"account_id"`
}

type ListWebhooksResponse struct {
	Body struct {
		Webhooks        []WebhookDTO `json:"webhooks"`
		SupportedEvents []string     `json:"supported_events"`
	}
}

type CreateWebhookRequest struct {
	Body struct {
		AccountID *string  `json:"account_id,omitempty"`
		URL       string   `json:"url" minLength:"1" maxLength:"2048"`
		Events    []string `json:"events" minItems:"1"`
		Enabled   *bool    `json:"enabled,omitempty"`
	}
}

type CreateWebhookResponse struct {
	Body struct {
		Webhook WebhookDTO `json:"webhook"`
		Secret  string     `json:"secret"`
	}
}

type UpdateWebhookRequest struct {
	ID   string `path:"id"`
	Body struct {
		URL          *string  `json:"url,omitempty" maxLength:"2048"`
		Events       []string `json:"events,omitempty"`
		Enabled      *bool    `json:"enabled,omitempty"`
		RotateSecret bool     `json:"rotate_secret,omitempty"`
	}
}

type UpdateWebhookResponse struct {
	Body struct {
		Webhook WebhookDTO `json:"webhook"`
		Secret  *string    `json:"secret,omitempty"`
	}
}

type WebhookIDRequest struct {
	ID string `path:"id"`
}

type TestWebhookResponse struct {
	Body struct {
		Delivery WebhookDeliveryDTO `json:"delivery"`
	}
}

type ListWebhookDeliveriesRequest struct {
	ID    string `path:"id"`
	Limit int    `query:"limit"`
}

type ListWebhookDeliveriesResponse struct {
	Body struct {
		Deliveries []WebhookDeliveryDTO `json:"deliveries"`
	}
}

func (s *Server) registerWebhookRoutes() {
	huma.Register(s.api, huma.Operation{
		OperationID: "list-webhooks",
		Method:      http.MethodGet,
		Path:        "/api/v1/webhooks",
		Summary:     "List webhooks for the caller and owned Agents (or all webhooks for Global Admin)",
		Tags:        []string{"Webhooks"},
	}, func(ctx context.Context, in *ListWebhooksRequest) (*ListWebhooksResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		var accountIDFilter *uuid.UUID
		if strings.TrimSpace(in.AccountID) != "" {
			id, err := parseUUIDParam(in.AccountID, "account_id")
			if err != nil {
				return nil, err
			}
			accountIDFilter = &id
		}
		list, err := s.svc.ListWebhooks(ctx, p, accountIDFilter)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListWebhooksResponse{}
		resp.Body.Webhooks = make([]WebhookDTO, 0, len(list))
		for _, wh := range list {
			resp.Body.Webhooks = append(resp.Body.Webhooks, toWebhookDTO(wh))
		}
		supported := make([]string, len(model.SupportedWebhookEvents))
		copy(supported, model.SupportedWebhookEvents)
		resp.Body.SupportedEvents = supported
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "create-webhook",
		Method:        http.MethodPost,
		Path:          "/api/v1/webhooks",
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a webhook subscription (returns plaintext HMAC signing secret once)",
		Tags:          []string{"Webhooks"},
	}, func(ctx context.Context, in *CreateWebhookRequest) (*CreateWebhookResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		var accountID *uuid.UUID
		if in.Body.AccountID != nil && strings.TrimSpace(*in.Body.AccountID) != "" {
			id, err := parseUUIDParam(*in.Body.AccountID, "account_id")
			if err != nil {
				return nil, err
			}
			accountID = &id
		}
		res, err := s.svc.CreateWebhook(ctx, p, service.CreateWebhookInput{
			AccountID: accountID,
			URL:       in.Body.URL,
			Events:    in.Body.Events,
			Enabled:   in.Body.Enabled,
		}, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &CreateWebhookResponse{}
		resp.Body.Webhook = toWebhookDTO(res.Webhook)
		if res.PlaintextSecret != nil {
			resp.Body.Secret = *res.PlaintextSecret
		}
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "update-webhook",
		Method:      http.MethodPatch,
		Path:        "/api/v1/webhooks/{id}",
		Summary:     "Update webhook URL, subscribed events, enabled state, or rotate signing secret",
		Tags:        []string{"Webhooks"},
	}, func(ctx context.Context, in *UpdateWebhookRequest) (*UpdateWebhookResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		res, err := s.svc.UpdateWebhook(ctx, p, id, service.UpdateWebhookInput{
			URL:          in.Body.URL,
			Events:       in.Body.Events,
			Enabled:      in.Body.Enabled,
			RotateSecret: in.Body.RotateSecret,
		}, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &UpdateWebhookResponse{}
		resp.Body.Webhook = toWebhookDTO(res.Webhook)
		resp.Body.Secret = res.PlaintextSecret
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "delete-webhook",
		Method:        http.MethodDelete,
		Path:          "/api/v1/webhooks/{id}",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Delete a webhook subscription and its delivery log",
		Tags:          []string{"Webhooks"},
	}, func(ctx context.Context, in *WebhookIDRequest) (*struct{}, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		if err := s.svc.DeleteWebhook(ctx, p, id, metaFromCtx(ctx)); err != nil {
			return nil, mapServiceErr(err)
		}
		return &struct{}{}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "test-webhook",
		Method:        http.MethodPost,
		Path:          "/api/v1/webhooks/{id}/test",
		DefaultStatus: http.StatusCreated,
		Summary:       "Enqueue a synthetic webhook.test delivery for verification",
		Tags:          []string{"Webhooks"},
	}, func(ctx context.Context, in *WebhookIDRequest) (*TestWebhookResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		deliv, err := s.svc.TestWebhook(ctx, p, id, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TestWebhookResponse{}
		resp.Body.Delivery = toWebhookDeliveryDTO(deliv)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-webhook-deliveries",
		Method:      http.MethodGet,
		Path:        "/api/v1/webhooks/{id}/deliveries",
		Summary:     "List recent outbox delivery attempts and retry statuses for a webhook",
		Tags:        []string{"Webhooks"},
	}, func(ctx context.Context, in *ListWebhookDeliveriesRequest) (*ListWebhookDeliveriesResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		list, err := s.svc.ListWebhookDeliveries(ctx, p, id, in.Limit)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListWebhookDeliveriesResponse{}
		resp.Body.Deliveries = make([]WebhookDeliveryDTO, 0, len(list))
		for _, d := range list {
			resp.Body.Deliveries = append(resp.Body.Deliveries, toWebhookDeliveryDTO(d))
		}
		return resp, nil
	})
}
