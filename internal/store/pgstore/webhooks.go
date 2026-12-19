package pgstore

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/store"
	"github.com/nosignal0k/flow/internal/webhook"
)

func scanWebhook(row pgx.Row) (model.Webhook, error) {
	var wh model.Webhook
	err := row.Scan(
		&wh.ID, &wh.AccountID, &wh.AccountUsername, &wh.AccountDisplayName, &wh.AccountKind,
		&wh.URL, &wh.Secret, &wh.Events, &wh.Enabled, &wh.CreatedBy, &wh.CreatedAt,
	)
	if err != nil {
		return model.Webhook{}, mapErr(err)
	}
	if wh.Events == nil {
		wh.Events = []string{}
	}
	return wh, nil
}

func (s *PGStore) CreateWebhook(ctx context.Context, wh model.Webhook) (model.Webhook, error) {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO webhooks (id, account_id, url, secret, events, enabled, created_by, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, wh.ID, wh.AccountID, wh.URL, wh.Secret, wh.Events, wh.Enabled, wh.CreatedBy, wh.CreatedAt)
	if err != nil {
		return model.Webhook{}, mapErr(err)
	}
	return s.GetWebhook(ctx, wh.ID)
}

func (s *PGStore) GetWebhook(ctx context.Context, id uuid.UUID) (model.Webhook, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT w.id, w.account_id, a.username, a.display_name, a.kind,
		       w.url, w.secret, w.events, w.enabled, w.created_by, w.created_at
		FROM webhooks w
		JOIN accounts a ON a.id = w.account_id
		WHERE w.id = $1
	`, id)
	return scanWebhook(row)
}

func (s *PGStore) ListWebhooks(ctx context.Context, accountIDs []uuid.UUID, allAccounts bool) ([]model.Webhook, error) {
	var rows pgx.Rows
	var err error
	if allAccounts {
		rows, err = s.pool.Query(ctx, `
			SELECT w.id, w.account_id, a.username, a.display_name, a.kind,
			       w.url, w.secret, w.events, w.enabled, w.created_by, w.created_at
			FROM webhooks w
			JOIN accounts a ON a.id = w.account_id
			ORDER BY w.created_at DESC
		`)
	} else {
		if len(accountIDs) == 0 {
			return []model.Webhook{}, nil
		}
		rows, err = s.pool.Query(ctx, `
			SELECT w.id, w.account_id, a.username, a.display_name, a.kind,
			       w.url, w.secret, w.events, w.enabled, w.created_by, w.created_at
			FROM webhooks w
			JOIN accounts a ON a.id = w.account_id
			WHERE w.account_id = ANY($1)
			ORDER BY w.created_at DESC
		`, accountIDs)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Webhook, 0)
	for rows.Next() {
		wh, err := scanWebhook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, wh)
	}
	return out, rows.Err()
}

func (s *PGStore) UpdateWebhook(ctx context.Context, id uuid.UUID, url *string, events []string, enabled *bool, newSecret *string) (model.Webhook, error) {
	ct, err := s.pool.Exec(ctx, `
		UPDATE webhooks
		SET url     = COALESCE($2, url),
		    events  = COALESCE($3, events),
		    enabled = COALESCE($4, enabled),
		    secret  = COALESCE($5, secret)
		WHERE id = $1
	`, id, url, events, enabled, newSecret)
	if err != nil {
		return model.Webhook{}, mapErr(err)
	}
	if ct.RowsAffected() == 0 {
		return model.Webhook{}, store.ErrNotFound
	}
	return s.GetWebhook(ctx, id)
}

func (s *PGStore) DeleteWebhook(ctx context.Context, id uuid.UUID) error {
	ct, err := s.pool.Exec(ctx, `DELETE FROM webhooks WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return store.ErrNotFound
	}
	return nil
}

