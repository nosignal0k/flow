package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func doRawJSON(t *testing.T, srv http.Handler, method, path string, raw []byte, opts ...func(*http.Request)) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.RemoteAddr = "198.51.100.20:54321"
	req.Header.Set("Content-Type", "application/json")
	for _, fn := range opts {
		fn(req)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func TestM5BackupRESTExportAndSetupRestoreRoundTrip(t *testing.T) {
	srvA, _ := setupTestServer(t)

	// 1. OpenAPI 3.1 includes all M5 backup/restore endpoints
	specRec := doJSON(t, srvA, http.MethodGet, "/api/openapi.json", nil)
	if specRec.Code != http.StatusOK {
		t.Fatalf("openapi.json expected 200, got %d", specRec.Code)
	}
	var spec map[string]any
	_ = json.Unmarshal(specRec.Body.Bytes(), &spec)
	paths, _ := spec["paths"].(map[string]any)
	for _, p := range []string{
		"/api/v1/admin/backup/summary",
		"/api/v1/admin/backup/export",
		"/api/v1/setup/restore",
	} {
		if _, ok := paths[p]; !ok {
			t.Errorf("openapi missing M5 path %s", p)
		}
	}

	// 2. Initialize srvA, invite Alice, create team/project/agent/token/task/webhook
	initRec := doJSON(t, srvA, http.MethodPost, "/api/v1/setup/init", map[string]any{
		"username":         "root",
		"display_name":     "Root Admin",
		"password":         "RootPassword123!",
		"default_timezone": "Asia/Shanghai",
	})
	if initRec.Code != http.StatusCreated {
		t.Fatalf("setup/init failed: %d %s", initRec.Code, initRec.Body.String())
	}
	adminCookie := findCookie(t, initRec, "flow_session")

	invRec := doJSON(t, srvA, http.MethodPost, "/api/v1/admin/invites", map[string]any{"note": "Alice"}, withCookieAndCSRF(adminCookie))
	var inv struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(invRec.Body.Bytes(), &inv)
	regRec := doJSON(t, srvA, http.MethodPost, "/api/v1/auth/register-by-invite", map[string]any{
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

	teamRec := doJSON(t, srvA, http.MethodPost, "/api/v1/teams", map[string]any{
		"name":             "BackupTeam",
		"timezone":         "Asia/Shanghai",
		"admin_account_id": aliceReg.Account.ID,
	}, withCookieAndCSRF(adminCookie))
	var teamResp struct {
		Team struct {
			ID string `json:"id"`
		} `json:"team"`
	}
	_ = json.Unmarshal(teamRec.Body.Bytes(), &teamResp)

	projRec := doJSON(t, srvA, http.MethodPost, "/api/v1/teams/"+teamResp.Team.ID+"/projects", map[string]any{
		"name": "BackupProject",
	}, withCookieAndCSRF(aliceCookie))
	var projResp struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	_ = json.Unmarshal(projRec.Body.Bytes(), &projResp)

	agentRec := doJSON(t, srvA, http.MethodPost, "/api/v1/agents", map[string]any{
		"username":     "restore_bot",
		"display_name": "Restore Bot",
		"team_ids":     []string{teamResp.Team.ID},
		"project_ids":  []string{projResp.Project.ID},
	}, withCookieAndCSRF(aliceCookie))
	var agentResp struct {
		Agent struct {
			ID string `json:"id"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(agentRec.Body.Bytes(), &agentResp)

	tokRec := doJSON(t, srvA, http.MethodPost, "/api/v1/agents/"+agentResp.Agent.ID+"/tokens", map[string]any{
		"name": "Restore Agent Token",
	}, withCookieAndCSRF(aliceCookie))
	var tokResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(tokRec.Body.Bytes(), &tokResp)
	agentBearer := tokResp.Token

	taskRec := doJSON(t, srvA, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id":       projResp.Project.ID,
		"title":            "HTTP Cold Migration Task",
		"owner_id":         agentResp.Agent.ID,
		"planned_due_date": "2026-12-30",
		"goal":             "Survive server rebuild",
	}, withCookieAndCSRF(aliceCookie))
	if taskRec.Code != http.StatusCreated {
		t.Fatalf("create task failed: %d %s", taskRec.Code, taskRec.Body.String())
	}

	whRec := doJSON(t, srvA, http.MethodPost, "/api/v1/webhooks", map[string]any{
		"account_id": agentResp.Agent.ID,
		"url":        "https://hooks.example.com/m5",
		"events":     []string{"inbox.item_created"},
	}, withCookieAndCSRF(aliceCookie))
	if whRec.Code != http.StatusCreated {
		t.Fatalf("create webhook failed: %d %s", whRec.Code, whRec.Body.String())
	}

	// 3. Non-admin gets 403 on summary & export
	if rec := doJSON(t, srvA, http.MethodGet, "/api/v1/admin/backup/summary", nil, withCookieAndCSRF(aliceCookie)); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin backup summary expected 403, got %d", rec.Code)
	}
	if rec := doJSON(t, srvA, http.MethodPost, "/api/v1/admin/backup/export", map[string]any{"mode": "redacted"}, withCookieAndCSRF(aliceCookie)); rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin backup export expected 403, got %d", rec.Code)
	}

	// 4. Global Admin gets live summary
	sumRec := doJSON(t, srvA, http.MethodGet, "/api/v1/admin/backup/summary", nil, withCookieAndCSRF(adminCookie))
	if sumRec.Code != http.StatusOK {
		t.Fatalf("admin backup summary expected 200, got %d %s", sumRec.Code, sumRec.Body.String())
	}
	var sumBody struct {
		Format        string `json:"format"`
		FormatVersion int    `json:"format_version"`
		Counts        struct {
			Accounts int `json:"accounts"`
			Tasks    int `json:"tasks"`
			Webhooks int `json:"webhooks"`
		} `json:"counts"`
	}
	_ = json.Unmarshal(sumRec.Body.Bytes(), &sumBody)
	if sumBody.Format != "flow-backup" || sumBody.FormatVersion != 1 || sumBody.Counts.Accounts != 3 || sumBody.Counts.Tasks != 1 || sumBody.Counts.Webhooks != 1 {
		t.Fatalf("unexpected backup summary: %+v", sumBody)
	}

	// 5. Full export requires current_password re-auth!
	badExport := doJSON(t, srvA, http.MethodPost, "/api/v1/admin/backup/export", map[string]any{
		"mode":             "full",
		"current_password": "wrong-password",
	}, withCookieAndCSRF(adminCookie))
	if badExport.Code != http.StatusUnauthorized || !strings.Contains(badExport.Body.String(), `"INVALID_CREDENTIALS"`) {
		t.Fatalf("wrong password full export expected 401 INVALID_CREDENTIALS, got %d %s", badExport.Code, badExport.Body.String())
	}

	// Redacted export succeeds without password
	redactedRec := doJSON(t, srvA, http.MethodPost, "/api/v1/admin/backup/export", map[string]any{
		"mode": "redacted",
	}, withCookieAndCSRF(adminCookie))
	if redactedRec.Code != http.StatusOK || !strings.Contains(redactedRec.Header().Get("Content-Disposition"), "flow-backup-redacted-") || redactedRec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("redacted export headers unexpected: code=%d cd=%q cc=%q", redactedRec.Code, redactedRec.Header().Get("Content-Disposition"), redactedRec.Header().Get("Cache-Control"))
	}

	// Full export with omitted mode defaults to "full" and succeeds with valid current_password
	defaultModeRec := doJSON(t, srvA, http.MethodPost, "/api/v1/admin/backup/export", map[string]any{
		"current_password": "RootPassword123!",
	}, withCookieAndCSRF(adminCookie))
	if defaultModeRec.Code != http.StatusOK || !strings.Contains(defaultModeRec.Header().Get("Content-Disposition"), "flow-backup-full-") {
		t.Fatalf("default mode full export unexpected: code=%d cd=%q body=%s", defaultModeRec.Code, defaultModeRec.Header().Get("Content-Disposition"), defaultModeRec.Body.String())
	}

	// Full export succeeds with explicit mode=full and valid current_password
	fullRec := doJSON(t, srvA, http.MethodPost, "/api/v1/admin/backup/export", map[string]any{
		"mode":             "full",
		"current_password": "RootPassword123!",
	}, withCookieAndCSRF(adminCookie))
	if fullRec.Code != http.StatusOK || !strings.Contains(fullRec.Header().Get("Content-Disposition"), "flow-backup-full-") || fullRec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("full export headers unexpected: code=%d cd=%q cc=%q body=%s", fullRec.Code, fullRec.Header().Get("Content-Disposition"), fullRec.Header().Get("Cache-Control"), fullRec.Body.String())
	}
	fullJSON := fullRec.Body.Bytes()

	// 6. Spin up a brand-new uninitialized server srvB
	srvB, _ := setupTestServer(t)

	// 6a. Redacted backup rejected -> 422 BACKUP_REDACTED_NOT_RESTORABLE
	redRestore := doRawJSON(t, srvB, http.MethodPost, "/api/v1/setup/restore", redactedRec.Body.Bytes())
	if redRestore.Code != http.StatusUnprocessableEntity || !strings.Contains(redRestore.Body.String(), `"BACKUP_REDACTED_NOT_RESTORABLE"`) {
		t.Fatalf("redacted restore expected 422 BACKUP_REDACTED_NOT_RESTORABLE, got %d %s", redRestore.Code, redRestore.Body.String())
	}

	// 6b. Tampered checksum rejected -> 422 BACKUP_CHECKSUM_MISMATCH
	tampered := bytes.Replace(fullJSON, []byte("Survive server rebuild"), []byte("Tampered goal"), 1)
	tampRestore := doRawJSON(t, srvB, http.MethodPost, "/api/v1/setup/restore", tampered)
	if tampRestore.Code != http.StatusUnprocessableEntity || !strings.Contains(tampRestore.Body.String(), `"BACKUP_CHECKSUM_MISMATCH"`) {
		t.Fatalf("tampered restore expected 422 BACKUP_CHECKSUM_MISMATCH, got %d %s", tampRestore.Code, tampRestore.Body.String())
	}

	// 6c. Valid full backup restores atomically -> 200 { restored: true, ... }
	okRestore := doRawJSON(t, srvB, http.MethodPost, "/api/v1/setup/restore", fullJSON)
	if okRestore.Code != http.StatusOK {
		t.Fatalf("full restore expected 200, got %d %s", okRestore.Code, okRestore.Body.String())
	}
	var restoreResp struct {
		Restored      bool `json:"restored"`
		FormatVersion int  `json:"format_version"`
		Counts        struct {
			Accounts int `json:"accounts"`
			Tasks    int `json:"tasks"`
			Webhooks int `json:"webhooks"`
		} `json:"counts"`
	}
	_ = json.Unmarshal(okRestore.Body.Bytes(), &restoreResp)
	if !restoreResp.Restored || restoreResp.FormatVersion != 1 || restoreResp.Counts.Accounts != 3 || restoreResp.Counts.Tasks != 1 || restoreResp.Counts.Webhooks != 1 {
		t.Fatalf("unexpected restore response: %+v", restoreResp)
	}

	// 6d. Post-init lock: calling /api/v1/setup/restore again -> 409 INSTANCE_ALREADY_INITIALIZED!
	lockRec := doRawJSON(t, srvB, http.MethodPost, "/api/v1/setup/restore", fullJSON)
	if lockRec.Code != http.StatusConflict || !strings.Contains(lockRec.Body.String(), `"INSTANCE_ALREADY_INITIALIZED"`) {
		t.Fatalf("second restore expected 409 INSTANCE_ALREADY_INITIALIZED, got %d %s", lockRec.Code, lockRec.Body.String())
	}

	// 7. Verify credentials & Agent Bearer token work seamlessly on srvB!
	loginRec := doJSON(t, srvB, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"identifier": "root",
		"password":   "RootPassword123!",
	})
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login on restored srvB failed: %d %s", loginRec.Code, loginRec.Body.String())
	}

	meAgentRec := doJSON(t, srvB, http.MethodGet, "/api/v1/auth/me", nil, withBearer(agentBearer))
	if meAgentRec.Code != http.StatusOK || !strings.Contains(meAgentRec.Body.String(), `"restore_bot"`) {
		t.Fatalf("agent Bearer token auth on restored srvB failed: %d %s", meAgentRec.Code, meAgentRec.Body.String())
	}

	mcpRec := doJSON(t, srvB, http.MethodPost, "/mcp", map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "flow_search_tasks",
			"arguments": map[string]any{"q": "Cold Migration"},
		},
	}, withBearer(agentBearer))
	if mcpRec.Code != http.StatusOK || !strings.Contains(mcpRec.Body.String(), "HTTP Cold Migration Task") {
		t.Fatalf("MCP search on restored srvB failed: %d %s", mcpRec.Code, mcpRec.Body.String())
	}
}
