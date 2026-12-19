package memstore

import (
	"context"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/store"
	"github.com/nosignal0k/flow/internal/webhook"
)

func (m *MemStore) enrichWebhookLocked(wh model.Webhook) model.Webhook {
	if a, ok := m.accounts[wh.AccountID]; ok {
		wh.AccountUsername = a.Username
		wh.AccountDisplayName = a.DisplayName
		wh.AccountKind = a.Kind
	}
	cp := make([]string, len(wh.Events))
	copy(cp, wh.Events)
	wh.Events = cp
	return wh
}

func (m *MemStore) CreateWebhook(_ context.Context, wh model.Webhook) (model.Webhook, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.accounts[wh.AccountID]; !ok {
		return model.Webhook{}, store.ErrNotFound
	}
	cp := m.enrichWebhookLocked(wh)
	m.webhooks[cp.ID] = cp
	return cp, nil
}

func (m *MemStore) GetWebhook(_ context.Context, id uuid.UUID) (model.Webhook, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	wh, ok := m.webhooks[id]
	if !ok {
		return model.Webhook{}, store.ErrNotFound
	}
	return m.enrichWebhookLocked(wh), nil
}

func (m *MemStore) ListWebhooks(_ context.Context, accountIDs []uuid.UUID, allAccounts bool) ([]model.Webhook, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var allow map[uuid.UUID]bool
	if !allAccounts {
		allow = make(map[uuid.UUID]bool, len(accountIDs))
		for _, id := range accountIDs {
			allow[id] = true
		}
	}
	out := make([]model.Webhook, 0)
	for _, wh := range m.webhooks {
		if !allAccounts && !allow[wh.AccountID] {
			continue
		}
		out = append(out, m.enrichWebhookLocked(wh))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *MemStore) UpdateWebhook(_ context.Context, id uuid.UUID, url *string, events []string, enabled *bool, newSecret *string) (model.Webhook, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	wh, ok := m.webhooks[id]
	if !ok {
		return model.Webhook{}, store.ErrNotFound
	}
	if url != nil {
		wh.URL = *url
	}
	if events != nil {
		cp := make([]string, len(events))
		copy(cp, events)
		wh.Events = cp
	}
	if enabled != nil {
		wh.Enabled = *enabled
	}
	if newSecret != nil {
		wh.Secret = *newSecret
	}
	m.webhooks[id] = wh
	return m.enrichWebhookLocked(wh), nil
}

func (m *MemStore) DeleteWebhook(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.webhooks[id]; !ok {
		return store.ErrNotFound
	}
	delete(m.webhooks, id)
	delete(m.webhookDeliveries, id)
	return nil
}

func containsString(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func (m *MemStore) EnqueueWebhookDeliveries(_ context.Context, accountIDs []uuid.UUID, eventType string, payload []byte, now time.Time) (int, error) {
	if len(accountIDs) == 0 {
		return 0, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	allowed := make(map[uuid.UUID]bool, len(accountIDs))
	for _, id := range accountIDs {
		allowed[id] = true
	}

	count := 0
	for _, wh := range m.webhooks {
		if !wh.Enabled || !allowed[wh.AccountID] || !containsString(wh.Events, eventType) {
			continue
		}
		acc, ok := m.accounts[wh.AccountID]
		if !ok || !acc.IsActive() {
			continue
		}
		buf := make([]byte, len(payload))
		copy(buf, payload)
		d := model.WebhookDelivery{
			ID:          model.NewID(),
			WebhookID:   wh.ID,
			EventType:   eventType,
			Payload:     buf,
			Status:      model.WebhookDeliveryPending,
			NextRetryAt: now,
			CreatedAt:   now,
		}
		m.webhookDeliveries[wh.ID] = append(m.webhookDeliveries[wh.ID], d)
		count++
	}
	return count, nil
}

func (m *MemStore) EnqueueSingleWebhookDelivery(_ context.Context, webhookID uuid.UUID, eventType string, payload []byte, now time.Time) (model.WebhookDelivery, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.webhooks[webhookID]; !ok {
		return model.WebhookDelivery{}, store.ErrNotFound
	}
	buf := make([]byte, len(payload))
	copy(buf, payload)
	d := model.WebhookDelivery{
		ID:          model.NewID(),
		WebhookID:   webhookID,
		EventType:   eventType,
		Payload:     buf,
		Status:      model.WebhookDeliveryPending,
		NextRetryAt: now,
		CreatedAt:   now,
	}
	m.webhookDeliveries[webhookID] = append(m.webhookDeliveries[webhookID], d)
	return d, nil
}

func (m *MemStore) ListWebhookDeliveries(_ context.Context, webhookID uuid.UUID, limit int) ([]model.WebhookDelivery, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, ok := m.webhooks[webhookID]; !ok {
		return nil, store.ErrNotFound
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	list := m.webhookDeliveries[webhookID]
	out := make([]model.WebhookDelivery, 0, len(list))
	for i := len(list) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, list[i])
	}
	return out, nil
}

func (m *MemStore) ClaimDueWebhookDeliveries(_ context.Context, now time.Time, limit int) ([]webhook.DeliveryJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 {
		limit = 20
	}
	jobs := make([]webhook.DeliveryJob, 0)
	for whID, list := range m.webhookDeliveries {
		wh, ok := m.webhooks[whID]
		if !ok {
			continue
		}
		acc, ok := m.accounts[wh.AccountID]
		if !ok || !acc.IsActive() {
			continue
		}
		for i := range list {
			if list[i].Status == model.WebhookDeliveryPending && !list[i].NextRetryAt.After(now) {
				// Lease row for 30s while in-flight
				list[i].NextRetryAt = now.Add(30 * time.Second)
				jobs = append(jobs, webhook.DeliveryJob{
					Delivery: list[i],
					URL:      wh.URL,
					Secret:   wh.Secret,
					Enabled:  wh.Enabled,
				})
				if len(jobs) >= limit {
					m.webhookDeliveries[whID] = list
					return jobs, nil
				}
			}
		}
		m.webhookDeliveries[whID] = list
	}
	return jobs, nil
}

func (m *MemStore) UpdateWebhookDeliveryOutcome(_ context.Context, outcome webhook.DeliveryOutcome) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for whID, list := range m.webhookDeliveries {
		for i := range list {
			if list[i].ID == outcome.DeliveryID {
				list[i].Status = outcome.Status
				list[i].AttemptCount = outcome.AttemptCount
				list[i].NextRetryAt = outcome.NextRetryAt
				list[i].LastHTTPStatus = outcome.LastHTTPStatus
				list[i].LastError = outcome.LastError
				list[i].DeliveredAt = outcome.DeliveredAt
				m.webhookDeliveries[whID] = list
				return nil
			}
		}
	}
	return store.ErrNotFound
}
