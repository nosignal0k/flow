package service

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/domain/schedule"
)

type SetupStatus struct {
	Initialized     bool                     `json:"initialized"`
	DefaultTimezone string                   `json:"default_timezone"`
	OAuthProviders  []auth.OAuthProviderInfo `json:"oauth_providers"`
}

type SetupInitInput struct {
	Username        string
	DisplayName     string
	Email           *string
	Password        string
	DefaultTimezone string
	Locale          string
}

type SetupInitResult struct {
	Account       model.Account
	InitializedAt time.Time
	SessionToken  string
}

// GetSetupStatus reports whether the instance has completed first-run initialization and lists configured OAuth providers.
func (s *Service) GetSetupStatus(ctx context.Context) (SetupStatus, error) {
	settings, err := s.store.GetInstanceSettings(ctx)
	if err != nil {
		return SetupStatus{}, mapStoreErr(err, "instance settings not found", "conflict")
	}
	providers := s.oauth.ListProviders()
	if providers == nil {
		providers = []auth.OAuthProviderInfo{}
	}
	tz := settings.DefaultTimezone
	if tz == "" {
		tz = s.cfg.DefaultTimezone
	}
	return SetupStatus{
		Initialized:     settings.InitializedAt != nil,
		DefaultTimezone: tz,
		OAuthProviders:  providers,
	}, nil
}

// InitializeInstance performs atomic first-run initialization, creating the initial Global Admin and a web session.
func (s *Service) InitializeInstance(ctx context.Context, in SetupInitInput, meta RequestMeta) (SetupInitResult, error) {
	username, err := validateUsername(in.Username)
	if err != nil {
		return SetupInitResult{}, err
	}
	displayName, err := validateDisplayName(in.DisplayName)
	if err != nil {
		return SetupInitResult{}, err
	}
	email, err := normalizeOptionalEmail(in.Email)
	if err != nil {
		return SetupInitResult{}, err
	}
	if err := auth.ValidatePassword(in.Password); err != nil {
		return SetupInitResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, err.Error())
	}
	tz := strings.TrimSpace(in.DefaultTimezone)
	if tz == "" {
		tz = s.cfg.DefaultTimezone
	}
	if err := schedule.ValidateTimezone(tz); err != nil {
		return SetupInitResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, err.Error())
	}
	locale, err := normalizeLocale(in.Locale)
	if err != nil {
		return SetupInitResult{}, err
	}

	pwHash, err := auth.HashPassword(in.Password)
	if err != nil {
		return SetupInitResult{}, newErr(http.StatusInternalServerError, CodeInternalError, "hash password failed")
	}

	now := s.now()
	admin := model.Account{
		ID:            model.NewID(),
		Kind:          model.AccountKindHuman,
		Username:      username,
		DisplayName:   displayName,
		Email:         email,
		PasswordHash:  &pwHash,
		IsGlobalAdmin: true,
		Status:        model.AccountStatusActive,
		Locale:        locale,
		Theme:         model.ThemeSystem,
		CreatedAt:     now,
	}

	createdAdmin, settings, err := s.store.InitializeInstance(ctx, admin, tz, now)
	if err != nil {
		return SetupInitResult{}, mapStoreErr(err, "instance settings not found", "username or email already exists")
	}

	sessToken, err := s.createWebSession(ctx, createdAdmin.ID, meta)
	if err != nil {
		return SetupInitResult{}, err
	}

	s.audit(ctx, &createdAdmin.ID, "setup.initialized", "account", createdAdmin.ID.String(), meta, map[string]any{
		"username":         createdAdmin.Username,
		"default_timezone": settings.DefaultTimezone,
	})

	initAt := now
	if settings.InitializedAt != nil {
		initAt = *settings.InitializedAt
	}
	return SetupInitResult{
		Account:       createdAdmin,
		InitializedAt: initAt,
		SessionToken:  sessToken,
	}, nil
}
