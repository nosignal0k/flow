package httpapi_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

// pipeResponseWriter implements http.ResponseWriter + http.Flusher over an in-memory io.Pipe
// so live SSE streaming tests run with zero TCP port binding inside sandboxes.
type pipeResponseWriter struct {
	mu      sync.Mutex
	header  http.Header
	code    int
	wrote   bool
	pw      *io.PipeWriter
	started chan struct{}
	once    sync.Once
}

func newPipeResponseWriter() (*pipeResponseWriter, *io.PipeReader) {
	pr, pw := io.Pipe()
	return &pipeResponseWriter{
		header:  make(http.Header),
		pw:      pw,
		started: make(chan struct{}),
	}, pr
}

func (w *pipeResponseWriter) Header() http.Header { return w.header }
func (w *pipeResponseWriter) WriteHeader(code int) {
	w.mu.Lock()
	if !w.wrote {
		w.code = code
		w.wrote = true
		w.once.Do(func() { close(w.started) })
	}
	w.mu.Unlock()
}
func (w *pipeResponseWriter) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.pw.Write(p)
}
func (w *pipeResponseWriter) Flush() {}
func (w *pipeResponseWriter) statusCode() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.code
}

func TestM3OpenAPISessionInboxAndLiveSSE(t *testing.T) {
	srv, _ := setupTestServer(t)
	defer srv.Close()

	// 1. Verify OpenAPI 3.1 includes all M3 REST paths
	specRec := doJSON(t, srv, http.MethodGet, "/api/openapi.json", nil)
	if specRec.Code != http.StatusOK {
		t.Fatalf("openapi.json expected 200, got %d", specRec.Code)
	}
	var spec map[string]any
	_ = json.Unmarshal(specRec.Body.Bytes(), &spec)
	paths, _ := spec["paths"].(map[string]any)
	for _, p := range []string{
		"/api/v1/inbox",
		"/api/v1/tasks/{id}/messages",
		"/api/v1/messages/{id}/recall",
		"/api/v1/inbox/items/{id}/reply",
		"/api/v1/inbox/items/{id}/acknowledge",
		"/api/v1/inbox/items/{id}/approve",
		"/api/v1/inbox/items/{id}/reject",
		"/api/v1/inbox/items/{id}/accept-handover",
		"/api/v1/inbox/items/{id}/reject-handover",
		"/api/v1/tasks/{id}/request-review",
		"/api/v1/tasks/{id}/review/approve",
		"/api/v1/tasks/{id}/review/reject",
		"/api/v1/tasks/{id}/request-handover",
	} {
		if _, ok := paths[p]; !ok {
			t.Errorf("openapi spec missing M3 path %s", p)
		}
	}

	// 2. Setup admin, Alice, Bob, Outsider, team, project, task
	initRec := doJSON(t, srv, http.MethodPost, "/api/v1/setup/init", map[string]any{
		"username": "root", "display_name": "Root", "password": "RootPassword123!",
	})
	adminCookie := findCookie(t, initRec, "flow_session")

	regUser := func(username, name string) (string, *http.Cookie) {
		invRec := doJSON(t, srv, http.MethodPost, "/api/v1/admin/invites", map[string]any{"note": name}, withCookieAndCSRF(adminCookie))
		var inv struct {
			Token string `json:"token"`
		}
		_ = json.Unmarshal(invRec.Body.Bytes(), &inv)
		r := doJSON(t, srv, http.MethodPost, "/api/v1/auth/register-by-invite", map[string]any{
			"token": inv.Token, "username": username, "display_name": name, "password": "UserPass123!",
		})
		var body struct {
			Account struct {
				ID string `json:"id"`
			} `json:"account"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &body)
		return body.Account.ID, findCookie(t, r, "flow_session")
	}

	aliceID, aliceCookie := regUser("alice", "Alice")
	bobID, bobCookie := regUser("bob", "Bob")
	_, outsiderCookie := regUser("outsider", "Outsider")

	teamRec := doJSON(t, srv, http.MethodPost, "/api/v1/teams", map[string]any{
		"name": "Core", "admin_account_id": aliceID,
	}, withCookieAndCSRF(adminCookie))
	var teamResp struct {
		Team struct {
			ID string `json:"id"`
		} `json:"team"`
	}
	_ = json.Unmarshal(teamRec.Body.Bytes(), &teamResp)
	doJSON(t, srv, http.MethodPost, "/api/v1/teams/"+teamResp.Team.ID+"/members", map[string]any{"account_id": bobID}, withCookieAndCSRF(aliceCookie))

	projRec := doJSON(t, srv, http.MethodPost, "/api/v1/teams/"+teamResp.Team.ID+"/projects", map[string]any{"name": "M3"}, withCookieAndCSRF(aliceCookie))
	var projResp struct {
		Project struct {
			ID string `json:"id"`
		} `json:"project"`
	}
	_ = json.Unmarshal(projRec.Body.Bytes(), &projResp)
	doJSON(t, srv, http.MethodPost, "/api/v1/projects/"+projResp.Project.ID+"/members", map[string]any{"account_id": bobID}, withCookieAndCSRF(aliceCookie))

	taskRec := doJSON(t, srv, http.MethodPost, "/api/v1/tasks", map[string]any{
		"project_id":          projResp.Project.ID,
		"title":               "SSE & Inbox Card",
		"owner_id":            bobID,
		"planned_due_date":    "2099-05-01",
		"goal":                "Test M3 HTTP",
		"acceptance_criteria": "All green",
	}, withCookieAndCSRF(aliceCookie))
	if taskRec.Code != http.StatusCreated {
		t.Fatalf("create task failed: %d %s", taskRec.Code, taskRec.Body.String())
	}
	var taskResp struct {
		Task struct {
			ID string `json:"id"`
		} `json:"task"`
	}
	_ = json.Unmarshal(taskRec.Body.Bytes(), &taskResp)

	// 3. Soft-recall masks content & links in API response!
	msgRec := doJSON(t, srv, http.MethodPost, "/api/v1/tasks/"+taskResp.Task.ID+"/messages", map[string]any{
		"content": "Sensitive link",
		"links":   []string{"https://example.com/private"},
	}, withCookieAndCSRF(aliceCookie))
	if msgRec.Code != http.StatusCreated {
		t.Fatalf("post plain msg failed: %d %s", msgRec.Code, msgRec.Body.String())
	}
	var sentMsg struct {
		Message struct {
			ID string `json:"id"`
		} `json:"message"`
	}
	_ = json.Unmarshal(msgRec.Body.Bytes(), &sentMsg)

	recRec := doJSON(t, srv, http.MethodPost, "/api/v1/messages/"+sentMsg.Message.ID+"/recall", nil, withCookieAndCSRF(aliceCookie))
	if recRec.Code != http.StatusOK || strings.Contains(recRec.Body.String(), "Sensitive link") || strings.Contains(recRec.Body.String(), "example.com/private") {
		t.Fatalf("recalled API response must mask content and links: %d %s", recRec.Code, recRec.Body.String())
	}

	// 4. Live SSE streaming + auth isolation + Last-Event-ID replay (zero-socket in-process pipe!)
	unauthRec := doJSON(t, srv, http.MethodGet, "/api/v1/events", nil)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated SSE expected 401, got %d", unauthRec.Code)
	}

	sseCtx, cancelSSE := context.WithCancel(context.Background())
	defer cancelSSE()

	connectSSE := func(c *http.Cookie, lastID string) (<-chan string, func()) {
		w, pr := newPipeResponseWriter()
		reqCtx, reqCancel := context.WithCancel(sseCtx)
		req, _ := http.NewRequestWithContext(reqCtx, http.MethodGet, "http://example.com/api/v1/events", nil)
		req.RemoteAddr = "198.51.100.10:12345"
		req.AddCookie(c)
		if lastID != "" {
			req.Header.Set("Last-Event-ID", lastID)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer w.pw.Close()
			srv.ServeHTTP(w, req)
		}()
		<-w.started
		if w.statusCode() != http.StatusOK || w.Header().Get("X-Accel-Buffering") != "no" {
			t.Fatalf("unexpected SSE status=%d headers=%v", w.statusCode(), w.Header())
		}
		lines := make(chan string, 64)
		go func() {
			sc := bufio.NewScanner(pr)
			for sc.Scan() {
				lines <- sc.Text()
			}
			close(lines)
		}()
		cleanup := func() {
			reqCancel()
			_ = pr.Close()
			<-done
		}
		return lines, cleanup
	}

	bobLines, closeBobSSE := connectSSE(bobCookie, "")
	defer closeBobSSE()
	outLines, closeOutSSE := connectSSE(outsiderCookie, "")
	defer closeOutSSE()

	// Wait for initial retry frame on both
	for _, ch := range []<-chan string{bobLines, outLines} {
		select {
		case line := <-ch:
			if line != "retry: 3000" {
				t.Fatalf("expected retry: 3000, got %q", line)
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for initial retry frame")
		}
	}

	// Alice sends @Bob question -> Bob receives live SSE events; Outsider receives NOTHING!
	qRec := doJSON(t, srv, http.MethodPost, "/api/v1/tasks/"+taskResp.Task.ID+"/messages", map[string]any{
		"content":     "Hey Bob, check this",
		"mention_ids": []string{bobID},
		"reply_mode":  "all",
	}, withCookieAndCSRF(aliceCookie))
	if qRec.Code != http.StatusCreated {
		t.Fatalf("post @Bob question failed: %d %s", qRec.Code, qRec.Body.String())
	}

	gotMsgCreated := false
	gotInboxChanged := false
	var firstBobEventID string
	deadline := time.After(2 * time.Second)
	for !(gotMsgCreated && gotInboxChanged) {
		select {
		case line := <-bobLines:
			if strings.HasPrefix(line, "id: ") && firstBobEventID == "" {
				firstBobEventID = strings.TrimPrefix(line, "id: ")
			}
			if line == "event: session.message_created" {
				gotMsgCreated = true
			}
			if line == "event: inbox.changed" {
				gotInboxChanged = true
			}
		case <-deadline:
			t.Fatalf("Bob did not receive expected SSE events (msgCreated=%v inboxChanged=%v)", gotMsgCreated, gotInboxChanged)
		}
	}

	// Outsider must NOT have received any event frame!
	select {
	case line := <-outLines:
		if strings.HasPrefix(line, "event:") {
			t.Fatalf("SECURITY VIOLATION: Outsider received unauthorized SSE event: %s", line)
		}
	case <-time.After(50 * time.Millisecond):
	}

	// Verify Last-Event-ID reconnect replays subsequent events cleanly
	if firstBobEventID != "" {
		replayLines, closeReplay := connectSSE(bobCookie, firstBobEventID)
		defer closeReplay()
		gotReplayed := false
		rDeadline := time.After(time.Second)
		for !gotReplayed {
			select {
			case line := <-replayLines:
				if line == "event: inbox.changed" {
					gotReplayed = true
				}
			case <-rDeadline:
				t.Fatal("timed out waiting for replayed Last-Event-ID SSE event")
			}
		}
	}

	// 5. Verify GET /tasks/{id}/messages returns my_pending_items for Bob & reply works over HTTP
	listRec := doJSON(t, srv, http.MethodGet, "/api/v1/tasks/"+taskResp.Task.ID+"/messages", nil, withCookieAndCSRF(bobCookie))
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), `"my_pending_items"`) {
		t.Fatalf("GET /messages missing my_pending_items: %d %s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		MyPendingItems []struct {
			ID         string `json:"id"`
			ActionType string `json:"action_type"`
		} `json:"my_pending_items"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listResp)

	var replyItemID string
	for _, it := range listResp.MyPendingItems {
		if it.ActionType == "reply" {
			replyItemID = it.ID
		}
	}
	if replyItemID == "" {
		t.Fatalf("expected pending reply item for Bob, got %+v", listResp.MyPendingItems)
	}

	repRec := doJSON(t, srv, http.MethodPost, "/api/v1/inbox/items/"+replyItemID+"/reply", map[string]any{
		"content": "Checked and verified!",
	}, withCookieAndCSRF(bobCookie))
	if repRec.Code != http.StatusOK || !strings.Contains(repRec.Body.String(), `"downgraded_from_race":false`) {
		t.Fatalf("reply inbox item failed: %d %s", repRec.Code, repRec.Body.String())
	}

	// Review flow over HTTP
	reqRevRec := doJSON(t, srv, http.MethodPost, "/api/v1/tasks/"+taskResp.Task.ID+"/request-review", map[string]any{
		"delivery_summary": "Ready!",
	}, withCookieAndCSRF(bobCookie))
	if reqRevRec.Code != http.StatusOK || !strings.Contains(reqRevRec.Body.String(), `"status":"pending_review"`) {
		t.Fatalf("request-review failed: %d %s", reqRevRec.Code, reqRevRec.Body.String())
	}
	appRec := doJSON(t, srv, http.MethodPost, "/api/v1/tasks/"+taskResp.Task.ID+"/review/approve", map[string]any{
		"comment": "Shipped!",
	}, withCookieAndCSRF(aliceCookie))
	if appRec.Code != http.StatusOK || !strings.Contains(appRec.Body.String(), `"status":"completed"`) {
		t.Fatalf("review/approve failed: %d %s", appRec.Code, appRec.Body.String())
	}

	cancelSSE()
}
