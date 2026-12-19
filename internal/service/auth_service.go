package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/store"
)

var nonUsernameChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

type MeResult struct {
	Account         model.Account
	OAuthIdentities []model.OAuthIdentity
	AdminTeamIDs    []uuid.UUID
	AdminProjectIDs []uuid.UUID
}

type UpdateProfileInput struct {
	DisplayName *string
	Locale      *model.Locale
	Theme       *model.Theme
}

type OAuthStartInput struct {
	Provider    model.OAuthProvider
	Mode        string // "login" | "invite" | "bind"
	InviteToken string
	Username    string
	DisplayName string
	RedirectTo  string
}

type OAuthStartResult struct {
	AuthURL     string
	StateCookie string
}

type OAuthCallbackResult struct {
	RedirectURL  string
	SessionToken string // Non-empty when a new web session should be set
}

func (s *Service) ListOAuthProviders() []auth.OAuthProviderInfo {
	p := s.oauth.ListProviders()
	if p == nil {
		return []auth.OAuthProviderInfo{}
	}
	return p
}

func (s *Service) createWebSession(ctx context.Context, accountID uuid.UUID, meta RequestMeta) (string, error) {
	raw, hash, _, err := auth.GenerateToken(auth.PrefixSessionToken, 32)
	if err != nil {
		return "", newErr(http.StatusInternalServerError, CodeInternalError, "generate session token failed")
	}
	now := s.now()
	sess := model.WebSession{
		ID:        model.NewID(),
		AccountID: accountID,
		TokenHash: hash,
		UserAgent: meta.UserAgent,
		ExpiresAt: now.Add(s.cfg.SessionTTL),
		CreatedAt: now,
	}
	if err := s.store.CreateWebSession(ctx, sess); err != nil {
		return "", mapStoreErr(err, "account not found", "session conflict")
	}
	return raw, nil
}

// AuthenticateSession validates a raw session cookie token against PostgreSQL.
func (s *Service) AuthenticateSession(ctx context.Context, rawToken string) (Principal, error) {
	if strings.TrimSpace(rawToken) == "" {
		return Principal{}, newErr(http.StatusUnauthorized, CodeUnauthorized, "missing session")
	}
	sess, acc, err := s.store.GetActiveWebSessionByHash(ctx, auth.HashToken(rawToken), s.now())
	if err != nil {
		return Principal{}, newErr(http.StatusUnauthorized, CodeUnauthorized, "invalid or expired session")
	}
	sid := sess.ID
	return Principal{
		Account:    acc,
		AuthMethod: "cookie",
		SessionID:  &sid,
	}, nil
}

// AuthenticateBearer validates a raw Bearer API token (human personal or agent token).
func (s *Service) AuthenticateBearer(ctx context.Context, rawToken string) (Principal, error) {
	if strings.TrimSpace(rawToken) == "" {
		return Principal{}, newErr(http.StatusUnauthorized, CodeUnauthorized, "missing bearer token")
	}
	tok, acc, err := s.store.GetActiveAPITokenByHash(ctx, auth.HashToken(rawToken), s.now())
	if err != nil {
		return Principal{}, newErr(http.StatusUnauthorized, CodeUnauthorized, "invalid or expired API token")
	}
	tid := tok.ID
	return Principal{
		Account:    acc,
		AuthMethod: "bearer",
		TokenID:    &tid,
	}, nil
}

