package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/mcp"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/store/memstore"
)

type mcpEnv struct {
	svc       *service.Service
	srv       *mcp.Server
	adminP    service.Principal
	aliceP    service.Principal
	bobP      service.Principal
	carolP    service.Principal
	outsiderP service.Principal
	agentP    service.Principal
	team      model.Team
	project   model.Project
}

func setupMCPEnv(t *testing.T) *mcpEnv {
	t.Helper()
	ctx := context.Background()
	st := memstore.New()
	cfg := config.Config{
		DefaultTimezone:    "Asia/Shanghai",
		SessionCookieName:  "flow_session",
		SessionTTL:         24 * time.Hour,
		StateSigningSecret: []byte("mcp-test-secret-key-32-bytes-len"),
	}
	now := time.Date(2026, 12, 19, 3, 0, 0, 0, time.UTC)
	svc := service.New(st, cfg, nil)
	svc.SetClock(func() time.Time { return now })
	meta := service.RequestMeta{IPAddress: "127.0.0.1"}

	initRes, err := svc.InitializeInstance(ctx, service.SetupInitInput{
		Username:        "root",
		DisplayName:     "Root Admin",
		Password:        "AdminPass123!",
		DefaultTimezone: "Asia/Shanghai",
	}, meta)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	adminP, _ := svc.AuthenticateSession(ctx, initRes.SessionToken)

	register := func(user, name string) service.Principal {
		inv, _ := svc.CreateInvite(ctx, adminP, name, nil, meta)
		_, tok, err := svc.RegisterByInvite(ctx, service.RegisterByInviteInput{
			Token:       inv.Token,
			Username:    user,
			DisplayName: name,
			Password:    "MemberPass123!",
		}, meta)
		if err != nil {
			t.Fatalf("register %s: %v", user, err)
		}
		p, _ := svc.AuthenticateSession(ctx, tok)
		p.AuthMethod = "bearer"
		return p
	}

	aliceP := register("alice", "Alice")
	bobP := register("bob", "Bob")
	carolP := register("carol", "Carol")
	outsiderP := register("outsider", "Outsider")

	aliceID := aliceP.Account.ID
	team, _ := svc.CreateTeam(ctx, adminP, service.CreateTeamInput{
		Name:           "Core",
		Timezone:       "Asia/Shanghai",
		AdminAccountID: &aliceID,
	}, meta)
	_, _ = svc.AddTeamMember(ctx, aliceP, team.ID, bobP.Account.ID, meta)
	_, _ = svc.AddTeamMember(ctx, aliceP, team.ID, carolP.Account.ID, meta)
	proj, _ := svc.CreateProject(ctx, aliceP, team.ID, service.CreateProjectInput{Name: "Flow"}, meta)
	_, _ = svc.AddProjectMember(ctx, aliceP, proj.ID, bobP.Account.ID, meta)
	_, _ = svc.AddProjectMember(ctx, aliceP, proj.ID, carolP.Account.ID, meta)

	agentRec, err := svc.CreateAgent(ctx, aliceP, service.CreateAgentInput{
		Username:    "claude_agent",
		DisplayName: "Claude Agent",
		TeamIDs:     []uuid.UUID{team.ID},
		ProjectIDs:  []uuid.UUID{proj.ID},
	}, meta)
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}
	agentP := service.Principal{Account: agentRec.Account, AuthMethod: "bearer"}

	srv := mcp.NewServer(svc, func() ([]byte, error) {
		return []byte(`{"openapi":"3.1.0","info":{"title":"flow API"}}`), nil
	})
	return &mcpEnv{
		svc:       svc,
		srv:       srv,
		adminP:    adminP,
		aliceP:    aliceP,
		bobP:      bobP,
		carolP:    carolP,
		outsiderP: outsiderP,
		agentP:    agentP,
		team:      team,
		project:   proj,
	}
}

