package service

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/domain/policy"
	"github.com/nosignal0k/flow/internal/store"
)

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
	store  store.Store
	policy *policy.PolicyEngine
	oauth  auth.OAuthClient
	cfg    config.Config
	nowFn  func() time.Time
}

// New constructs the core Service.
func New(st store.Store, cfg config.Config, oauthClient auth.OAuthClient) *Service {
	if oauthClient == nil {
		oauthClient = auth.NewOAuthManager(cfg)
	}
	return &Service{
		store:  st,
		policy: policy.New(),
		oauth:  oauthClient,
		cfg:    cfg,
		nowFn:  func() time.Time { return time.Now().UTC() },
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