// LoginLocal authenticates an active human account using username/email + Argon2id password.
func (s *Service) LoginLocal(ctx context.Context, identifier, password string, meta RequestMeta) (model.Account, string, error) {
	identifier = strings.TrimSpace(identifier)
	if identifier == "" || password == "" {
		return model.Account{}, "", newErr(http.StatusUnauthorized, CodeUnauthorized, "invalid credentials")
	}

	acc, err := s.store.GetAccountByIdentifier(ctx, identifier)
	if err != nil {
		auth.DummyVerify(password)
		s.audit(ctx, nil, "auth.login_failed", "account", identifier, meta, map[string]any{"reason": "not_found"})
		return model.Account{}, "", newErr(http.StatusUnauthorized, CodeUnauthorized, "invalid credentials")
	}

	if acc.Kind != model.AccountKindHuman || !acc.HasPassword() {
		auth.DummyVerify(password)
		s.audit(ctx, &acc.ID, "auth.login_failed", "account", acc.ID.String(), meta, map[string]any{"reason": "password_login_unavailable"})
		return model.Account{}, "", newErr(http.StatusUnauthorized, CodeUnauthorized, "invalid credentials")
	}
	if !acc.IsActive() {
		auth.DummyVerify(password)
		s.audit(ctx, &acc.ID, "auth.login_failed", "account", acc.ID.String(), meta, map[string]any{"reason": "account_disabled"})
		return model.Account{}, "", newErr(http.StatusUnauthorized, CodeUnauthorized, "account is disabled")
	}

	ok, err := auth.VerifyPassword(password, *acc.PasswordHash)
	if err != nil || !ok {
		s.audit(ctx, &acc.ID, "auth.login_failed", "account", acc.ID.String(), meta, map[string]any{"reason": "wrong_password"})
		return model.Account{}, "", newErr(http.StatusUnauthorized, CodeUnauthorized, "invalid credentials")
	}

	sessToken, err := s.createWebSession(ctx, acc.ID, meta)
	if err != nil {
		return model.Account{}, "", err
	}
	s.audit(ctx, &acc.ID, "auth.login_succeeded", "account", acc.ID.String(), meta, map[string]any{"method": "local"})
	return acc, sessToken, nil
}

// Logout revokes the current web session.
func (s *Service) Logout(ctx context.Context, p Principal, meta RequestMeta) error {
	if p.SessionID != nil {
		if err := s.store.RevokeWebSession(ctx, *p.SessionID, s.now()); err != nil {
			return mapStoreErr(err, "session not found", "conflict")
		}
	}
	s.audit(ctx, &p.Account.ID, "auth.logout", "account", p.Account.ID.String(), meta, nil)
	return nil
}

// GetMe returns fresh profile, linked OAuth identities, and team/project admin scope.
func (s *Service) GetMe(ctx context.Context, p Principal) (MeResult, error) {
	acc, err := s.store.GetAccountByID(ctx, p.Account.ID)
	if err != nil {
		return MeResult{}, mapStoreErr(err, "account not found", "conflict")
	}
	if !acc.IsActive() {
		return MeResult{}, newErr(http.StatusUnauthorized, CodeUnauthorized, "account is disabled")
	}
	idents, err := s.store.ListOAuthIdentitiesByAccount(ctx, acc.ID)
	if err != nil {
		return MeResult{}, mapStoreErr(err, "not found", "conflict")
	}
	teamIDs, projectIDs, err := s.store.ListAdminScope(ctx, acc.ID)
	if err != nil {
		return MeResult{}, mapStoreErr(err, "not found", "conflict")
	}
	return MeResult{
		Account:         acc,
		OAuthIdentities: idents,
		AdminTeamIDs:    teamIDs,
		AdminProjectIDs: projectIDs,
	}, nil
}

// UpdateProfile updates the caller's display_name, locale, and/or theme.
func (s *Service) UpdateProfile(ctx context.Context, p Principal, in UpdateProfileInput) (model.Account, error) {
	var dn *string
	if in.DisplayName != nil {
		v, err := validateDisplayName(*in.DisplayName)
		if err != nil {
			return model.Account{}, err
		}
		dn = &v
	}
	if in.Locale != nil && !in.Locale.Valid() {
		return model.Account{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "locale must be zh-CN or en-US")
	}
	if in.Theme != nil && !in.Theme.Valid() {
		return model.Account{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "theme must be light, dark, or system")
	}
	acc, err := s.store.UpdateAccountProfile(ctx, p.Account.ID, dn, in.Locale, in.Theme)
	if err != nil {
		return model.Account{}, mapStoreErr(err, "account not found", "conflict")
	}
	return acc, nil
}

// ChangePassword updates a human account's Argon2id password and revokes other active sessions.
func (s *Service) ChangePassword(ctx context.Context, p Principal, currentPassword, newPassword string, meta RequestMeta) error {
	if p.Account.Kind != model.AccountKindHuman {
		return newErr(http.StatusForbidden, CodeForbidden, "only human accounts can set a password")
	}
	acc, err := s.store.GetAccountByID(ctx, p.Account.ID)
	if err != nil {
		return mapStoreErr(err, "account not found", "conflict")
	}
	if acc.HasPassword() {
		ok, err := auth.VerifyPassword(currentPassword, *acc.PasswordHash)
		if err != nil || !ok {
			s.audit(ctx, &acc.ID, "auth.password_change_failed", "account", acc.ID.String(), meta, nil)
			return newErr(http.StatusUnauthorized, CodeUnauthorized, "current password is incorrect")
		}
	}
	if err := auth.ValidatePassword(newPassword); err != nil {
		return newErr(http.StatusUnprocessableEntity, CodeValidationError, err.Error())
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return newErr(http.StatusInternalServerError, CodeInternalError, "hash password failed")
	}
	if err := s.store.UpdateAccountPassword(ctx, acc.ID, hash, p.SessionID, s.now()); err != nil {
		return mapStoreErr(err, "account not found", "conflict")
	}
	s.audit(ctx, &acc.ID, "auth.password_changed", "account", acc.ID.String(), meta, nil)
	return nil
}

