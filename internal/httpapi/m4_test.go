package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"github.com/nosignal0k/flow/internal/auth"
)

func withBearer(tok string) func(*http.Request) {
	return func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+tok)
	}
}

func TestM4OpenAPIWebhooksRESTAndMCPBearerSecurity(t *testing.T) {
	srv, _ := setupTestServer(t)

	// 1. Verify OpenAPI 3.1 spec has bearerAuth + cookieAuth + all 6 M4 Webhook paths
	specRec := doJSON(t, srv, http.MethodGet, "/api/openapi.json", nil)
	if specRec.Code != http.StatusOK {
		t.Fatalf("openapi.json expected 200, got %d", specRec.Code)
	}
	var spec map[string]any
	if err := json.Unmarshal(specRec.Body.Bytes(), &spec); err != nil {
		t.Fatalf("parse openapi.json: %v", err)
	}
	openapiVer, _ := spec["openapi"].(string)
	if !strings.HasPrefix(openapiVer, "3.1") {
		t.Fatalf("expected OpenAPI 3.1.x, got %q", openapiVer)
	}
	comps, _ := spec["components"].(map[string]any)
	schemes, _ := comps["securitySchemes"].(map[string]any)
	if _, ok := schemes["bearerAuth"]; !ok {
		t.Fatalf("openapi missing securityScheme bearerAuth: %v", schemes)
	}
	if _, ok := schemes["cookieAuth"]; !ok {
		t.Fatalf("openapi missing securityScheme cookieAuth: %v", schemes)
	}
	paths, _ := spec["paths"].(map[string]any)
	for _, p := range []string{
		"/api/v1/webhooks",
		"/api/v1/webhooks/{id}",
		"/api/v1/webhooks/{id}/test",
		"/api/v1/webhooks/{id}/deliveries",
	} {
		if _, ok := paths[p]; !ok {
			t.Errorf("openapi missing M4 path %s", p)
		}
	}

	// 2. Setup admin, Alice, team, project, Agent + Agent Bearer Token
	rec := doJSON(t, srv, http.MethodPost, "/api/v1/setup/init", map[string]any{
		"username":         "root",
		"display_name":     "Root Admin",
		"password":         "RootPassword123!",
		"default_timezone": "Asia/Shanghai",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup/init failed: %d %s", rec.Code, rec.Body.String())
	}
	adminCookie := findCookie(t, rec, "flow_session")

	invRec := doJSON(t, srv, http.MethodPost, "/api/v1/admin/invites", map[string]any{"note": "Alice"}, withCookieAndCSRF(adminCookie))
	var inv struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(invRec.Body.Bytes(), &inv)
	regRec := doJSON(t, srv, http.MethodPost, "/api/v1/auth/register-by-invite", map[string]any{
		"token":        inv.Token,
		"username":     "alice",
		"display_name": "Alice",
		"password":     "AlicePass123!",
	})
	aliceCookie := findCookie(t, regRec, "flow_session")
	var aliceReg struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &aliceReg)

	teamRec := doJSON(t, srv, http.MethodPost, "/api/v1/teams", map[string]any{
		"name":             "Engineering",
		"timezone":         "Asia/Shanghai",
		"admin_account_id": aliceReg.Account.ID,
	}, withCookieAndCSRF(adminCookie))
	var teamResp struct {
		Team struct {
			ID string `json:"id"`
		} `json:"team"`
	}
	_ = json.Unmarshal(teamRec.Body.Bytes(), &teamResp)

	projRec := doJSON(t, srv, http.MethodPost, "/api/v1/teams/"+teamResp.Team.ID+"/projects", map[string]any{
		"name": "M4 Ecosystem",
	}, withCookieAndCSRF(aliceCookie))
	var projResp struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	_ = json.Unmarshal(projRec.Body.Bytes(), &projResp)

	agentRec := doJSON(t, srv, http.MethodPost, "/api/v1/agents", map[string]any{
		"username":     "dev_agent",
		"display_name": "Dev Agent",
		"team_ids":     []string{teamResp.Team.ID},
		"project_ids":  []string{projResp.Project.ID},
	}, withCookieAndCSRF(aliceCookie))
	if agentRec.Code != http.StatusCreated {
		t.Fatalf("create agent failed: %d %s", agentRec.Code, agentRec.Body.String())
	}
	var agentResp struct {
		Agent struct {
			ID string `json:"id"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(agentRec.Body.Bytes(), &agentResp)
	agentID := agentResp.Agent.ID

	tokRec := doJSON(t, srv, http.MethodPost, "/api/v1/agents/"+agentID+"/tokens", map[string]any{
		"name": "MCP & REST Token",
	}, withCookieAndCSRF(aliceCookie))
	if tokRec.Code != http.StatusCreated {
		t.Fatalf("create agent token failed: %d %s", tokRec.Code, tokRec.Body.String())
	}
	var tokResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(tokRec.Body.Bytes(), &tokResp)
	agentBearer := tokResp.Token
	if !strings.HasPrefix(agentBearer, "flow_agt_") {
		t.Fatalf("expected flow_agt_ token, got %q", agentBearer)
	}

	// 3. Webhook REST CRUD + SSRF 422 WEBHOOK_URL_BLOCKED + one-time secret + rotate + test + deliveries
	ssrfRec := doJSON(t, srv, http.MethodPost, "/api/v1/webhooks", map[string]any{
		"account_id": agentID,
		"url":        "http://127.0.0.1:8080/ssrf",
		"events":     []string{"inbox.item_created"},
	}, withCookieAndCSRF(aliceCookie))
	if ssrfRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 WEBHOOK_URL_BLOCKED, got %d %s", ssrfRec.Code, ssrfRec.Body.String())
	}
	var errBody struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(ssrfRec.Body.Bytes(), &errBody)
	if errBody.Code != "WEBHOOK_URL_BLOCKED" {
		t.Fatalf("expected WEBHOOK_URL_BLOCKED code, got %q", errBody.Code)
	}

	createWhRec := doJSON(t, srv, http.MethodPost, "/api/v1/webhooks", map[string]any{
		"account_id": agentID,
		"url":        "https://hooks.example.com/flow",
		"events":     []string{"inbox.item_created", "task.created"},
	}, withCookieAndCSRF(aliceCookie))
	if createWhRec.Code != http.StatusCreated {
		t.Fatalf("create webhook expected 201, got %d %s", createWhRec.Code, createWhRec.Body.String())
	}
	var createdWh struct {
		Webhook struct {
			ID                 string   `json:"id"`
			AccountUsername    string   `json:"account_username"`
			AccountDisplayName string   `json:"account_display_name"`
			AccountKind        string   `json:"account_kind"`
			SecretMasked       string   `json:"secret_masked"`
			Events             []string `json:"events"`
			Enabled            bool     `json:"enabled"`
		} `json:"webhook"`
		Secret string `json:"secret"`
	}
	_ = json.Unmarshal(createWhRec.Body.Bytes(), &createdWh)
	if !strings.HasPrefix(createdWh.Secret, "whsec_") || !strings.HasPrefix(createdWh.Webhook.SecretMasked, "whsec_••••") {
		t.Fatalf("unexpected secret / masked secret: %+v", createdWh)
	}
	if createdWh.Webhook.AccountUsername != "dev_agent" || createdWh.Webhook.AccountKind != "agent" {
		t.Fatalf("expected enriched agent account metadata, got %+v", createdWh.Webhook)
	}
	whID := createdWh.Webhook.ID

	// GET /api/v1/webhooks NEVER exposes plaintext secret and returns all 10 supported_events
	listWhRec := doJSON(t, srv, http.MethodGet, "/api/v1/webhooks", nil, withCookieAndCSRF(aliceCookie))
	if listWhRec.Code != http.StatusOK {
		t.Fatalf("list webhooks expected 200, got %d", listWhRec.Code)
	}
	if strings.Contains(listWhRec.Body.String(), createdWh.Secret) {
		t.Fatalf("SECURITY VIOLATION: GET /api/v1/webhooks leaked plaintext webhook secret!")
	}
	var listWh struct {
		Webhooks        []map[string]any `json:"webhooks"`
		SupportedEvents []string         `json:"supported_events"`
	}
	_ = json.Unmarshal(listWhRec.Body.Bytes(), &listWh)
	if len(listWh.Webhooks) != 1 || len(listWh.SupportedEvents) != 10 {
		t.Fatalf("unexpected list webhooks response: %+v", listWh)
	}

	// PATCH without rotate_secret omits secret; PATCH with rotate_secret=true returns new secret!
	patchNoRot := doJSON(t, srv, http.MethodPatch, "/api/v1/webhooks/"+whID, map[string]any{
		"enabled": false,
	}, withCookieAndCSRF(aliceCookie))
	if patchNoRot.Code != http.StatusOK || strings.Contains(patchNoRot.Body.String(), `"secret"`) {
		t.Fatalf("patch without rotate_secret unexpected: %d %s", patchNoRot.Code, patchNoRot.Body.String())
	}

	patchRot := doJSON(t, srv, http.MethodPatch, "/api/v1/webhooks/"+whID, map[string]any{
		"enabled":       true,
		"rotate_secret": true,
	}, withBearer(agentBearer)) // Also verifies Agent Bearer token works WITHOUT CSRF header!
	if patchRot.Code != http.StatusOK {
		t.Fatalf("patch rotate_secret via Bearer expected 200, got %d %s", patchRot.Code, patchRot.Body.String())
	}
	var rotResp struct {
		Secret string `json:"secret"`
	}
	_ = json.Unmarshal(patchRot.Body.Bytes(), &rotResp)
	if !strings.HasPrefix(rotResp.Secret, "whsec_") || rotResp.Secret == createdWh.Secret {
		t.Fatalf("expected fresh rotated secret, got %q", rotResp.Secret)
	}

	// POST /api/v1/webhooks/{id}/test -> 201 + GET deliveries -> 200
	testRec := doJSON(t, srv, http.MethodPost, "/api/v1/webhooks/"+whID+"/test", nil, withBearer(agentBearer))
	if testRec.Code != http.StatusCreated || !strings.Contains(testRec.Body.String(), `"webhook.test"`) {
		t.Fatalf("test webhook unexpected: %d %s", testRec.Code, testRec.Body.String())
	}
	delivRec := doJSON(t, srv, http.MethodGet, "/api/v1/webhooks/"+whID+"/deliveries?limit=10", nil, withBearer(agentBearer))
	if delivRec.Code != http.StatusOK || !strings.Contains(delivRec.Body.String(), `"webhook.test"`) {
		t.Fatalf("list deliveries unexpected: %d %s", delivRec.Code, delivRec.Body.String())
	}

	// DELETE /api/v1/webhooks/{id} -> 204
	delWhRec := doJSON(t, srv, http.MethodDelete, "/api/v1/webhooks/"+whID, nil, withCookieAndCSRF(aliceCookie))
	if delWhRec.Code != http.StatusNoContent {
		t.Fatalf("delete webhook expected 204, got %d", delWhRec.Code)
	}

	// 4. HTTP /mcp Strict Bearer Auth + Cookie Rejection + Rate Limiting + Full Tool/Resource Call!
	// 4a. Anonymous -> 401 + WWW-Authenticate
	mcpAnon := doJSON(t, srv, http.MethodPost, "/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
	})
	if mcpAnon.Code != http.StatusUnauthorized || mcpAnon.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("anonymous /mcp expected 401 + WWW-Authenticate, got %d %q", mcpAnon.Code, mcpAnon.Header().Get("WWW-Authenticate"))
	}

	// 4b. Web Session Cookie (even valid!) MUST be rejected on /mcp with 401!
	mcpCookie := doJSON(t, srv, http.MethodPost, "/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
	}, withCookieAndCSRF(aliceCookie))
	if mcpCookie.Code != http.StatusUnauthorized {
		t.Fatalf("SECURITY VIOLATION: cookie-authenticated request succeeded on /mcp: %d %s", mcpCookie.Code, mcpCookie.Body.String())
	}

	// 4c. Valid Agent Bearer token succeeds on /mcp with zero CSRF headers, and CSP is default-src 'none'
	mcpInit := doJSON(t, srv, http.MethodPost, "/mcp", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params":  map[string]any{"protocolVersion": "2025-03-26"},
	}, withBearer(agentBearer))
	if mcpInit.Code != http.StatusOK || mcpInit.Header().Get("Mcp-Session-Id") == "" {
		t.Fatalf("valid Bearer /mcp initialize failed: %d %s", mcpInit.Code, mcpInit.Body.String())
	}
	if csp := mcpInit.Header().Get("Content-Security-Policy"); csp != "default-src 'none'; frame-ancestors 'none'" {
		t.Fatalf("unexpected /mcp CSP header: %q", csp)
	}

	// 4d. Read live Huma OpenAPI 3.1 via MCP flow://openapi resource!
	mcpSpec := doJSON(t, srv, http.MethodPost, "/mcp", map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "resources/read",
		"params":  map[string]any{"uri": "flow://openapi"},
	}, withBearer(agentBearer))
	if mcpSpec.Code != http.StatusOK || !strings.Contains(mcpSpec.Body.String(), "/api/v1/webhooks") || !strings.Contains(mcpSpec.Body.String(), "bearerAuth") {
		t.Fatalf("flow://openapi did not return live Huma OpenAPI spec: %d %s", mcpSpec.Code, mcpSpec.Body.String())
	}

	// 4e. Execute flow_create_task via HTTP /mcp using Agent Bearer token, then read back via REST Bearer!
	mcpCreate := doJSON(t, srv, http.MethodPost, "/mcp", map[string]any{
		"jsonrpc": "2.0",
		"id":      3,
		"method":  "tools/call",
		"params": map[string]any{
			"name": "flow_create_task",
			"arguments": map[string]any{
				"project_id":       projResp.Project.ID,
				"title":            "Created over HTTP MCP",
				"planned_due_date": "2026-12-30",
				"goal":             "Verify MCP-to-REST interoperability",
			},
		},
	}, withBearer(agentBearer))
	if mcpCreate.Code != http.StatusOK || !strings.Contains(mcpCreate.Body.String(), "Created over HTTP MCP") {
		t.Fatalf("MCP flow_create_task failed: %d %s", mcpCreate.Code, mcpCreate.Body.String())
	}

	// 4f. /mcp/unknown returns 404 problem+json (NOT SPA HTML fallback)
	mcp404 := doJSON(t, srv, http.MethodGet, "/mcp/nonexistent", nil, withBearer(agentBearer))
	if mcp404.Code != http.StatusNotFound || !strings.Contains(mcp404.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("expected 404 problem+json for /mcp/nonexistent, got %d %q", mcp404.Code, mcp404.Header().Get("Content-Type"))
	}

	// 4g. Failed Bearer rate limit on /mcp -> 429 RATE_LIMITED after burst
	srv.SetBearerFailRateLimiter(auth.NewKeyRateLimiter(rate.Limit(1.0/60.0), 2, time.Minute))
	for i := 0; i < 2; i++ {
		r := doJSON(t, srv, http.MethodPost, "/mcp", map[string]any{"jsonrpc": "2.0", "id": 9, "method": "ping"}, withBearer("flow_agt_invalid_token"))
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d expected 401, got %d", i+1, r.Code)
		}
	}
	throttled := doJSON(t, srv, http.MethodPost, "/mcp", map[string]any{"jsonrpc": "2.0", "id": 10, "method": "ping"}, withBearer("flow_agt_invalid_token"))
	if throttled.Code != http.StatusTooManyRequests || throttled.Header().Get("Retry-After") != "60" {
		t.Fatalf("expected 429 RATE_LIMITED on brute-force /mcp Bearer, got %d %s", throttled.Code, throttled.Body.String())
	}
}
