package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
	"golang.org/x/oauth2/google"

	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/domain/model"
)

const OAuthStateCookieName = "flow_oauth_state"

var (
	ErrOAuthProviderNotConfigured = errors.New("oauth provider is not configured")
	ErrOAuthInvalidState          = errors.New("invalid or expired oauth state")
	ErrOAuthExchangeFailed        = errors.New("oauth code exchange failed")
)

// OAuthProviderInfo is the public metadata returned to the login/invite UI.
type OAuthProviderInfo struct {
	ID          model.OAuthProvider `json:"id"`
	DisplayName string              `json:"display_name"`
}

// OAuthIdentityResult is the verified identity returned by a third-party IdP.
// SECURITY: Never auto-merge by Email; always bind strictly by (Provider, Subject) via explicit invite or logged-in binding.
type OAuthIdentityResult struct {
	Provider      model.OAuthProvider
	Subject       string
	Email         string
	DisplayName   string
	SuggestedUser string
}

// OAuthStatePayload is stored inside an HMAC-SHA256 signed, HttpOnly cookie during the OAuth round-trip.
type OAuthStatePayload struct {
	Provider    model.OAuthProvider `json:"p"`
	Mode        string              `json:"m"` // "login" | "invite" | "bind"
	State       string              `json:"s"`
	Nonce       string              `json:"n"`
	Verifier    string              `json:"v"`
	InviteToken string              `json:"it,omitempty"`
	Username    string              `json:"u,omitempty"`
	DisplayName string              `json:"dn,omitempty"`
	AccountID   string              `json:"aid,omitempty"`
	RedirectTo  string              `json:"r,omitempty"`
	ExpiresAt   int64               `json:"exp"`
}

// OAuthClient abstracts third-party IdP authorization & code exchange so tests can mock callbacks cleanly.
type OAuthClient interface {
	ListProviders() []OAuthProviderInfo
	IsConfigured(provider model.OAuthProvider) bool
	AuthCodeURL(ctx context.Context, provider model.OAuthProvider, state, nonce, codeVerifier string) (string, error)
	Exchange(ctx context.Context, provider model.OAuthProvider, code, nonce, codeVerifier string) (OAuthIdentityResult, error)
	EncodeState(payload OAuthStatePayload) (string, error)
	DecodeState(cookieVal string, now time.Time) (OAuthStatePayload, error)
}

// OAuthManager implements OAuthClient for Generic OIDC, Google, Microsoft, and GitHub with PKCE S256 + state + nonce.
type OAuthManager struct {
	cfg        config.Config
	httpClient *http.Client

	mu        sync.Mutex
	oidcCache map[model.OAuthProvider]*oidc.Provider
}

// NewOAuthManager creates an OAuthManager from runtime configuration.
func NewOAuthManager(cfg config.Config) *OAuthManager {
	return &OAuthManager{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
		oidcCache: make(map[model.OAuthProvider]*oidc.Provider),
	}
}

func (m *OAuthManager) IsConfigured(p model.OAuthProvider) bool {
	switch p {
	case model.OAuthProviderOIDC:
		return m.cfg.OIDC.IssuerURL != "" && m.cfg.OIDC.ClientID != "" && m.cfg.OIDC.ClientSecret != ""
	case model.OAuthProviderGoogle:
		return m.cfg.Google.ClientID != "" && m.cfg.Google.ClientSecret != ""
	case model.OAuthProviderMicrosoft:
		return m.cfg.Microsoft.ClientID != "" && m.cfg.Microsoft.ClientSecret != ""
	case model.OAuthProviderGitHub:
		return m.cfg.GitHub.ClientID != "" && m.cfg.GitHub.ClientSecret != ""
	default:
		return false
	}
}