// --- OAuth / OIDC (STRICT NO-AUTO-MERGE) ---

func sanitizeRedirectPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.Contains(raw, "\\") {
		return "/"
	}
	return raw
}

// StartOAuth initiates a PKCE S256 + state + nonce OAuth/OIDC flow.
func (s *Service) StartOAuth(ctx context.Context, in OAuthStartInput, caller *Principal) (OAuthStartResult, error) {
	if !in.Provider.Valid() || !s.oauth.IsConfigured(in.Provider) {
		return OAuthStartResult{}, newErr(http.StatusNotFound, CodeNotFound, "oauth provider is not configured")
	}
	mode := strings.TrimSpace(in.Mode)
	if mode == "" {
		mode = "login"
	}

	payload := auth.OAuthStatePayload{
		Provider:   in.Provider,
		Mode:       mode,
		RedirectTo: sanitizeRedirectPath(in.RedirectTo),
		ExpiresAt:  s.now().Add(10 * time.Minute).Unix(),
	}

	switch mode {
	case "login":
		// Public login only for already-bound OAuth identities
	case "bind":
		if caller == nil || caller.Account.Kind != model.AccountKindHuman || !caller.Account.IsActive() {
			return OAuthStartResult{}, newErr(http.StatusUnauthorized, CodeUnauthorized, "must be signed in as an active human account to bind OAuth")
		}
		payload.AccountID = caller.Account.ID.String()
	case "invite":
		if strings.TrimSpace(in.InviteToken) == "" {
			return OAuthStartResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "invite_token is required for invite OAuth flow")
		}
		if _, err := s.ValidateInvite(ctx, in.InviteToken); err != nil {
			return OAuthStartResult{}, err
		}
		payload.InviteToken = in.InviteToken
		payload.Username = strings.TrimSpace(in.Username)
		payload.DisplayName = strings.TrimSpace(in.DisplayName)
	default:
		return OAuthStartResult{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "mode must be login, invite, or bind")
	}

	state, nonce, verifier, err := auth.GeneratePKCE()
	if err != nil {
		return OAuthStartResult{}, newErr(http.StatusInternalServerError, CodeInternalError, "generate pkce failed")
	}
	payload.State = state
	payload.Nonce = nonce
	payload.Verifier = verifier

	cookieVal, err := s.oauth.EncodeState(payload)
	if err != nil {
		return OAuthStartResult{}, newErr(http.StatusInternalServerError, CodeInternalError, "encode oauth state failed")
	}
	authURL, err := s.oauth.AuthCodeURL(ctx, in.Provider, state, nonce, verifier)
	if err != nil {
		return OAuthStartResult{}, newErr(http.StatusBadGateway, CodeInternalError, "failed to prepare oauth authorization URL")
	}
	return OAuthStartResult{
		AuthURL:     authURL,
		StateCookie: cookieVal,
	}, nil
}

// HandleOAuthProviderError handles an IdP callback containing an ?error=... parameter,
// preserving mode-appropriate redirect targets when the signed state cookie is valid.
func (s *Service) HandleOAuthProviderError(ctx context.Context, provider model.OAuthProvider, stateCookieVal, providerErr string, meta RequestMeta) OAuthCallbackResult {
	s.audit(ctx, nil, "auth.oauth_provider_error", "oauth", string(provider), meta, map[string]any{
		"error": providerErr,
	})
	if payload, err := s.oauth.DecodeState(stateCookieVal, s.now()); err == nil && payload.Provider == provider {
		return OAuthCallbackResult{RedirectURL: oauthErrorRedirect(payload, "oauth_failed")}
	}
	return OAuthCallbackResult{RedirectURL: "/login?error=oauth_failed"}
}

