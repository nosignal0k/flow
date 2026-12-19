package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/httpapi"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/store/memstore"
)

type mockOAuth struct {
	*auth.OAuthManager
	identity auth.OAuthIdentityResult
}

func (m *mockOAuth) AuthCodeURL(_ context.Context, p model.OAuthProvider, state, _, _ string) (string, error) {
	return "https://idp.test/authorize?state=" + state + "&provider=" + string(p), nil
}

func (m *mockOAuth) Exchange(_ context.Context, p model.OAuthProvider, _, _, _ string) (auth.OAuthIdentityResult, error) {
	res := m.identity
	res.Provider = p
	return res, nil
}

func setupTestServer(t *testing.T) (*httpapi.Server, *mockOAuth) {
	t.Helper()
	cfg := config.Config{
		PublicURL:          "http://example.com",
		DefaultTimezone:    "Asia/Shanghai",
		SessionCookieName:  "flow_session",
		SessionTTL:         24 * time.Hour,
		TrustedProxies:     []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")},
		StateSigningSecret: []byte("httpapi-test-secret-key-32-bytes"),
		GitHub: config.OAuthProviderConfig{
			DisplayName:  "GitHub",
			ClientID:     "gh-id",
			ClientSecret: "gh-secret",
		},
	}
	mo := &mockOAuth{OAuthManager: auth.NewOAuthManager(cfg)}
	svc := service.New(memstore.New(), cfg, mo)
	srv := httpapi.NewServer(svc, cfg, nil)
	return srv, mo
}

func doJSON(t *testing.T, srv http.Handler, method, path string, body any, opts ...func(*http.Request)) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode json: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.RemoteAddr = "198.51.100.10:12345"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, fn := range opts {
		fn(req)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func withCookieAndCSRF(c *http.Cookie) func(*http.Request) {
	return func(r *http.Request) {
		r.AddCookie(c)
		r.Header.Set("X-Flow-CSRF", "1")
		r.Header.Set("Origin", "http://example.com")
	}
}

func findCookie(t *testing.T, rec *httptest.ResponseRecorder, name string) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("cookie %q not found in response", name)
	return nil
}

func TestOpenAPIHealthAndSecurityHeaders(t *testing.T) {
	srv, _ := setupTestServer(t)

	// Health endpoint & security headers
	rec := doJSON(t, srv, http.MethodGet, "/api/v1/health", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("health expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing security headers: %v", rec.Header())
	}
	if !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("missing strict CSP: %s", rec.Header().Get("Content-Security-Policy"))
	}

	// OpenAPI 3.1 spec served at /api/openapi.json
	specRec := doJSON(t, srv, http.MethodGet, "/api/openapi.json", nil)
	if specRec.Code != http.StatusOK {
		t.Fatalf("openapi.json expected 200, got %d", specRec.Code)
	}
	var spec map[string]any
	if err := json.Unmarshal(specRec.Body.Bytes(), &spec); err != nil {
		t.Fatalf("invalid openapi json: %v", err)
	}
	if spec["openapi"] != "3.1.0" {
		t.Fatalf("expected OpenAPI 3.1.0, got %v", spec["openapi"])
	}
	paths, _ := spec["paths"].(map[string]any)
	for _, requiredPath := range []string{
		"/api/v1/setup/status",
		"/api/v1/setup/init",
		"/api/v1/auth/login",
		"/api/v1/auth/me",
		"/api/v1/admin/invites",
		"/api/v1/teams",
		"/api/v1/agents",
	} {
		if _, ok := paths[requiredPath]; !ok {
			t.Errorf("openapi spec missing path %s", requiredPath)
		}
	}

	// Docs endpoint serves HTML
	docsRec := doJSON(t, srv, http.MethodGet, "/api/docs", nil)
	if docsRec.Code != http.StatusOK {
		t.Fatalf("/api/docs expected 200, got %d", docsRec.Code)
	}
}