func (m *OAuthManager) ListProviders() []OAuthProviderInfo {
	var out []OAuthProviderInfo
	if m.IsConfigured(model.OAuthProviderOIDC) {
		out = append(out, OAuthProviderInfo{ID: model.OAuthProviderOIDC, DisplayName: m.cfg.OIDC.DisplayName})
	}
	if m.IsConfigured(model.OAuthProviderGoogle) {
		out = append(out, OAuthProviderInfo{ID: model.OAuthProviderGoogle, DisplayName: m.cfg.Google.DisplayName})
	}
	if m.IsConfigured(model.OAuthProviderMicrosoft) {
		out = append(out, OAuthProviderInfo{ID: model.OAuthProviderMicrosoft, DisplayName: m.cfg.Microsoft.DisplayName})
	}
	if m.IsConfigured(model.OAuthProviderGitHub) {
		out = append(out, OAuthProviderInfo{ID: model.OAuthProviderGitHub, DisplayName: m.cfg.GitHub.DisplayName})
	}
	return out
}

func (m *OAuthManager) callbackURL(p model.OAuthProvider) string {
	return fmt.Sprintf("%s/api/v1/auth/oauth/%s/callback", strings.TrimRight(m.cfg.PublicURL, "/"), p)
}

func (m *OAuthManager) getOIDCProvider(ctx context.Context, p model.OAuthProvider, issuer string) (*oidc.Provider, error) {
	m.mu.Lock()
	if cached, ok := m.oidcCache[p]; ok {
		m.mu.Unlock()
		return cached, nil
	}
	m.mu.Unlock()

	ctx = oidc.ClientContext(ctx, m.httpClient)
	prov, err := oidc.NewProvider(ctx, issuer)
	if err != nil {
		return nil, fmt.Errorf("discover oidc provider %s: %w", p, err)
	}

	m.mu.Lock()
	m.oidcCache[p] = prov
	m.mu.Unlock()
	return prov, nil
}

func (m *OAuthManager) oauth2Config(ctx context.Context, p model.OAuthProvider) (*oauth2.Config, *oidc.Provider, error) {
	if !m.IsConfigured(p) {
		return nil, nil, ErrOAuthProviderNotConfigured
	}
	cb := m.callbackURL(p)
	switch p {
	case model.OAuthProviderOIDC:
		prov, err := m.getOIDCProvider(ctx, p, m.cfg.OIDC.IssuerURL)
		if err != nil {
			return nil, nil, err
		}
		return &oauth2.Config{
			ClientID:     m.cfg.OIDC.ClientID,
			ClientSecret: m.cfg.OIDC.ClientSecret,
			Endpoint:     prov.Endpoint(),
			RedirectURL:  cb,
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
		}, prov, nil

	case model.OAuthProviderGoogle:
		prov, err := m.getOIDCProvider(ctx, p, "https://accounts.google.com")
		if err != nil {
			// Fallback to static endpoint if discovery temporarily unreachable during URL build
			return &oauth2.Config{
				ClientID:     m.cfg.Google.ClientID,
				ClientSecret: m.cfg.Google.ClientSecret,
				Endpoint:     google.Endpoint,
				RedirectURL:  cb,
				Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
			}, nil, nil
		}
		return &oauth2.Config{
			ClientID:     m.cfg.Google.ClientID,
			ClientSecret: m.cfg.Google.ClientSecret,
			Endpoint:     prov.Endpoint(),
			RedirectURL:  cb,
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
		}, prov, nil

	case model.OAuthProviderMicrosoft:
		tenant := m.cfg.Microsoft.TenantID
		if tenant == "" {
			tenant = "common"
		}
		issuer := fmt.Sprintf("https://login.microsoftonline.com/%s/v2.0", url.PathEscape(tenant))
		prov, err := m.getOIDCProvider(ctx, p, issuer)
		if err != nil {
			return nil, nil, err
		}
		return &oauth2.Config{
			ClientID:     m.cfg.Microsoft.ClientID,
			ClientSecret: m.cfg.Microsoft.ClientSecret,
			Endpoint:     prov.Endpoint(),
			RedirectURL:  cb,
			Scopes:       []string{oidc.ScopeOpenID, "profile", "email"},
		}, prov, nil

	case model.OAuthProviderGitHub:
		return &oauth2.Config{
			ClientID:     m.cfg.GitHub.ClientID,
			ClientSecret: m.cfg.GitHub.ClientSecret,
			Endpoint:     github.Endpoint,
			RedirectURL:  cb,
			Scopes:       []string{"read:user", "user:email"},
		}, nil, nil

	default:
		return nil, nil, ErrOAuthProviderNotConfigured
	}
}