// HandleOAuthCallback validates state/PKCE/nonce and processes login, bind, or invite registration.
// SECURITY INVARIANT (No-Auto-Merge): NEVER looks up or links existing accounts by email!
func (s *Service) HandleOAuthCallback(ctx context.Context, provider model.OAuthProvider, code, stateParam, stateCookieVal string, caller *Principal, meta RequestMeta) OAuthCallbackResult {
	payload, err := s.oauth.DecodeState(stateCookieVal, s.now())
	if err != nil || payload.Provider != provider || payload.State == "" || payload.State != stateParam {
		s.audit(ctx, nil, "auth.oauth_state_invalid", "oauth", string(provider), meta, nil)
		return OAuthCallbackResult{RedirectURL: "/login?error=oauth_failed"}
	}
	if strings.TrimSpace(code) == "" {
		return OAuthCallbackResult{RedirectURL: oauthErrorRedirect(payload, "oauth_failed")}
	}

	ident, err := s.oauth.Exchange(ctx, provider, code, payload.Nonce, payload.Verifier)
	if err != nil || strings.TrimSpace(ident.Subject) == "" {
		s.audit(ctx, nil, "auth.oauth_exchange_failed", "oauth", string(provider), meta, nil)
		return OAuthCallbackResult{RedirectURL: oauthErrorRedirect(payload, "oauth_failed")}
	}

	switch payload.Mode {
	case "login":
		// STRICT NO-AUTO-MERGE: lookup strictly by (provider, subject), never by email!
		_, acc, err := s.store.GetOAuthIdentityByProviderSubject(ctx, provider, ident.Subject)
		if err != nil {
			s.audit(ctx, nil, "auth.oauth_unlinked_rejected", "oauth", string(provider), meta, map[string]any{
				"provider": provider,
			})
			return OAuthCallbackResult{RedirectURL: "/login?error=oauth_not_linked"}
		}
		if !acc.IsActive() || acc.Kind != model.AccountKindHuman {
			s.audit(ctx, &acc.ID, "auth.oauth_login_rejected", "account", acc.ID.String(), meta, map[string]any{"reason": "disabled"})
			return OAuthCallbackResult{RedirectURL: "/login?error=account_disabled"}
		}
		sessToken, err := s.createWebSession(ctx, acc.ID, meta)
		if err != nil {
			return OAuthCallbackResult{RedirectURL: "/login?error=oauth_failed"}
		}
		s.audit(ctx, &acc.ID, "auth.login_succeeded", "account", acc.ID.String(), meta, map[string]any{
			"method":   "oauth",
			"provider": provider,
		})
		return OAuthCallbackResult{
			RedirectURL:  sanitizeRedirectPath(payload.RedirectTo),
			SessionToken: sessToken,
		}

	case "bind":
		if caller == nil || caller.Account.ID.String() != payload.AccountID || !caller.Account.IsActive() {
			s.audit(ctx, nil, "auth.oauth_bind_rejected", "oauth", string(provider), meta, map[string]any{"reason": "session_mismatch"})
			return OAuthCallbackResult{RedirectURL: "/settings?oauth=error"}
		}
		var provEmail *string
		if e := strings.ToLower(strings.TrimSpace(ident.Email)); e != "" {
			provEmail = &e
		}
		rec := model.OAuthIdentity{
			ID:            model.NewID(),
			AccountID:     caller.Account.ID,
			Provider:      provider,
			Subject:       ident.Subject,
			ProviderEmail: provEmail,
			CreatedAt:     s.now(),
		}
		if err := s.store.CreateOAuthIdentity(ctx, rec); err != nil {
			s.audit(ctx, &caller.Account.ID, "auth.oauth_bind_conflict", "oauth", string(provider), meta, nil)
			return OAuthCallbackResult{RedirectURL: "/settings?oauth=conflict"}
		}
		s.audit(ctx, &caller.Account.ID, "auth.oauth_bound", "oauth", rec.ID.String(), meta, map[string]any{"provider": provider})
		return OAuthCallbackResult{RedirectURL: "/settings?oauth=bound"}

	case "invite":
		// Reject if this OAuth subject is already linked to any existing account
		if _, _, err := s.store.GetOAuthIdentityByProviderSubject(ctx, provider, ident.Subject); err == nil {
			s.audit(ctx, nil, "auth.oauth_invite_conflict", "oauth", string(provider), meta, nil)
			return OAuthCallbackResult{RedirectURL: oauthErrorRedirect(payload, "oauth_conflict")}
		}

		username := deriveOAuthUsername(payload.Username, ident.SuggestedUser, ident.Email)
		displayName := strings.TrimSpace(payload.DisplayName)
		if displayName == "" {
			displayName = strings.TrimSpace(ident.DisplayName)
		}
		if displayName == "" {
			displayName = username
		}

		var provEmail *string
		if e := strings.ToLower(strings.TrimSpace(ident.Email)); e != "" {
			provEmail = &e
		}

		// Only populate accounts.email if unused (never auto-merge or fail registration due to unverified IdP email overlap)
		var accountEmail *string
		if provEmail != nil {
			if _, err := s.store.GetAccountByIdentifier(ctx, *provEmail); errors.Is(err, store.ErrNotFound) {
				accountEmail = provEmail
			}
		}

		now := s.now()
		newAcc := model.Account{
			ID:            model.NewID(),
			Kind:          model.AccountKindHuman,
			Username:      username,
			DisplayName:   displayName,
			Email:         accountEmail,
			PasswordHash:  nil,
			IsGlobalAdmin: false,
			Status:        model.AccountStatusActive,
			Locale:        model.LocaleZhCN,
			Theme:         model.ThemeSystem,
			CreatedAt:     now,
		}
		oauthRec := &model.OAuthIdentity{
			ID:            model.NewID(),
			AccountID:     newAcc.ID,
			Provider:      provider,
			Subject:       ident.Subject,
			ProviderEmail: provEmail,
			CreatedAt:     now,
		}

		created, inv, err := s.store.ConsumeInviteAndCreateAccount(ctx, auth.HashToken(payload.InviteToken), newAcc, oauthRec, now)
		if errors.Is(err, store.ErrConflict) && payload.Username == "" {
			// Retry once with random suffix if auto-derived username collided
			newAcc.Username = deriveUniqueFallbackUsername(username)
			created, inv, err = s.store.ConsumeInviteAndCreateAccount(ctx, auth.HashToken(payload.InviteToken), newAcc, oauthRec, now)
		}
		if err != nil {
			code := "oauth_failed"
			switch {
			case errors.Is(err, store.ErrInviteUsed):
				code = "invite_used"
			case errors.Is(err, store.ErrInviteRevoked):
				code = "invite_revoked"
			case errors.Is(err, store.ErrInviteExpired):
				code = "invite_expired"
			case errors.Is(err, store.ErrConflict):
				code = "username_conflict"
			}
			return OAuthCallbackResult{RedirectURL: oauthErrorRedirect(payload, code)}
		}

		sessToken, err := s.createWebSession(ctx, created.ID, meta)
		if err != nil {
			return OAuthCallbackResult{RedirectURL: "/login?error=oauth_failed"}
		}
		s.audit(ctx, &created.ID, "invite.consumed", "invite", inv.ID.String(), meta, map[string]any{
			"method":   "oauth",
			"provider": provider,
			"username": created.Username,
		})
		return OAuthCallbackResult{
			RedirectURL:  sanitizeRedirectPath(payload.RedirectTo),
			SessionToken: sessToken,
		}

	default:
		return OAuthCallbackResult{RedirectURL: "/login?error=oauth_failed"}
	}
}