func postRPC(t *testing.T, srv *mcp.Server, p *service.Principal, payload any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal rpc: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if p != nil {
		req = req.WithContext(mcp.WithPrincipal(req.Context(), *p))
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func callToolJSON(t *testing.T, srv *mcp.Server, p service.Principal, toolName string, args map[string]any) (map[string]any, bool) {
	t.Helper()
	rec := postRPC(t, srv, &p, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      toolName,
			"arguments": args,
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("tools/call %s expected HTTP 200, got %d: %s", toolName, rec.Code, rec.Body.String())
	}
	var resp struct {
		Result struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode rpc resp: %v body=%s", err, rec.Body.String())
	}
	if resp.Error != nil {
		t.Fatalf("unexpected JSON-RPC error for %s: %+v", toolName, resp.Error)
	}
	if len(resp.Result.Content) == 0 {
		t.Fatalf("empty tool content for %s", toolName)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(resp.Result.Content[0].Text), &out); err != nil {
		t.Fatalf("decode tool JSON text for %s: %v text=%s", toolName, err, resp.Result.Content[0].Text)
	}
	return out, resp.Result.IsError
}

func TestMCPHandshakeTransportToolsAndResources(t *testing.T) {
	env := setupMCPEnv(t)

	// 1. Unauthenticated -> 401
	unauthRec := postRPC(t, env.srv, nil, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"})
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", unauthRec.Code)
	}

	// 2. GET /mcp -> 405 with Allow: POST, DELETE; DELETE /mcp -> 204
	getReq := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	getReq = getReq.WithContext(mcp.WithPrincipal(getReq.Context(), env.agentP))
	getRec := httptest.NewRecorder()
	env.srv.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusMethodNotAllowed || getRec.Header().Get("Allow") != "POST, DELETE" {
		t.Fatalf("GET /mcp expected 405 Allow POST, DELETE; got %d %q", getRec.Code, getRec.Header().Get("Allow"))
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/mcp", nil)
	delReq = delReq.WithContext(mcp.WithPrincipal(delReq.Context(), env.agentP))
	delRec := httptest.NewRecorder()
	env.srv.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /mcp expected 204, got %d", delRec.Code)
	}

	// 3. initialize -> sets Mcp-Session-Id & returns protocolVersion + capabilities
	initRec := postRPC(t, env.srv, &env.agentP, map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-03-26",
			"clientInfo":      map[string]any{"name": "test-client", "version": "1.0"},
		},
	})
	if initRec.Code != http.StatusOK || initRec.Header().Get("Mcp-Session-Id") == "" {
		t.Fatalf("initialize failed: code=%d session=%q body=%s", initRec.Code, initRec.Header().Get("Mcp-Session-Id"), initRec.Body.String())
	}

	// 4. notifications/initialized -> 202 Accepted
	notifRec := postRPC(t, env.srv, &env.agentP, map[string]any{
		"jsonrpc": "2.0",
		"method":  "notifications/initialized",
	})
	if notifRec.Code != http.StatusAccepted {
		t.Fatalf("notifications/initialized expected 202, got %d", notifRec.Code)
	}

	// 5. Batch request: [ping, tools/list] -> verifies ALL 21 tools exist
	batchRec := postRPC(t, env.srv, &env.agentP, []map[string]any{
		{"jsonrpc": "2.0", "id": "p1", "method": "ping"},
		{"jsonrpc": "2.0", "id": "t1", "method": "tools/list"},
	})
	if batchRec.Code != http.StatusOK {
		t.Fatalf("batch expected 200, got %d: %s", batchRec.Code, batchRec.Body.String())
	}
	var batchOut []struct {
		ID     string          `json:"id"`
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal(batchRec.Body.Bytes(), &batchOut); err != nil || len(batchOut) != 2 {
		t.Fatalf("unexpected batch output: %s err=%v", batchRec.Body.String(), err)
	}
	var toolsList struct {
		Tools []struct {
			Name        string         `json:"name"`
			InputSchema map[string]any `json:"inputSchema"`
		} `json:"tools"`
	}
	_ = json.Unmarshal(batchOut[1].Result, &toolsList)
	expectedTools := []string{
		"flow_get_me", "flow_list_inbox", "flow_list_tasks", "flow_search_tasks", "flow_get_task",
		"flow_get_session_messages", "flow_create_task", "flow_update_task", "flow_manage_checklist",
		"flow_manage_task_members", "flow_send_message", "flow_reply_inbox_item",
		"flow_acknowledge_inbox_item", "flow_recall_message", "flow_request_review",
		"flow_approve_review", "flow_reject_review", "flow_request_handover",
		"flow_accept_handover", "flow_reject_handover", "flow_task_lifecycle",
	}
	if len(toolsList.Tools) != len(expectedTools) {
		t.Fatalf("expected %d tools, got %d", len(expectedTools), len(toolsList.Tools))
	}
	seen := map[string]bool{}
	for _, tl := range toolsList.Tools {
		seen[tl.Name] = true
		if tl.InputSchema["type"] != "object" {
			t.Errorf("tool %s inputSchema missing type=object", tl.Name)
		}
	}
	for _, want := range expectedTools {
		if !seen[want] {
			t.Errorf("missing required MCP tool %s", want)
		}
	}

	// 6. resources/list, resources/templates/list, resources/read (flow://openapi & flow://inbox)
	rlRec := postRPC(t, env.srv, &env.agentP, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "resources/list"})
	if rlRec.Code != http.StatusOK || !bytes.Contains(rlRec.Body.Bytes(), []byte("flow://inbox")) || !bytes.Contains(rlRec.Body.Bytes(), []byte("flow://openapi")) {
		t.Fatalf("resources/list unexpected: %s", rlRec.Body.String())
	}
	rtRec := postRPC(t, env.srv, &env.agentP, map[string]any{"jsonrpc": "2.0", "id": 3, "method": "resources/templates/list"})
	if rtRec.Code != http.StatusOK || !bytes.Contains(rtRec.Body.Bytes(), []byte("flow://tasks/{id}")) {
		t.Fatalf("resources/templates/list unexpected: %s", rtRec.Body.String())
	}
	readSpecRec := postRPC(t, env.srv, &env.agentP, map[string]any{
		"jsonrpc": "2.0",
		"id":      4,
		"method":  "resources/read",
		"params":  map[string]any{"uri": "flow://openapi"},
	})
	if readSpecRec.Code != http.StatusOK || !bytes.Contains(readSpecRec.Body.Bytes(), []byte("3.1.0")) {
		t.Fatalf("resources/read flow://openapi unexpected: %s", readSpecRec.Body.String())
	}
}