// GeneratePKCE creates a cryptographically random state, nonce, and PKCE S256 verifier.
func GeneratePKCE() (state, nonce, verifier string, err error) {
	gen := func(n int) (string, error) {
		b := make([]byte, n)
		if _, e := rand.Read(b); e != nil {
			return "", e
		}
		return base64.RawURLEncoding.EncodeToString(b), nil
	}
	if state, err = gen(24); err != nil {
		return "", "", "", err
	}
	if nonce, err = gen(24); err != nil {
		return "", "", "", err
	}
	if verifier, err = gen(32); err != nil {
		return "", "", "", err
	}
	return state, nonce, verifier, nil
}

// PKCEChallengeS256 derives BASE64URL(SHA256(verifier)).
func PKCEChallengeS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func (m *OAuthManager) AuthCodeURL(ctx context.Context, p model.OAuthProvider, state, nonce, codeVerifier string) (string, error) {
	oc, _, err := m.oauth2Config(ctx, p)
	if err != nil {
		return "", err
	}
	opts := []oauth2.AuthCodeOption{
		oauth2.SetAuthURLParam("code_challenge", PKCEChallengeS256(codeVerifier)),
		oauth2.SetAuthURLParam("code_challenge_method", "S256"),
	}
	if p != model.OAuthProviderGitHub {
		opts = append(opts, oidc.Nonce(nonce))
	}
	return oc.AuthCodeURL(state, opts...), nil
}

func (m *OAuthManager) Exchange(ctx context.Context, p model.OAuthProvider, code, nonce, codeVerifier string) (OAuthIdentityResult, error) {
	oc, oidcProv, err := m.oauth2Config(ctx, p)
	if err != nil {
		return OAuthIdentityResult{}, err
	}

	ctx = context.WithValue(ctx, oauth2.HTTPClient, m.httpClient)
	tok, err := oc.Exchange(ctx, code, oauth2.SetAuthURLParam("code_verifier", codeVerifier))
	if err != nil {
		return OAuthIdentityResult{}, fmt.Errorf("%w: %v", ErrOAuthExchangeFailed, err)
	}

	if p == model.OAuthProviderGitHub {
		return m.fetchGitHubIdentity(ctx, tok.AccessToken)
	}

	// OIDC / Google / Microsoft: verify signed ID Token + nonce strictly.
	if oidcProv == nil && p == model.OAuthProviderGoogle {
		oidcProv, err = m.getOIDCProvider(ctx, p, "https://accounts.google.com")
		if err != nil {
			return OAuthIdentityResult{}, err
		}
	}
	rawIDToken, ok := tok.Extra("id_token").(string)
	if !ok || rawIDToken == "" {
		return OAuthIdentityResult{}, fmt.Errorf("%w: missing id_token", ErrOAuthExchangeFailed)
	}

	verifierCfg := &oidc.Config{ClientID: oc.ClientID}
	// Multi-tenant Microsoft /common issuer returns tenant-specific iss claim; skip issuer exact string check only for /common.
	if p == model.OAuthProviderMicrosoft && (m.cfg.Microsoft.TenantID == "" || m.cfg.Microsoft.TenantID == "common" || m.cfg.Microsoft.TenantID == "organizations" || m.cfg.Microsoft.TenantID == "consumers") {
		verifierCfg.SkipIssuerCheck = true
	}
	idToken, err := oidcProv.Verifier(verifierCfg).Verify(ctx, rawIDToken)
	if err != nil {
		return OAuthIdentityResult{}, fmt.Errorf("%w: verify id_token: %v", ErrOAuthExchangeFailed, err)
	}
	if idToken.Nonce != nonce {
		return OAuthIdentityResult{}, fmt.Errorf("%w: nonce mismatch", ErrOAuthExchangeFailed)
	}

	var claims struct {
		Sub               string `json:"sub"`
		Email             string `json:"email"`
		Name              string `json:"name"`
		PreferredUsername string `json:"preferred_username"`
	}
	if err := idToken.Claims(&claims); err != nil {
		return OAuthIdentityResult{}, fmt.Errorf("%w: parse claims: %v", ErrOAuthExchangeFailed, err)
	}
	if claims.Sub == "" {
		return OAuthIdentityResult{}, fmt.Errorf("%w: missing sub claim", ErrOAuthExchangeFailed)
	}

	suggested := claims.PreferredUsername
	if suggested == "" && claims.Email != "" {
		suggested = strings.Split(claims.Email, "@")[0]
	}
	displayName := claims.Name
	if displayName == "" {
		displayName = suggested
	}
	return OAuthIdentityResult{
		Provider:      p,
		Subject:       claims.Sub,
		Email:         claims.Email,
		DisplayName:   displayName,
		SuggestedUser: suggested,
	}, nil
}

