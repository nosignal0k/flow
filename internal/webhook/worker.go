package webhook

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
)

const (
	MaxAttempts          = 5
	maxResponseBodyBytes = 64 * 1024
	defaultPollInterval  = 2 * time.Second
	defaultBatchLimit    = 20
)

// BackoffSchedule defines retry delays after failures #1..#4 (5th failure -> dead-letter 'failed').
var BackoffSchedule = []time.Duration{
	10 * time.Second,
	60 * time.Second,
	5 * time.Minute,
	30 * time.Minute,
	2 * time.Hour,
}

// DeliveryJob couples a due outbox delivery row with its parent webhook target and secret.
type DeliveryJob struct {
	Delivery model.WebhookDelivery
	URL      string
	Secret   string
	Enabled  bool
}

// DeliveryOutcome captures the result recorded back to webhook_deliveries.
type DeliveryOutcome struct {
	DeliveryID     uuid.UUID
	Status         model.WebhookDeliveryStatus
	AttemptCount   int
	NextRetryAt    time.Time
	LastHTTPStatus *int
	LastError      *string
	DeliveredAt    *time.Time
}

// OutboxStore is the minimal persistence interface required by Worker.
type OutboxStore interface {
	ClaimDueWebhookDeliveries(ctx context.Context, now time.Time, limit int) ([]DeliveryJob, error)
	UpdateWebhookDeliveryOutcome(ctx context.Context, outcome DeliveryOutcome) error
}

// Worker drains pending webhook_deliveries with HMAC-SHA256 signing, SSRF protection, and exponential backoff.
type Worker struct {
	store        OutboxStore
	httpClient   *http.Client
	allowPrivate bool
	pollInterval time.Duration
	logger       *slog.Logger
	nowFn        func() time.Time

	wakeCh chan struct{}
	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// NewWorker constructs an Outbox delivery worker.
func NewWorker(st OutboxStore, allowPrivate bool, logger *slog.Logger) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{
		store:        st,
		httpClient:   NewSafeHTTPClient(allowPrivate, nil),
		allowPrivate: allowPrivate,
		pollInterval: defaultPollInterval,
		logger:       logger,
		nowFn:        func() time.Time { return time.Now().UTC() },
		wakeCh:       make(chan struct{}, 1),
	}
}

// SetHTTPClient overrides the outbound HTTP client (useful for unit tests without real sockets).
func (w *Worker) SetHTTPClient(c *http.Client) {
	if c != nil {
		w.httpClient = c
	}
}

// SetClock overrides wall clock for deterministic backoff tests.
func (w *Worker) SetClock(fn func() time.Time) {
	if fn != nil {
		w.nowFn = fn
	}
}

// Wake nudges the background worker loop to drain newly enqueued deliveries immediately.
func (w *Worker) Wake() {
	select {
	case w.wakeCh <- struct{}{}:
	default:
	}
}

// Start runs the background polling loop until parentCtx is cancelled or Stop() is called.
func (w *Worker) Start(parentCtx context.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(parentCtx)
	done := make(chan struct{})
	w.cancel = cancel
	w.done = done

	go func() {
		defer close(done)
		_, _ = w.ProcessBatch(ctx)

		ticker := time.NewTicker(w.pollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-w.wakeCh:
				_, _ = w.ProcessBatch(ctx)
			case <-ticker.C:
				_, _ = w.ProcessBatch(ctx)
			}
		}
	}()
}