func oauthErrorRedirect(payload auth.OAuthStatePayload, errCode string) string {
	switch payload.Mode {
	case "invite":
		if payload.InviteToken != "" {
			return fmt.Sprintf("/invite/%s?error=%s", url.PathEscape(payload.InviteToken), url.QueryEscape(errCode))
		}
		return "/login?error=" + url.QueryEscape(errCode)
	case "bind":
		return "/settings?oauth=" + url.QueryEscape(errCode)
	default:
		return "/login?error=" + url.QueryEscape(errCode)
	}
}

func deriveOAuthUsername(preferred, suggested, email string) string {
	candidates := []string{preferred, suggested}
	if email != "" {
		if idx := strings.Index(email, "@"); idx > 0 {
			candidates = append(candidates, email[:idx])
		}
	}
	for _, c := range candidates {
		clean := nonUsernameChars.ReplaceAllString(strings.TrimSpace(c), "_")
		clean = strings.Trim(clean, "._-")
		if len(clean) > 28 {
			clean = clean[:28]
		}
		if usernameRegexp.MatchString(clean) {
			return strings.ToLower(clean)
		}
	}
	return deriveUniqueFallbackUsername("user")
}

func deriveUniqueFallbackUsername(base string) string {
	if len(base) > 22 {
		base = base[:22]
	}
	suffix := strings.ReplaceAll(model.NewID().String(), "-", "")
	return strings.ToLower(base + "_" + suffix[len(suffix)-6:])
}