func (s *PGStore) EnqueueWebhookDeliveries(ctx context.Context, accountIDs []uuid.UUID, eventType string, payload []byte, now time.Time) (int, error) {
	if len(accountIDs) == 0 {
		return 0, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT w.id
		FROM webhooks w
		JOIN accounts a ON a.id = w.account_id
		WHERE w.enabled = TRUE
		  AND a.status = 'active'
		  AND w.account_id = ANY($1)
		  AND $2 = ANY(w.events)
	`, accountIDs, eventType)
	if err != nil {
		return 0, err
	}
	var whIDs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		whIDs = append(whIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	if len(whIDs) == 0 {
		return 0, nil
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	for _, whID := range whIDs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO webhook_deliveries (id, webhook_id, event_type, payload, status, attempt_count, next_retry_at, created_at)
			VALUES ($1,$2,$3,$4,'pending',0,$5,$5)
		`, model.NewID(), whID, eventType, payload, now); err != nil {
			return 0, mapErr(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(whIDs), nil
}

func (s *PGStore) EnqueueSingleWebhookDelivery(ctx context.Context, webhookID uuid.UUID, eventType string, payload []byte, now time.Time) (model.WebhookDelivery, error) {
	d := model.WebhookDelivery{
		ID:          model.NewID(),
		WebhookID:   webhookID,
		EventType:   eventType,
		Payload:     payload,
		Status:      model.WebhookDeliveryPending,
		NextRetryAt: now,
		CreatedAt:   now,
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO webhook_deliveries (id, webhook_id, event_type, payload, status, attempt_count, next_retry_at, created_at)
		VALUES ($1,$2,$3,$4,$5,0,$6,$6)
	`, d.ID, d.WebhookID, d.EventType, d.Payload, d.Status, now)
	if err != nil {
		return model.WebhookDelivery{}, mapErr(err)
	}
	return d, nil
}

func (s *PGStore) ListWebhookDeliveries(ctx context.Context, webhookID uuid.UUID, limit int) ([]model.WebhookDelivery, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, webhook_id, event_type, payload, status, attempt_count,
		       next_retry_at, last_http_status, last_error, delivered_at, created_at
		FROM webhook_deliveries
		WHERE webhook_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, webhookID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.WebhookDelivery, 0)
	for rows.Next() {
		var d model.WebhookDelivery
		if err := rows.Scan(
			&d.ID, &d.WebhookID, &d.EventType, &d.Payload, &d.Status, &d.AttemptCount,
			&d.NextRetryAt, &d.LastHTTPStatus, &d.LastError, &d.DeliveredAt, &d.CreatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *PGStore) ClaimDueWebhookDeliveries(ctx context.Context, now time.Time, limit int) ([]webhook.DeliveryJob, error) {
	if limit <= 0 {
		limit = 20
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx, `
		SELECT d.id, d.webhook_id, d.event_type, d.payload, d.status, d.attempt_count,
		       d.next_retry_at, d.last_http_status, d.last_error, d.delivered_at, d.created_at,
		       w.url, w.secret, w.enabled
		FROM webhook_deliveries d
		JOIN webhooks w ON w.id = d.webhook_id
		JOIN accounts a ON a.id = w.account_id
		WHERE d.status = 'pending'
		  AND d.next_retry_at <= $1
		  AND a.status = 'active'
		ORDER BY d.next_retry_at ASC
		FOR UPDATE OF d SKIP LOCKED
		LIMIT $2
	`, now, limit)
	if err != nil {
		return nil, err
	}

	jobs := make([]webhook.DeliveryJob, 0)
	var claimedIDs []uuid.UUID
	for rows.Next() {
		var j webhook.DeliveryJob
		if err := rows.Scan(
			&j.Delivery.ID, &j.Delivery.WebhookID, &j.Delivery.EventType, &j.Delivery.Payload,
			&j.Delivery.Status, &j.Delivery.AttemptCount, &j.Delivery.NextRetryAt,
			&j.Delivery.LastHTTPStatus, &j.Delivery.LastError, &j.Delivery.DeliveredAt, &j.Delivery.CreatedAt,
			&j.URL, &j.Secret, &j.Enabled,
		); err != nil {
			rows.Close()
			return nil, err
		}
		jobs = append(jobs, j)
		claimedIDs = append(claimedIDs, j.Delivery.ID)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(claimedIDs) > 0 {
		// Push next_retry_at forward by 30s as in-flight lease so concurrent workers skip these rows
		if _, err := tx.Exec(ctx, `
			UPDATE webhook_deliveries SET next_retry_at = $2 WHERE id = ANY($1)
		`, claimedIDs, now.Add(30*time.Second)); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return jobs, nil
}

func (s *PGStore) UpdateWebhookDeliveryOutcome(ctx context.Context, outcome webhook.DeliveryOutcome) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE webhook_deliveries
		SET status = $2,
		    attempt_count = $3,
		    next_retry_at = $4,
		    last_http_status = $5,
		    last_error = $6,
		    delivered_at = $7
		WHERE id = $1
	`, outcome.DeliveryID, outcome.Status, outcome.AttemptCount, outcome.NextRetryAt,
		outcome.LastHTTPStatus, outcome.LastError, outcome.DeliveredAt)
	return err
}
