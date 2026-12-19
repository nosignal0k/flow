package service

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/domain/policy"
	"github.com/nosignal0k/flow/internal/store"
)

// EventPublisher decouples Service from the SSE Hub transport.
type EventPublisher interface {
	Publish(accountIDs []uuid.UUID, eventType string, payload map[string]any)
}

// WebhookWaker wakes the background webhook delivery worker upon enqueueing new outbox rows.
type WebhookWaker interface {
	Wake()
}

var usernameRegexp = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{1,31}$`)

// RequestMeta holds client transport metadata for security audit logging and session records.
type RequestMeta struct {
	IPAddress string
	UserAgent string
}

// Principal represents the verified caller authenticated via Web Session cookie or Bearer API Token.
type Principal struct {
	Account    model.Account
	AuthMethod string // "cookie" | "bearer"
	SessionID  *uuid.UUID
	TokenID    *uuid.UUID
}

// Service orchestrates all business workflows shared across REST, MCP, and SSE layers.
type Service struct {
	store        store.Store
	policy       *policy.PolicyEngine
	oauth        auth.OAuthClient
	cfg          config.Config
	events       EventPublisher
	webhookWaker WebhookWaker
	nowFn        func() time.Time

	mentionMu          sync.Mutex
	agentMentionWindow time.Duration
	agentMentionLimit  int
	agentMentionHits   map[string][]time.Time // "<taskID>:<agentID>" -> timestamps within window
}

// New constructs the core Service.
func New(st store.Store, cfg config.Config, oauthClient auth.OAuthClient) *Service {
	if oauthClient == nil {
		oauthClient = auth.NewOAuthManager(cfg)
	}
	return &Service{
		store:              st,
		policy:             policy.New(),
		oauth:              oauthClient,
		cfg:                cfg,
		nowFn:              func() time.Time { return time.Now().UTC() },
		agentMentionWindow: time.Minute,
		agentMentionLimit:  6,
		agentMentionHits:   make(map[string][]time.Time),
	}
}

// SetEventPublisher wires the SSE Hub (optional; nil-safe).
func (s *Service) SetEventPublisher(pub EventPublisher) {
	s.events = pub
}

// SetWebhookWaker wires the webhook delivery worker wake signal (optional; nil-safe).
func (s *Service) SetWebhookWaker(w WebhookWaker) {
	s.webhookWaker = w
}

// SetAgentMentionLimit configures the sliding-window rate limit for Agent-originated @ mentions per task.
func (s *Service) SetAgentMentionLimit(maxPerWindow int, window time.Duration) {
	s.mentionMu.Lock()
	defer s.mentionMu.Unlock()
	if maxPerWindow > 0 {
		s.agentMentionLimit = maxPerWindow
	}
	if window > 0 {
		s.agentMentionWindow = window
	}
}

func (s *Service) allowAgentMention(taskID, agentID uuid.UUID) bool {
	s.mentionMu.Lock()
	defer s.mentionMu.Unlock()
	now := s.now()
	cutoff := now.Add(-s.agentMentionWindow)
	key := taskID.String() + ":" + agentID.String()
	hits := s.agentMentionHits[key]
	kept := hits[:0]
	for _, ts := range hits {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= s.agentMentionLimit {
		s.agentMentionHits[key] = kept
		return false
	}
	kept = append(kept, now)
	s.agentMentionHits[key] = kept
	return true
}

func (s *Service) publishEvents(accountIDs []uuid.UUID, eventType string, payload map[string]any) {
	if s.events == nil || len(accountIDs) == 0 {
		return
	}
	s.events.Publish(accountIDs, eventType, payload)
}

// taskAudience returns all accounts authorized to view the given task (card members + Project/Team/Global Admins).
func (s *Service) taskAudience(ctx context.Context, b store.TaskBundle) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(b.Members)+4)
	out := make([]uuid.UUID, 0, len(b.Members)+4)
	add := func(id uuid.UUID) {
		if id == uuid.Nil {
			return
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	for _, m := range b.Members {
		add(m.AccountID)
	}
	add(b.Project.AdminAccountID)
	add(b.Team.AdminAccountID)
	if admins, err := s.store.ListActiveGlobalAdminIDs(ctx); err == nil {
		for _, id := range admins {
			add(id)
		}
	}
	return out
}

// enqueueWebhookEvent writes outbox rows strictly for authorized accountIDs whose enabled webhooks subscribe to eventType.
func (s *Service) enqueueWebhookEvent(ctx context.Context, accountIDs []uuid.UUID, eventType string, payload map[string]any) {
	if len(accountIDs) == 0 {
		return
	}
	body := make(map[string]any, len(payload)+2)
	for k, v := range payload {
		body[k] = v
	}
	body["event"] = eventType
	body["timestamp"] = s.now().UTC().Format(time.RFC3339)
	raw, err := json.Marshal(body)
	if err != nil {
		return
	}
	n, err := s.store.EnqueueWebhookDeliveries(ctx, accountIDs, eventType, raw, s.now())
	if err == nil && n > 0 && s.webhookWaker != nil {
		s.webhookWaker.Wake()
	}
}

// SetClock overrides the wall clock for deterministic testing.
func (s *Service) SetClock(fn func() time.Time) {
	s.nowFn = fn
}

func (s *Service) now() time.Time {
	return s.nowFn().UTC()
}

func (s *Service) Ping(ctx context.Context) error {
	return s.store.Ping(ctx)
}

func (s *Service) audit(ctx context.Context, actorID *uuid.UUID, eventType, targetType, targetID string, meta RequestMeta, detail map[string]any) {
	var raw json.RawMessage
	if len(detail) > 0 {
		b, err := json.Marshal(detail)
		if err == nil {
			raw = b
		}
	}
	if len(raw) == 0 {
		raw = []byte(`{}`)
	}
	_ = s.store.WriteAuditLog(ctx, model.SecurityAuditLog{
		ID:         model.NewID(),
		ActorID:    actorID,
		EventType:  eventType,
		TargetType: targetType,
		TargetID:   targetID,
		IPAddress:  meta.IPAddress,
		UserAgent:  meta.UserAgent,
		DetailJSON: raw,
		CreatedAt:  s.now(),
	})
}

func validateUsername(u string) (string, error) {
	u = strings.TrimSpace(u)
	if !usernameRegexp.MatchString(u) {
		return "", newErr(http.StatusUnprocessableEntity, CodeValidationError,
			"username must be 2-32 characters starting with a letter or digit and containing only letters, digits, '.', '_', or '-'")
	}
	return u, nil
}

func validateDisplayName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 64 {
		return "", newErr(http.StatusUnprocessableEntity, CodeValidationError, "display_name must be 1-64 characters")
	}
	return name, nil
}

func normalizeOptionalEmail(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	e := strings.ToLower(strings.TrimSpace(*raw))
	if e == "" {
		return nil, nil
	}
	if !strings.Contains(e, "@") || strings.HasPrefix(e, "@") || strings.HasSuffix(e, "@") || len(e) > 254 {
		return nil, newErr(http.StatusUnprocessableEntity, CodeValidationError, "invalid email format")
	}
	return &e, nil
}

func normalizeLocale(raw string) (model.Locale, error) {
	if strings.TrimSpace(raw) == "" {
		return model.LocaleZhCN, nil
	}
	l := model.Locale(strings.TrimSpace(raw))
	if !l.Valid() {
		return "", newErr(http.StatusUnprocessableEntity, CodeValidationError, "locale must be zh-CN or en-US")
	}
	return l, nil
}