// Stop signals the worker to exit and waits for clean shutdown.
func (w *Worker) Stop() {
	w.mu.Lock()
	cancel := w.cancel
	done := w.done
	w.cancel = nil
	w.done = nil
	w.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

// ProcessBatch claims up to 20 due pending deliveries and executes them concurrently.
func (w *Worker) ProcessBatch(ctx context.Context) (int, error) {
	jobs, err := w.store.ClaimDueWebhookDeliveries(ctx, w.nowFn(), defaultBatchLimit)
	if err != nil {
		if ctx.Err() == nil {
			w.logger.Warn("claim webhook deliveries failed", "err", err)
		}
		return 0, err
	}
	if len(jobs) == 0 {
		return 0, nil
	}

	var wg sync.WaitGroup
	for _, job := range jobs {
		wg.Add(1)
		go func(j DeliveryJob) {
			defer wg.Done()
			outcome := w.executeJob(ctx, j)
			if err := w.store.UpdateWebhookDeliveryOutcome(ctx, outcome); err != nil && ctx.Err() == nil {
				w.logger.Warn("update webhook delivery outcome failed", "delivery_id", j.Delivery.ID, "err", err)
			}
		}(job)
	}
	wg.Wait()
	return len(jobs), nil
}

// NextBackoff computes the exponential backoff delay after failure attempt (1-indexed).
func NextBackoff(attempt int) time.Duration {
	if attempt <= 1 {
		return BackoffSchedule[0]
	}
	idx := attempt - 1
	if idx >= len(BackoffSchedule) {
		idx = len(BackoffSchedule) - 1
	}
	return BackoffSchedule[idx]
}

func (w *Worker) executeJob(ctx context.Context, job DeliveryJob) DeliveryOutcome {
	now := w.nowFn()
	if !job.Enabled && job.Delivery.EventType != "webhook.test" {
		errMsg := "webhook disabled before delivery"
		return DeliveryOutcome{
			DeliveryID:   job.Delivery.ID,
			Status:       model.WebhookDeliveryFailed,
			AttemptCount: job.Delivery.AttemptCount,
			NextRetryAt:  now,
			LastError:    &errMsg,
		}
	}
	attempt := job.Delivery.AttemptCount + 1

	// Re-validate URL scheme & SSRF policy at delivery time too
	if _, err := ValidateURL(job.URL, w.allowPrivate); err != nil {
		errMsg := err.Error()
		return w.failureOutcome(job.Delivery.ID, attempt, nil, errMsg, now)
	}

	rawBody := job.Delivery.Payload
	if len(rawBody) == 0 {
		rawBody = []byte(`{}`)
	}

	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, job.URL, bytes.NewReader(rawBody))
	if err != nil {
		return w.failureOutcome(job.Delivery.ID, attempt, nil, err.Error(), now)
	}

	ts := now.Unix()
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "flow-webhook/1.0")
	req.Header.Set("X-Flow-Event", job.Delivery.EventType)
	req.Header.Set("X-Flow-Delivery", job.Delivery.ID.String())
	req.Header.Set("X-Flow-Timestamp", strconv.FormatInt(ts, 10))
	req.Header.Set("X-Flow-Signature", Sign(job.Secret, ts, rawBody))

	resp, err := w.httpClient.Do(req)
	if err != nil {
		return w.failureOutcome(job.Delivery.ID, attempt, nil, err.Error(), now)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBodyBytes))

	status := resp.StatusCode
	if status >= 200 && status < 300 {
		tsDone := w.nowFn()
		return DeliveryOutcome{
			DeliveryID:     job.Delivery.ID,
			Status:         model.WebhookDeliveryDelivered,
			AttemptCount:   attempt,
			NextRetryAt:    tsDone,
			LastHTTPStatus: &status,
			LastError:      nil,
			DeliveredAt:    &tsDone,
		}
	}

	errMsg := fmt.Sprintf("endpoint returned HTTP %d", status)
	return w.failureOutcome(job.Delivery.ID, attempt, &status, errMsg, now)
}

func (w *Worker) failureOutcome(deliveryID uuid.UUID, attempt int, httpStatus *int, errMsg string, now time.Time) DeliveryOutcome {
	if len(errMsg) > 512 {
		errMsg = errMsg[:512]
	}
	errPtr := &errMsg
	if attempt >= MaxAttempts {
		return DeliveryOutcome{
			DeliveryID:     deliveryID,
			Status:         model.WebhookDeliveryFailed,
			AttemptCount:   attempt,
			NextRetryAt:    now,
			LastHTTPStatus: httpStatus,
			LastError:      errPtr,
		}
	}
	return DeliveryOutcome{
		DeliveryID:     deliveryID,
		Status:         model.WebhookDeliveryPending,
		AttemptCount:   attempt,
		NextRetryAt:    now.Add(NextBackoff(attempt)),
		LastHTTPStatus: httpStatus,
		LastError:      errPtr,
	}
}
