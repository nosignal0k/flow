package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/store"
)

type CreateInviteResult struct {
	Invite    model.InviteLink
	Token     string
	InviteURL string
}

type InviteValidationResult struct {
	Valid          bool
	Note           string
	ExpiresAt      time.Time
	OAuthProviders []auth.OAuthProviderInfo
}

type RegisterByInviteInput struct {
	Token       string
	Username    string
	DisplayName string
	Email       *string
	Password    string
	Locale      string
}

// CreateInvite creates a one-time registration link (Global Admin only). Plaintext token is returned once.
func (s *Service) CreateInvite(ctx context.Context, p Principal, note string, expiresInHours *int, meta RequestMeta) (CreateInviteResult, error) {
	if err := s.policy.CanManageInvites(p.Account); err != nil {
		return CreateInviteResult{}, mapPolicyErr(err)
	}
	hours := 72
	if expiresInHours != nil && *expiresInHours > 0 {
		hours = *expiresInHours
	}
	if hours < 1 || hours > 720 {
		return CreateInviteResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "expires_in_hours must be between 1 and 720")
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > 200 {
		return CreateInviteResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "note must be <= 200 characters")
	}

	plain, hash, _, err := auth.GenerateToken(auth.PrefixInviteToken, 32)
	if err != nil {
		return CreateInviteResult{}, newErr(http.StatusInternalServerError, CodeInternalError, "generate invite token failed")
	}

	now := s.now()
	inv := model.InviteLink{
		ID:            model.NewID(),
		TokenHash:     hash,
		CreatedBy:     p.Account.ID,
		CreatedByName: p.Account.DisplayName,
		Note:          note,
		ExpiresAt:     now.Add(time.Duration(hours) * time.Hour),
		CreatedAt:     now,
	}
	if err := s.store.CreateInviteLink(ctx, inv); err != nil {
		return CreateInviteResult{}, mapStoreErr(err, "not found", "invite conflict")
	}

	s.audit(ctx, &p.Account.ID, "invite.created", "invite", inv.ID.String(), meta, map[string]any{
		"note":       inv.Note,
		"expires_at": inv.ExpiresAt.Format(time.RFC3339),
	})

	inviteURL := fmt.Sprintf("%s/invite/%s", strings.TrimRight(s.cfg.PublicURL, "/"), plain)
	return CreateInviteResult{
		Invite:    inv,
		Token:     plain,
		InviteURL: inviteURL,
	}, nil
}

// ListInvites returns all invite links (Global Admin only).
func (s *Service) ListInvites(ctx context.Context, p Principal) ([]model.InviteLink, error) {
	if err := s.policy.CanManageInvites(p.Account); err != nil {
		return nil, mapPolicyErr(err)
	}
	invites, err := s.store.ListInviteLinks(ctx)
	if err != nil {
		return nil, mapStoreErr(err, "not found", "conflict")
	}
	return invites, nil
}

// RevokeInvite revokes an unused invite link (Global Admin only).
func (s *Service) RevokeInvite(ctx context.Context, p Principal, inviteID uuid.UUID, meta RequestMeta) error {
	if err := s.policy.CanManageInvites(p.Account); err != nil {
		return mapPolicyErr(err)
	}
	if err := s.store.RevokeInviteLink(ctx, inviteID, s.now()); err != nil {
		return mapStoreErr(err, "active invite link not found", "conflict")
	}
	s.audit(ctx, &p.Account.ID, "invite.revoked", "invite", inviteID.String(), meta, nil)
	return nil
}

// ValidateInvite checks a public invite token without consuming it.
func (s *Service) ValidateInvite(ctx context.Context, rawToken string) (InviteValidationResult, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return InviteValidationResult{}, newErr(http.StatusNotFound, CodeInviteInvalid, "invalid invite link")
	}
	inv, err := s.store.GetInviteLinkByHash(ctx, auth.HashToken(rawToken))
	if err != nil {
		return InviteValidationResult{}, newErr(http.StatusNotFound, CodeInviteInvalid, "invalid invite link")
	}
	switch inv.StatusAt(s.now()) {
	case model.InviteStatusRevoked:
		return InviteValidationResult{}, newErr(http.StatusGone, CodeInviteRevoked, "invite link has been revoked")
	case model.InviteStatusUsed:
		return InviteValidationResult{}, newErr(http.StatusGone, CodeInviteUsed, "invite link has already been used")
	case model.InviteStatusExpired:
		return InviteValidationResult{}, newErr(http.StatusGone, CodeInviteExpired, "invite link has expired")
	default:
		return InviteValidationResult{
			Valid:          true,
			Note:           inv.Note,
			ExpiresAt:      inv.ExpiresAt,
			OAuthProviders: s.ListOAuthProviders(),
		}, nil
	}
}

// RegisterByInvite atomically consumes a one-time invite link, creates a local human account, and signs them in.
func (s *Service) RegisterByInvite(ctx context.Context, in RegisterByInviteInput, meta RequestMeta) (model.Account, string, error) {
	if strings.TrimSpace(in.Token) == "" {
		return model.Account{}, "", newErr(http.StatusNotFound, CodeInviteInvalid, "invalid invite token")
	}
	username, err := validateUsername(in.Username)
	if err != nil {
		return model.Account{}, "", err
	}
	displayName, err := validateDisplayName(in.DisplayName)
	if err != nil {
		return model.Account{}, "", err
	}
	email, err := normalizeOptionalEmail(in.Email)
	if err != nil {
		return model.Account{}, "", err
	}
	if err := auth.ValidatePassword(in.Password); err != nil {
		return model.Account{}, "", newErr(http.StatusUnprocessableEntity, CodeValidationError, err.Error())
	}
	locale, err := normalizeLocale(in.Locale)
	if err != nil {
		return model.Account{}, "", err
	}

	pwHash, err := auth.HashPassword(in.Password)
	if err != nil {
		return model.Account{}, "", newErr(http.StatusInternalServerError, CodeInternalError, "hash password failed")
	}

	now := s.now()
	acc := model.Account{
		ID:            model.NewID(),
		Kind:          model.AccountKindHuman,
		Username:      username,
		DisplayName:   displayName,
		Email:         email,
		PasswordHash:  &pwHash,
		IsGlobalAdmin: false,
		Status:        model.AccountStatusActive,
		Locale:        locale,
		Theme:         model.ThemeSystem,
		CreatedAt:     now,
	}

	created, inv, err := s.store.ConsumeInviteAndCreateAccount(ctx, auth.HashToken(in.Token), acc, nil, now)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return model.Account{}, "", newErr(http.StatusNotFound, CodeInviteInvalid, "invalid invite link")
		}
		return model.Account{}, "", mapStoreErr(err, "invalid invite link", "username or email already exists")
	}

	sessToken, err := s.createWebSession(ctx, created.ID, meta)
	if err != nil {
		return model.Account{}, "", err
	}

	s.audit(ctx, &created.ID, "invite.consumed", "invite", inv.ID.String(), meta, map[string]any{
		"method":   "local",
		"username": created.Username,
	})
	return created, sessToken, nil
}
