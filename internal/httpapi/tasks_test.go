package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestM2TasksOpenAPIAndEndToEndHTTPWorkflow(t *testing.T) {
	srv, _ := setupTestServer(t)

	// 1. Verify OpenAPI 3.1 includes all M2 paths
	specRec := doJSON(t, srv, http.MethodGet, "/api/openapi.json", nil)
	if specRec.Code != http.StatusOK {
		t.Fatalf("openapi.json expected 200, got %d", specRec.Code)
	}
	var spec map[string]any
	_ = json.Unmarshal(specRec.Body.Bytes(), &spec)
	paths, _ := spec["paths"].(map[string]any)
	for _, p := range []string{
		"/api/v1/tasks",
		"/api/v1/tasks/search",
		"/api/v1/tasks/timeline",
		"/api/v1/tasks/{id}",
		"/api/v1/tasks/{id}/checklist",
		"/api/v1/tasks/{id}/checklist/{item_id}",
		"/api/v1/tasks/{id}/members",
		"/api/v1/tasks/{id}/members/{account_id}",
		"/api/v1/tasks/{id}/pause",
		"/api/v1/tasks/{id}/resume",
		"/api/v1/tasks/{id}/complete",
		"/api/v1/tasks/{id}/cancel",
		"/api/v1/tasks/{id}/messages",
	} {
		if _, ok := paths[p]; !ok {
			t.Errorf("openapi spec missing M2 path %s", p)
		}
	}

	// 2. Setup admin, invite Alice, create team + project + Agent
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
		"name":             "Product",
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
		"name": "M2 Board",
	}, withCookieAndCSRF(aliceCookie))
	var projResp struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	_ = json.Unmarshal(projRec.Body.Bytes(), &projResp)

	// Alice creates an Agent in her team + project and issues a Bearer token
	agRec := doJSON(t, srv, http.MethodPost, "/api/v1/agents", map[string]any{
		"username":     "qa_bot",
		"display_name": "QA Bot",
		"team_ids":     []string{teamResp.Team.ID},
		"project_ids":  []string{projResp.Project.ID},
	}, withCookieAndCSRF(aliceCookie))
	if agRec.Code != http.StatusCreated {
		t.Fatalf("create agent failed: %d %s", agRec.Code, agRec.Body.String())
	}
	var agResp struct {
		Agent struct {
			ID string `json:"id"`
		} `json:"agent"`
	}
	_ = json.Unmarshal(agRec.Body.Bytes(), &agResp)

	tokRec := doJSON(t, srv, http.MethodPost, "/api/v1/agents/"+agResp.Agent.ID+"/tokens", map[string]any{"name": "API"}, withCookieAndCSRF(aliceCookie))
	var tokResp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(tokRec.Body.Bytes(), &tokResp)
	withAgentBearer := func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+tokResp.Token)
	}

	// 3. Alice creates a task assigned to QA Bot (Agent)
	createRec := doJSON(t, srv, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id":         projResp.Project.ID,
		"title":              "Ship Kanban View",
		"priority":           "P0",
		"owner_id":           agResp.Agent.ID,
		"planned_start_date": "2099-01-10",
		"planned_due_date":   "2099-01-20",
		"goal":               "Ship 6-column Kanban view",
		"custom_fields":      []map[string]string{{"key": "Release", "value": "M2"}},
	}, withCookieAndCSRF(aliceCookie))
	if createRec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/tasks failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		Task struct {
			ID         string `json:"id"`
			Status     string `json:"status"`
			ViewerRole string `json:"viewer_role"`
			CardColor  string `json:"card_color"`
		} `json:"task"`
	}
	_ = json.Unmarshal(createRec.Body.Bytes(), &created)
	if created.Task.Status != "unstarted" || created.Task.ViewerRole != "creator" || created.Task.CardColor != "green" {
		t.Fatalf("unexpected created task: %+v", created.Task)
	}

	// 4. QA Bot (Agent via Bearer Token) updates custom_fields and adds/toggles/deletes checklist!
	patchRec := doJSON(t, srv, http.MethodPatch, "/api/v1/tasks/"+created.Task.ID, map[string]any{
		"custom_fields": []map[string]string{{"key": "Release", "value": "M2.1"}},
	}, withAgentBearer)
	if patchRec.Code != http.StatusOK || !strings.Contains(patchRec.Body.String(), `"M2.1"`) {
		t.Fatalf("agent PATCH custom_fields failed: %d %s", patchRec.Code, patchRec.Body.String())
	}

	clRec := doJSON(t, srv, http.MethodPost, "/api/v1/tasks/"+created.Task.ID+"/checklist", map[string]any{
		"title": "Verify 4-field card face",
	}, withAgentBearer)
	if clRec.Code != http.StatusCreated {
		t.Fatalf("agent POST checklist failed: %d %s", clRec.Code, clRec.Body.String())
	}
	var clItem struct {
		Item struct {
			ID string `json:"id"`
		} `json:"item"`
	}
	_ = json.Unmarshal(clRec.Body.Bytes(), &clItem)

	toggleRec := doJSON(t, srv, http.MethodPatch, "/api/v1/tasks/"+created.Task.ID+"/checklist/"+clItem.Item.ID, map[string]any{
		"checked": true,
	}, withAgentBearer)
	if toggleRec.Code != http.StatusOK || !strings.Contains(toggleRec.Body.String(), `"checked":true`) {
		t.Fatalf("agent PATCH checklist failed: %d %s", toggleRec.Code, toggleRec.Body.String())
	}

	delClRec := doJSON(t, srv, http.MethodDelete, "/api/v1/tasks/"+created.Task.ID+"/checklist/"+clItem.Item.ID, nil, withAgentBearer)
	if delClRec.Code != http.StatusNoContent {
		t.Fatalf("agent DELETE checklist failed: %d %s", delClRec.Code, delClRec.Body.String())
	}

	// Add Root to team & project so Alice can add & remove Root as card Observer over HTTP
	var rootMe struct {
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	meRec := doJSON(t, srv, http.MethodGet, "/api/v1/auth/me", nil, withCookieAndCSRF(adminCookie))
	_ = json.Unmarshal(meRec.Body.Bytes(), &rootMe)
	doJSON(t, srv, http.MethodPost, "/api/v1/teams/"+teamResp.Team.ID+"/members", map[string]any{"account_id": rootMe.Account.ID}, withCookieAndCSRF(aliceCookie))
	doJSON(t, srv, http.MethodPost, "/api/v1/projects/"+projResp.Project.ID+"/members", map[string]any{"account_id": rootMe.Account.ID}, withCookieAndCSRF(aliceCookie))

	addMemRec := doJSON(t, srv, http.MethodPost, "/api/v1/tasks/"+created.Task.ID+"/members", map[string]any{
		"account_id": rootMe.Account.ID,
		"role":       "observer",
	}, withAgentBearer)
	if addMemRec.Code != http.StatusCreated || !strings.Contains(addMemRec.Body.String(), `"observer"`) {
		t.Fatalf("agent POST task member failed: %d %s", addMemRec.Code, addMemRec.Body.String())
	}
	remMemRec := doJSON(t, srv, http.MethodDelete, "/api/v1/tasks/"+created.Task.ID+"/members/"+rootMe.Account.ID, nil, withAgentBearer)
	if remMemRec.Code != http.StatusNoContent {
		t.Fatalf("agent DELETE task member failed: %d %s", remMemRec.Code, remMemRec.Body.String())
	}

	// 5. Global Admin sees the card in Kanban as admin_readonly (gray) and in Timeline with blue segment!
	kbRec := doJSON(t, srv, http.MethodGet, "/api/v1/tasks?my_role=admin_readonly", nil, withCookieAndCSRF(adminCookie))
	if kbRec.Code != http.StatusOK || !strings.Contains(kbRec.Body.String(), `"card_color":"gray"`) {
		t.Fatalf("admin grey Kanban view failed: %d %s", kbRec.Code, kbRec.Body.String())
	}
	tlRec := doJSON(t, srv, http.MethodGet, "/api/v1/tasks/timeline", nil, withCookieAndCSRF(adminCookie))
	if tlRec.Code != http.StatusOK || !strings.Contains(tlRec.Body.String(), `"color":"blue"`) {
		t.Fatalf("timeline blue segment failed: %d %s", tlRec.Code, tlRec.Body.String())
	}

	// 6. Pause -> hidden from Timeline; Resume -> visible again; Cancel -> hidden from Timeline but found via /tasks/search!
	pauseRec := doJSON(t, srv, http.MethodPost, "/api/v1/tasks/"+created.Task.ID+"/pause", nil, withCookieAndCSRF(aliceCookie))
	if pauseRec.Code != http.StatusOK || !strings.Contains(pauseRec.Body.String(), `"status":"paused"`) {
		t.Fatalf("pause failed: %d %s", pauseRec.Code, pauseRec.Body.String())
	}
	tlPaused := doJSON(t, srv, http.MethodGet, "/api/v1/tasks/timeline", nil, withCookieAndCSRF(aliceCookie))
	if tlPaused.Code != http.StatusOK || !strings.Contains(tlPaused.Body.String(), `"items":[]`) {
		t.Fatalf("paused task must be hidden from timeline: %d %s", tlPaused.Code, tlPaused.Body.String())
	}

	resumeRec := doJSON(t, srv, http.MethodPost, "/api/v1/tasks/"+created.Task.ID+"/resume", nil, withCookieAndCSRF(aliceCookie))
	if resumeRec.Code != http.StatusOK || !strings.Contains(resumeRec.Body.String(), `"status":"unstarted"`) {
		t.Fatalf("resume failed: %d %s", resumeRec.Code, resumeRec.Body.String())
	}

	cancelRec := doJSON(t, srv, http.MethodPost, "/api/v1/tasks/"+created.Task.ID+"/cancel", nil, withCookieAndCSRF(aliceCookie))
	if cancelRec.Code != http.StatusOK || !strings.Contains(cancelRec.Body.String(), `"status":"cancelled"`) {
		t.Fatalf("cancel failed: %d %s", cancelRec.Code, cancelRec.Body.String())
	}

	searchRec := doJSON(t, srv, http.MethodGet, "/api/v1/tasks/search?q=Kanban", nil, withCookieAndCSRF(aliceCookie))
	if searchRec.Code != http.StatusOK || !strings.Contains(searchRec.Body.String(), `"Ship Kanban View"`) {
		t.Fatalf("fuzzy search missed cancelled task: %d %s", searchRec.Code, searchRec.Body.String())
	}

	// 7. Audit timeline contains structured events with frozen Agent & Human snapshots
	msgRec := doJSON(t, srv, http.MethodGet, "/api/v1/tasks/"+created.Task.ID+"/messages", nil, withCookieAndCSRF(adminCookie))
	if msgRec.Code != http.StatusOK {
		t.Fatalf("GET /messages failed: %d %s", msgRec.Code, msgRec.Body.String())
	}
	body := msgRec.Body.String()
	for _, wantEvent := range []string{
		`"task.created"`,
		`"assignment_notice"`,
		`"task.custom_fields_updated"`,
		`"task.checklist_added"`,
		`"task.checklist_toggled"`,
		`"task.checklist_deleted"`,
		`"task.member_added"`,
		`"task.member_removed"`,
		`"task.paused"`,
		`"task.resumed"`,
		`"task.cancelled"`,
		`"sender_kind_snapshot":"agent"`,
	} {
		if !strings.Contains(body, wantEvent) {
			t.Errorf("audit timeline missing expected token %s in %s", wantEvent, body)
		}
	}
}