func TestMCPEndToEndAgentWorkflowRaceRecallAndPolicyEnforcement(t *testing.T) {
	env := setupMCPEnv(t)

	// 1. flow_get_me as Agent
	me, isErr := callToolJSON(t, env.srv, env.agentP, "flow_get_me", nil)
	if isErr {
		t.Fatalf("flow_get_me error: %v", me)
	}
	acc, _ := me["account"].(map[string]any)
	if acc["username"] != "claude_agent" || acc["kind"] != "agent" {
		t.Fatalf("unexpected flow_get_me account: %+v", acc)
	}

	// 2. flow_create_task by Alice assigning Agent as Owner, Bob as Participant, Carol as Observer
	created, isErr := callToolJSON(t, env.srv, env.aliceP, "flow_create_task", map[string]any{
		"project_id":          env.project.ID.String(),
		"title":               "MCP End-to-End Task",
		"priority":            "P1",
		"owner_id":            env.agentP.Account.ID.String(),
		"participant_ids":     []string{env.bobP.Account.ID.String()},
		"observer_ids":        []string{env.carolP.Account.ID.String()},
		"planned_due_date":    "2026-12-25",
		"goal":                "Execute entire lifecycle over MCP tools",
		"acceptance_criteria": "All MCP tools pass with strict PolicyEngine enforcement",
		"checklist":           []string{"Step 1"},
	})
	if isErr {
		t.Fatalf("flow_create_task failed: %v", created)
	}
	taskID, _ := created["id"].(string)

	// 3. Policy enforcement: Outsider CANNOT read task via tool or resource!
	outErr, isErr := callToolJSON(t, env.srv, env.outsiderP, "flow_get_task", map[string]any{"task_id": taskID})
	if !isErr {
		t.Fatalf("SECURITY: outsider was allowed to call flow_get_task: %v", outErr)
	}
	outResRec := postRPC(t, env.srv, &env.outsiderP, map[string]any{
		"jsonrpc": "2.0",
		"id":      9,
		"method":  "resources/read",
		"params":  map[string]any{"uri": "flow://tasks/" + taskID},
	})
	if !bytes.Contains(outResRec.Body.Bytes(), []byte(`"error"`)) {
		t.Fatalf("SECURITY: outsider was allowed to read flow://tasks/%s: %s", taskID, outResRec.Body.String())
	}

	// Observer (Carol) CAN read flow://tasks/{id} resource, CANNOT send session message!
	carolResRec := postRPC(t, env.srv, &env.carolP, map[string]any{
		"jsonrpc": "2.0",
		"id":      10,
		"method":  "resources/read",
		"params":  map[string]any{"uri": "flow://tasks/" + taskID},
	})
	if !bytes.Contains(carolResRec.Body.Bytes(), []byte("MCP End-to-End Task")) {
		t.Fatalf("Observer Carol failed to read flow://tasks/%s: %s", taskID, carolResRec.Body.String())
	}
	obsSendErr, isErr := callToolJSON(t, env.srv, env.carolP, "flow_send_message", map[string]any{
		"task_id": taskID,
		"content": "Observer trying to post",
	})
	if !isErr {
		t.Fatalf("SECURITY: Observer Carol was allowed to send message: %v", obsSendErr)
	}

	// 4. flow_list_tasks, flow_search_tasks, flow_update_task (custom_fields by Agent Owner), flow_manage_checklist
	if listOut, isErr := callToolJSON(t, env.srv, env.agentP, "flow_list_tasks", map[string]any{"my_role": "owner"}); isErr {
		t.Fatalf("flow_list_tasks error: %v", listOut)
	}
	searchOut, isErr := callToolJSON(t, env.srv, env.agentP, "flow_search_tasks", map[string]any{"q": "End-to-End"})
	if isErr || searchOut["total"].(float64) != 1 {
		t.Fatalf("flow_search_tasks unexpected: %v isErr=%v", searchOut, isErr)
	}
	if updOut, isErr := callToolJSON(t, env.srv, env.agentP, "flow_update_task", map[string]any{
		"task_id":       taskID,
		"custom_fields": []map[string]string{{"key": "PR", "value": "#42"}},
	}); isErr {
		t.Fatalf("flow_update_task custom_fields error: %v", updOut)
	}
	clAdded, isErr := callToolJSON(t, env.srv, env.agentP, "flow_manage_checklist", map[string]any{
		"task_id": taskID,
		"action":  "add",
		"title":   "Run MCP tests",
	})
	if isErr {
		t.Fatalf("flow_manage_checklist add error: %v", clAdded)
	}
	clItemID := clAdded["item"].(map[string]any)["id"].(string)
	if _, isErr := callToolJSON(t, env.srv, env.agentP, "flow_manage_checklist", map[string]any{
		"task_id": taskID,
		"action":  "update",
		"item_id": clItemID,
		"checked": true,
	}); isErr {
		t.Fatalf("flow_manage_checklist update failed")
	}
	if _, isErr := callToolJSON(t, env.srv, env.agentP, "flow_manage_checklist", map[string]any{
		"task_id": taskID,
		"action":  "delete",
		"item_id": clItemID,
	}); isErr {
		t.Fatalf("flow_manage_checklist delete failed")
	}

	// 5. Agent acknowledges initial assignment notice via flow_list_inbox + flow_acknowledge_inbox_item
	agentInbox, isErr := callToolJSON(t, env.srv, env.agentP, "flow_list_inbox", map[string]any{"sort": "ddl"})
	if isErr || agentInbox["total_pending"].(float64) != 1 {
		t.Fatalf("expected 1 assignment notice for agent, got %v isErr=%v", agentInbox, isErr)
	}
	assignItemID := agentInbox["sessions"].([]any)[0].(map[string]any)["items"].([]any)[0].(map[string]any)["id"].(string)
	if ackOut, isErr := callToolJSON(t, env.srv, env.agentP, "flow_acknowledge_inbox_item", map[string]any{"item_id": assignItemID}); isErr {
		t.Fatalf("flow_acknowledge_inbox_item error: %v", ackOut)
	}

	// 6. Soft-recall via MCP: send plain message, recall it, verify flow_get_session_messages strips content & links!
	sentPlain, isErr := callToolJSON(t, env.srv, env.agentP, "flow_send_message", map[string]any{
		"task_id": taskID,
		"content": "TOP_SECRET_ACCIDENTAL_TEXT",
		"links":   []string{"https://secret.example.com/leak"},
	})
	if isErr {
		t.Fatalf("flow_send_message plain error: %v", sentPlain)
	}
	plainMsgID := sentPlain["message"].(map[string]any)["id"].(string)
	if recOut, isErr := callToolJSON(t, env.srv, env.agentP, "flow_recall_message", map[string]any{"message_id": plainMsgID}); isErr {
		t.Fatalf("flow_recall_message error: %v", recOut)
	}
	sessMsgs, isErr := callToolJSON(t, env.srv, env.aliceP, "flow_get_session_messages", map[string]any{"task_id": taskID})
	if isErr {
		t.Fatalf("flow_get_session_messages error: %v", sessMsgs)
	}
	for _, rawM := range sessMsgs["messages"].([]any) {
		m := rawM.(map[string]any)
		if m["id"] == plainMsgID {
			if m["content"] != "" || len(m["links"].([]any)) != 0 {
				t.Fatalf("SECURITY: recalled message leaked content/links via MCP: %+v", m)
			}
		}
	}

	// 7. any-mode @ race downgrade via MCP flow_send_message + flow_reply_inbox_item
	if _, isErr := callToolJSON(t, env.srv, env.aliceP, "flow_send_message", map[string]any{
		"task_id":     taskID,
		"content":     "First responder please confirm schema",
		"mention_ids": []string{env.agentP.Account.ID.String(), env.bobP.Account.ID.String()},
		"reply_mode":  "any",
	}); isErr {
		t.Fatalf("flow_send_message any-mode failed")
	}
	aInbox, _ := callToolJSON(t, env.srv, env.agentP, "flow_list_inbox", nil)
	bInbox, _ := callToolJSON(t, env.srv, env.bobP, "flow_list_inbox", nil)
	aItemID := aInbox["sessions"].([]any)[0].(map[string]any)["items"].([]any)[0].(map[string]any)["id"].(string)
	bItemID := bInbox["sessions"].([]any)[0].(map[string]any)["items"].([]any)[0].(map[string]any)["id"].(string)

	winRep, isErr := callToolJSON(t, env.srv, env.agentP, "flow_reply_inbox_item", map[string]any{
		"item_id": aItemID,
		"content": "Agent confirmed schema",
	})
	if isErr || winRep["downgraded_from_race"].(bool) {
		t.Fatalf("expected agent reply to win race, got %v isErr=%v", winRep, isErr)
	}
	lateRep, isErr := callToolJSON(t, env.srv, env.bobP, "flow_reply_inbox_item", map[string]any{
		"item_id": bItemID,
		"content": "Bob late confirmation",
	})
	if isErr || !lateRep["downgraded_from_race"].(bool) || lateRep["resolved_by_name"] != "Claude Agent" {
		t.Fatalf("expected Bob reply downgraded_from_race=true resolved_by_name='Claude Agent', got %v isErr=%v", lateRep, isErr)
	}

	// 8. Handover reject & accept via MCP + Member management
	if _, isErr := callToolJSON(t, env.srv, env.agentP, "flow_request_handover", map[string]any{
		"task_id":           taskID,
		"target_account_id": env.bobP.Account.ID.String(),
		"note":              "Try 1",
	}); isErr {
		t.Fatalf("flow_request_handover 1 failed")
	}
	bobH1, _ := callToolJSON(t, env.srv, env.bobP, "flow_list_inbox", nil)
	h1ID := bobH1["sessions"].([]any)[0].(map[string]any)["items"].([]any)[0].(map[string]any)["id"].(string)
	if _, isErr := callToolJSON(t, env.srv, env.bobP, "flow_reject_handover", map[string]any{
		"item_id": h1ID,
		"reason":  "Busy right now",
	}); isErr {
		t.Fatalf("flow_reject_handover failed")
	}
	if _, isErr := callToolJSON(t, env.srv, env.agentP, "flow_request_handover", map[string]any{
		"task_id":           taskID,
		"target_account_id": env.bobP.Account.ID.String(),
		"note":              "Try 2",
	}); isErr {
		t.Fatalf("flow_request_handover 2 failed")
	}
	bobH2, _ := callToolJSON(t, env.srv, env.bobP, "flow_list_inbox", nil)
	h2ID := bobH2["sessions"].([]any)[0].(map[string]any)["items"].([]any)[0].(map[string]any)["id"].(string)
	accH, isErr := callToolJSON(t, env.srv, env.bobP, "flow_accept_handover", map[string]any{"item_id": h2ID})
	if isErr || accH["owner_id"] != env.bobP.Account.ID.String() {
		t.Fatalf("flow_accept_handover unexpected: %v isErr=%v", accH, isErr)
	}

	// Manage task members (remove & re-add Carol)
	if _, isErr := callToolJSON(t, env.srv, env.aliceP, "flow_manage_task_members", map[string]any{
		"task_id":    taskID,
		"action":     "remove",
		"account_id": env.carolP.Account.ID.String(),
	}); isErr {
		t.Fatalf("flow_manage_task_members remove failed")
	}
	if _, isErr := callToolJSON(t, env.srv, env.aliceP, "flow_manage_task_members", map[string]any{
		"task_id":    taskID,
		"action":     "add",
		"account_id": env.carolP.Account.ID.String(),
		"role":       "observer",
	}); isErr {
		t.Fatalf("flow_manage_task_members add failed")
	}

	// 9. Lifecycle (pause -> resume) & Review (request -> reject -> request -> approve)
	if pOut, isErr := callToolJSON(t, env.srv, env.aliceP, "flow_task_lifecycle", map[string]any{
		"task_id": taskID,
		"action":  "pause",
	}); isErr || pOut["status"] != "paused" {
		t.Fatalf("pause failed: %v isErr=%v", pOut, isErr)
	}
	if rOut, isErr := callToolJSON(t, env.srv, env.aliceP, "flow_task_lifecycle", map[string]any{
		"task_id": taskID,
		"action":  "resume",
	}); isErr || rOut["status"] != "in_progress" {
		t.Fatalf("resume failed: %v isErr=%v", rOut, isErr)
	}
	if reqOut, isErr := callToolJSON(t, env.srv, env.bobP, "flow_request_review", map[string]any{
		"task_id":          taskID,
		"delivery_summary": "Ready for review v1",
		"links":            []string{"https://github.com/org/repo/pull/1"},
	}); isErr || reqOut["status"] != "pending_review" {
		t.Fatalf("flow_request_review failed: %v isErr=%v", reqOut, isErr)
	}
	if rejOut, isErr := callToolJSON(t, env.srv, env.aliceP, "flow_reject_review", map[string]any{
		"task_id": taskID,
		"reason":  "Need docs",
	}); isErr || rejOut["status"] != "in_progress" {
		t.Fatalf("flow_reject_review failed: %v isErr=%v", rejOut, isErr)
	}
	if _, isErr := callToolJSON(t, env.srv, env.bobP, "flow_request_review", map[string]any{
		"task_id":          taskID,
		"delivery_summary": "Ready for review v2 with docs",
	}); isErr {
		t.Fatalf("flow_request_review v2 failed")
	}
	if appOut, isErr := callToolJSON(t, env.srv, env.aliceP, "flow_approve_review", map[string]any{
		"task_id": taskID,
		"comment": "LGTM",
	}); isErr || appOut["status"] != "completed" {
		t.Fatalf("flow_approve_review failed: %v isErr=%v", appOut, isErr)
	}
}