func TestEndToEndM1AuthCSRFBearerAndOrgAPI(t *testing.T) {
	srv, mo := setupTestServer(t)

	// 1. Setup status -> initialized=false, GitHub provider advertised
	rec := doJSON(t, srv, http.MethodGet, "/api/v1/setup/status", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"initialized":false`) || !strings.Contains(rec.Body.String(), `"github"`) {
		t.Fatalf("unexpected setup status: %d %s", rec.Code, rec.Body.String())
	}

	// 2. Initialize instance behind trusted proxy with HTTPS -> sets HttpOnly + SameSite=Lax + Secure cookie
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/setup/init", map[string]any{
		"username":         "root",
		"display_name":     "Root Admin",
		"email":            "root@example.com",
		"password":         "RootPassword123!",
		"default_timezone": "Asia/Shanghai",
		"locale":           "zh-CN",
	}, func(r *http.Request) {
		r.RemoteAddr = "127.0.0.1:4444"
		r.Header.Set("X-Forwarded-Proto", "https")
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup/init expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	adminCookie := findCookie(t, rec, "flow_session")
	if !adminCookie.HttpOnly || adminCookie.SameSite != http.SameSiteLaxMode || !adminCookie.Secure {
		t.Fatalf("unexpected cookie attributes: %+v", adminCookie)
	}

	// 3. CSRF enforcement: mutating cookie request WITHOUT X-Flow-CSRF MUST fail 403!
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/admin/invites", map[string]any{"note": "no csrf"}, func(r *http.Request) {
		r.AddCookie(adminCookie)
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 missing CSRF header, got %d: %s", rec.Code, rec.Body.String())
	}

	// Cross-site Origin header MUST fail 403 even with X-Flow-CSRF!
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/admin/invites", map[string]any{"note": "bad origin"}, func(r *http.Request) {
		r.AddCookie(adminCookie)
		r.Header.Set("X-Flow-CSRF", "1")
		r.Header.Set("Origin", "https://evil.attacker")
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 cross-site origin, got %d: %s", rec.Code, rec.Body.String())
	}

	// 4. Create invite WITH CSRF header -> 201
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/admin/invites", map[string]any{"note": "Welcome Bob"}, withCookieAndCSRF(adminCookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create invite expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var invResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &invResp)
	if !strings.HasPrefix(invResp.Token, "flow_inv_") {
		t.Fatalf("unexpected invite token: %q", invResp.Token)
	}

	// Public validate invite
	rec = doJSON(t, srv, http.MethodGet, "/api/v1/invites/"+invResp.Token, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"valid":true`) {
		t.Fatalf("validate invite failed: %d %s", rec.Code, rec.Body.String())
	}

	// Register Bob using invite
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/auth/register-by-invite", map[string]any{
		"token":        invResp.Token,
		"username":     "bob",
		"display_name": "Bob",
		"password":     "BobPassword123!",
		"locale":       "en-US",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("register-by-invite expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	bobCookie := findCookie(t, rec, "flow_session")
	var regResp struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &regResp)

	// 5. Personal Bearer API Token works WITHOUT CSRF header and revokes immediately
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/auth/me/tokens", map[string]any{"name": "CLI"}, withCookieAndCSRF(bobCookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create personal token expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var patResp struct {
		APIToken struct {
			ID string `json:"id"`
		} `json:"api_token"`
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &patResp)

	// Use Bearer token on mutating PATCH /api/v1/auth/me (no cookie, no CSRF header needed!)
	rec = doJSON(t, srv, http.MethodPatch, "/api/v1/auth/me", map[string]any{"theme": "dark", "locale": "en-US"}, func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+patResp.Token)
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"theme":"dark"`) {
		t.Fatalf("bearer PATCH /auth/me failed: %d %s", rec.Code, rec.Body.String())
	}

	// Revoke token -> immediate 401
	rec = doJSON(t, srv, http.MethodDelete, "/api/v1/auth/me/tokens/"+patResp.APIToken.ID, nil, withCookieAndCSRF(bobCookie))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("revoke personal token expected 204, got %d", rec.Code)
	}
	rec = doJSON(t, srv, http.MethodGet, "/api/v1/auth/me", nil, func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+patResp.Token)
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked bearer token must return 401, got %d", rec.Code)
	}

	// 6. Teams, Projects, Agents
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/teams", map[string]any{
		"name":             "Engineering",
		"timezone":         "Asia/Shanghai",
		"admin_account_id": regResp.Account.ID,
	}, withCookieAndCSRF(adminCookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create team expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var teamResp struct {
		Team struct {
			ID string `json:"id"`
		} `json:"team"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &teamResp)

	// Bob (Team Admin) creates a project
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/teams/"+teamResp.Team.ID+"/projects", map[string]any{
		"name": "Flow V1",
	}, withCookieAndCSRF(bobCookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var projResp struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &projResp)

	// Root creates an Agent; Bob (Team Admin) adds it to team & project, CANNOT globally disable it, CAN remove from team
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/agents", map[string]any{
		"username":     "root_agent",
		"display_name": "Root Agent",
	}, withCookieAndCSRF(adminCookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create agent expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var agentResp struct {
		Agent struct {
			ID string `json:"id"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &agentResp)

	// Adding agent to project BEFORE team MUST fail with 422 NOT_TEAM_MEMBER
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/projects/"+projResp.Project.ID+"/members", map[string]any{
		"account_id": agentResp.Agent.ID,
	}, withCookieAndCSRF(bobCookie))
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"NOT_TEAM_MEMBER"`) {
		t.Fatalf("expected 422 NOT_TEAM_MEMBER, got %d: %s", rec.Code, rec.Body.String())
	}

	// Add agent to team, then to project
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/teams/"+teamResp.Team.ID+"/members", map[string]any{
		"account_id": agentResp.Agent.ID,
	}, withCookieAndCSRF(bobCookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("add team member expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/projects/"+projResp.Project.ID+"/members", map[string]any{
		"account_id": agentResp.Agent.ID,
	}, withCookieAndCSRF(bobCookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("add project member expected 201, got %d: %s", rec.Code, rec.Body.String())
	}

	// Issue Agent Bearer token and verify Agent can call GET /api/v1/auth/me
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/agents/"+agentResp.Agent.ID+"/tokens", map[string]any{
		"name": "MCP",
	}, withCookieAndCSRF(adminCookie))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create agent token expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var agtTokResp struct {
		APIToken struct {
			ID string `json:"id"`
		} `json:"api_token"`
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &agtTokResp)
	rec = doJSON(t, srv, http.MethodGet, "/api/v1/auth/me", nil, func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+agtTokResp.Token)
	})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"kind":"agent"`) {
		t.Fatalf("agent bearer /auth/me failed: %d %s", rec.Code, rec.Body.String())
	}

	// Bob (Team Admin, not owner) CANNOT globally disable Root's Agent -> 403
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/agents/"+agentResp.Agent.ID+"/disable", nil, withCookieAndCSRF(bobCookie))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("team admin disabling another user's agent must be 403, got %d", rec.Code)
	}
	// Bob CAN remove Root's Agent from Bob's team -> 204
	rec = doJSON(t, srv, http.MethodDelete, "/api/v1/teams/"+teamResp.Team.ID+"/members/"+agentResp.Agent.ID, nil, withCookieAndCSRF(bobCookie))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("remove agent from team expected 204, got %d", rec.Code)
	}

	// Root (owner/Global Admin) disables then re-enables Agent
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/agents/"+agentResp.Agent.ID+"/disable", nil, withCookieAndCSRF(adminCookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"disabled"`) {
		t.Fatalf("owner disable agent failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/agents/"+agentResp.Agent.ID+"/enable", nil, withCookieAndCSRF(adminCookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"active"`) {
		t.Fatalf("owner enable agent failed: %d %s", rec.Code, rec.Body.String())
	}

	// Global Admin reads security audit logs; non-admin gets 403
	rec = doJSON(t, srv, http.MethodGet, "/api/v1/admin/audit-logs?limit=20", nil, withCookieAndCSRF(adminCookie))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"setup.initialized"`) {
		t.Fatalf("admin audit-logs failed: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, srv, http.MethodGet, "/api/v1/admin/audit-logs", nil, withCookieAndCSRF(bobCookie))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin audit-logs expected 403, got %d", rec.Code)
	}

	// Setup restore init-only lock rejects already-initialized instance with 409 INSTANCE_ALREADY_INITIALIZED
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/setup/restore", map[string]any{})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"INSTANCE_ALREADY_INITIALIZED"`) {
		t.Fatalf("setup/restore on initialized instance expected 409 INSTANCE_ALREADY_INITIALIZED, got %d: %s", rec.Code, rec.Body.String())
	}

	// Logout revokes Bob's session immediately
	rec = doJSON(t, srv, http.MethodPost, "/api/v1/auth/logout", nil, withCookieAndCSRF(bobCookie))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout expected 204, got %d", rec.Code)
	}
	rec = doJSON(t, srv, http.MethodGet, "/api/v1/auth/me", nil, withCookieAndCSRF(bobCookie))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("logged-out session must return 401, got %d", rec.Code)
	}

	// OAuth HTTP flow anti-account-takeover test (unlinked GitHub user with root@example.com)
	mo.identity = auth.OAuthIdentityResult{
		Subject:       "99999",
		Email:         "root@example.com",
		DisplayName:   "Evil GH",
		SuggestedUser: "evilgh",
	}
	startRec := doJSON(t, srv, http.MethodGet, "/api/v1/auth/oauth/github/start?mode=login", nil)
	if startRec.Code != http.StatusFound {
		t.Fatalf("oauth start expected 302, got %d", startRec.Code)
	}
	stateCookie := findCookie(t, startRec, auth.OAuthStateCookieName)
	loc := startRec.Header().Get("Location")
	stateParam := ""
	for _, kv := range strings.Split(strings.SplitN(loc, "?", 2)[1], "&") {
		p := strings.SplitN(kv, "=", 2)
		if p[0] == "state" {
			stateParam = p[1]
		}
	}
	cbRec := doJSON(t, srv, http.MethodGet, "/api/v1/auth/oauth/github/callback?code=abc&state="+stateParam, nil, func(r *http.Request) {
		r.AddCookie(stateCookie)
	})
	if cbRec.Code != http.StatusFound || cbRec.Header().Get("Location") != "/login?error=oauth_not_linked" {
		t.Fatalf("expected no-auto-merge redirect /login?error=oauth_not_linked, got %d loc=%s", cbRec.Code, cbRec.Header().Get("Location"))
	}

	// 7. Failed Bearer token auth is rate-limited per IP (429 RATE_LIMITED) while valid Bearer tokens stay unthrottled!
	srv.SetBearerFailRateLimiter(auth.NewKeyRateLimiter(rate.Every(time.Hour), 2, time.Minute))
	for i := 0; i < 2; i++ {
		r := doJSON(t, srv, http.MethodGet, "/api/v1/auth/me", nil, func(req *http.Request) {
			req.Header.Set("Authorization", "Bearer flow_agt_invalid_attempt")
		})
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("invalid bearer attempt %d expected 401, got %d", i+1, r.Code)
		}
	}
	rlBearer := doJSON(t, srv, http.MethodGet, "/api/v1/auth/me", nil, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer flow_agt_invalid_attempt")
	})
	if rlBearer.Code != http.StatusTooManyRequests || !strings.Contains(rlBearer.Body.String(), `"RATE_LIMITED"`) {
		t.Fatalf("expected 429 RATE_LIMITED on failed bearer burst, got %d: %s", rlBearer.Code, rlBearer.Body.String())
	}
	// Issue a fresh valid Agent token and confirm same IP is NOT throttled for valid Bearer auth!
	freshTokRec := doJSON(t, srv, http.MethodPost, "/api/v1/agents/"+agentResp.Agent.ID+"/tokens", map[string]any{
		"name": "ValidAfterFailBurst",
	}, withCookieAndCSRF(adminCookie))
	if freshTokRec.Code != http.StatusCreated {
		t.Fatalf("create fresh agent token failed: %d %s", freshTokRec.Code, freshTokRec.Body.String())
	}
	var freshTok struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(freshTokRec.Body.Bytes(), &freshTok)
	validBearerRec := doJSON(t, srv, http.MethodGet, "/api/v1/auth/me", nil, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+freshTok.Token)
	})
	if validBearerRec.Code != http.StatusOK {
		t.Fatalf("valid bearer token must stay unthrottled, got %d: %s", validBearerRec.Code, validBearerRec.Body.String())
	}

	// Unknown invite on register-by-invite returns 404 INVITE_INVALID
	badInvRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/register-by-invite", map[string]any{
		"token":        "flow_inv_unknown",
		"username":     "nobody",
		"display_name": "Nobody",
		"password":     "StrongPass123!",
	})
	if badInvRec.Code != http.StatusNotFound || !strings.Contains(badInvRec.Body.String(), `"INVITE_INVALID"`) {
		t.Fatalf("unknown invite register expected 404 INVITE_INVALID, got %d: %s", badInvRec.Code, badInvRec.Body.String())
	}

	// OAuth IdP ?error=access_denied during mode=bind redirects to /settings?oauth=oauth_failed
	bindStartRec := doJSON(t, srv, http.MethodGet, "/api/v1/auth/oauth/github/start?mode=bind", nil, func(req *http.Request) {
		req.AddCookie(adminCookie)
	})
	if bindStartRec.Code != http.StatusFound {
		t.Fatalf("oauth bind start expected 302, got %d", bindStartRec.Code)
	}
	bindStateCookie := findCookie(t, bindStartRec, auth.OAuthStateCookieName)
	bindErrRec := doJSON(t, srv, http.MethodGet, "/api/v1/auth/oauth/github/callback?error=access_denied", nil, func(req *http.Request) {
		req.AddCookie(bindStateCookie)
	})
	if bindErrRec.Code != http.StatusFound || bindErrRec.Header().Get("Location") != "/settings?oauth=oauth_failed" {
		t.Fatalf("expected bind error redirect /settings?oauth=oauth_failed, got %d loc=%s", bindErrRec.Code, bindErrRec.Header().Get("Location"))
	}

	// 8. Rate limiting on login
	srv.SetAuthRateLimiter(auth.NewKeyRateLimiter(rate.Every(time.Hour), 2, time.Minute))
	for i := 0; i < 2; i++ {
		r := doJSON(t, srv, http.MethodPost, "/api/v1/auth/login", map[string]any{"identifier": "root", "password": "wrong"})
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d expected 401, got %d", i+1, r.Code)
		}
	}
	rlRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/login", map[string]any{"identifier": "root", "password": "wrong"})
	if rlRec.Code != http.StatusTooManyRequests || !strings.Contains(rlRec.Body.String(), `"RATE_LIMITED"`) {
		t.Fatalf("expected 429 RATE_LIMITED, got %d: %s", rlRec.Code, rlRec.Body.String())
	}
}