// UnlinkOAuthIdentity removes a linked OAuth identity while preventing total self-lockout.
func (s *Service) UnlinkOAuthIdentity(ctx context.Context, p Principal, identID uuid.UUID, meta RequestMeta) error {
	if p.Account.Kind != model.AccountKindHuman {
		return newErr(http.StatusForbidden, CodeForbidden, "only human accounts can manage OAuth bindings")
	}
	acc, err := s.store.GetAccountByID(ctx, p.Account.ID)
	if err != nil {
		return mapStoreErr(err, "account not found", "conflict")
	}
	idents, err := s.store.ListOAuthIdentitiesByAccount(ctx, acc.ID)
	if err != nil {
		return mapStoreErr(err, "not found", "conflict")
	}
	if !acc.HasPassword() && len(idents) <= 1 {
		return newErr(http.StatusConflict, CodeLastAuthMethod, "cannot unlink your only login method; set a password first")
	}
	if err := s.store.DeleteOAuthIdentity(ctx, identID, acc.ID); err != nil {
		return mapStoreErr(err, "oauth identity not found", "conflict")
	}
	s.audit(ctx, &acc.ID, "auth.oauth_unbound", "oauth", identID.String(), meta, nil)
	return nil
}

// --- Personal API Tokens ---

func (s *Service) ListPersonalTokens(ctx context.Context, p Principal) ([]model.APIToken, error) {
	tokens, err := s.store.ListAPITokensByAccount(ctx, p.Account.ID)
	if err != nil {
		return nil, mapStoreErr(err, "not found", "conflict")
	}
	return tokens, nil
}

func (s *Service) CreatePersonalToken(ctx context.Context, p Principal, name string, expiresInDays *int, meta RequestMeta) (model.APIToken, string, error) {
	if p.Account.Kind != model.AccountKindHuman {
		return model.APIToken{}, "", newErr(http.StatusForbidden, CodeForbidden, "agents cannot create personal tokens; manage via agent owner")
	}
	return s.createTokenForAccount(ctx, p.Account.ID, p.Account.ID, auth.PrefixPersonalToken, name, expiresInDays, meta)
}

func (s *Service) RevokePersonalToken(ctx context.Context, p Principal, tokenID uuid.UUID, meta RequestMeta) error {
	if err := s.store.RevokeAPIToken(ctx, tokenID, p.Account.ID, s.now()); err != nil {
		return mapStoreErr(err, "API token not found", "conflict")
	}
	s.audit(ctx, &p.Account.ID, "token.revoked", "api_token", tokenID.String(), meta, map[string]any{"account_id": p.Account.ID.String()})
	return nil
}

func (s *Service) createTokenForAccount(ctx context.Context, targetAccountID, creatorID uuid.UUID, prefix, name string, expiresInDays *int, meta RequestMeta) (model.APIToken, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 64 {
		return model.APIToken{}, "", newErr(http.StatusUnprocessableEntity, CodeValidationError, "token name must be 1-64 characters")
	}
	var expiresAt *time.Time
	now := s.now()
	if expiresInDays != nil && *expiresInDays > 0 {
		if *expiresInDays > 3650 {
			return model.APIToken{}, "", newErr(http.StatusUnprocessableEntity, CodeValidationError, "expires_in_days must be <= 3650")
		}
		exp := now.Add(time.Duration(*expiresInDays) * 24 * time.Hour)
		expiresAt = &exp
	}

	plain, hash, dispPrefix, err := auth.GenerateToken(prefix, 32)
	if err != nil {
		return model.APIToken{}, "", newErr(http.StatusInternalServerError, CodeInternalError, "generate token failed")
	}
	tok := model.APIToken{
		ID:          model.NewID(),
		AccountID:   targetAccountID,
		Name:        name,
		TokenPrefix: dispPrefix,
		TokenHash:   hash,
		ExpiresAt:   expiresAt,
		CreatedBy:   creatorID,
		CreatedAt:   now,
	}
	if err := s.store.CreateAPIToken(ctx, tok); err != nil {
		return model.APIToken{}, "", mapStoreErr(err, "account not found", "token conflict")
	}
	s.audit(ctx, &creatorID, "token.created", "api_token", tok.ID.String(), meta, map[string]any{
		"account_id":   targetAccountID.String(),
		"token_prefix": tok.TokenPrefix,
		"name":         tok.Name,
	})
	return tok, plain, nil
}