func (m *OAuthManager) fetchGitHubIdentity(ctx context.Context, accessToken string) (OAuthIdentityResult, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/user", nil)
	if err != nil {
		return OAuthIdentityResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "flow-app")

	resp, err := m.httpClient.Do(req)
	if err != nil {
		return OAuthIdentityResult{}, fmt.Errorf("%w: github user request: %v", ErrOAuthExchangeFailed, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return OAuthIdentityResult{}, fmt.Errorf("%w: github user status %d", ErrOAuthExchangeFailed, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return OAuthIdentityResult{}, err
	}
	var ghUser struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.Unmarshal(body, &ghUser); err != nil || ghUser.ID == 0 {
		return OAuthIdentityResult{}, fmt.Errorf("%w: decode github user", ErrOAuthExchangeFailed)
	}
	displayName := ghUser.Name
	if displayName == "" {
		displayName = ghUser.Login
	}
	return OAuthIdentityResult{
		Provider:      model.OAuthProviderGitHub,
		Subject:       fmt.Sprintf("%d", ghUser.ID),
		Email:         ghUser.Email,
		DisplayName:   displayName,
		SuggestedUser: ghUser.Login,
	}, nil
}

// EncodeState serializes and HMAC-SHA256 signs an OAuthStatePayload for cookie storage.
func (m *OAuthManager) EncodeState(payload OAuthStatePayload) (string, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	b64 := base64.RawURLEncoding.EncodeToString(raw)
	sig := m.sign(b64)
	return b64 + "." + sig, nil
}

// DecodeState verifies HMAC signature and expiry of an OAuthStatePayload cookie.
func (m *OAuthManager) DecodeState(cookieVal string, now time.Time) (OAuthStatePayload, error) {
	parts := strings.Split(cookieVal, ".")
	if len(parts) != 2 {
		return OAuthStatePayload{}, ErrOAuthInvalidState
	}
	expectedSig := m.sign(parts[0])
	if !hmac.Equal([]byte(parts[1]), []byte(expectedSig)) {
		return OAuthStatePayload{}, ErrOAuthInvalidState
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return OAuthStatePayload{}, ErrOAuthInvalidState
	}
	var p OAuthStatePayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return OAuthStatePayload{}, ErrOAuthInvalidState
	}
	if now.Unix() > p.ExpiresAt {
		return OAuthStatePayload{}, ErrOAuthInvalidState
	}
	return p, nil
}

func (m *OAuthManager) sign(data string) string {
	mac := hmac.New(sha256.New, m.cfg.StateSigningSecret)
	mac.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
