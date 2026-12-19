package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/version"
)

const (
	// ProtocolVersion is the default MCP Streamable HTTP protocol version advertised on initialize.
	ProtocolVersion = "2025-03-26"
	maxRequestBytes = 2 << 20 // 2 MiB max JSON-RPC payload
)

type ctxKey int

const (
	ctxKeyPrincipal ctxKey = iota + 1
	ctxKeyMeta
)

// WithPrincipal attaches the verified Bearer-authenticated Principal to ctx for MCP handling.
func WithPrincipal(ctx context.Context, p service.Principal) context.Context {
	return context.WithValue(ctx, ctxKeyPrincipal, &p)
}

// PrincipalFromContext retrieves the verified Principal attached by auth middleware.
func PrincipalFromContext(ctx context.Context) (service.Principal, bool) {
	p, ok := ctx.Value(ctxKeyPrincipal).(*service.Principal)
	if !ok || p == nil {
		return service.Principal{}, false
	}
	return *p, true
}

// WithMeta attaches transport metadata (IP, User-Agent) for audit logging.
func WithMeta(ctx context.Context, m service.RequestMeta) context.Context {
	return context.WithValue(ctx, ctxKeyMeta, m)
}

func metaFromContext(ctx context.Context) service.RequestMeta {
	if m, ok := ctx.Value(ctxKeyMeta).(service.RequestMeta); ok {
		return m
	}
	return service.RequestMeta{}
}

// OpenAPIProvider supplies the live OpenAPI 3.1 JSON document for the flow://openapi resource.
type OpenAPIProvider func() ([]byte, error)

// Server implements Streamable HTTP MCP (JSON-RPC 2.0 over /mcp) backed directly by *service.Service.
type Server struct {
	svc             *service.Service
	openAPIProvider OpenAPIProvider
	tools           []toolDef
}

// NewServer creates a new MCP Streamable HTTP server.
func NewServer(svc *service.Service, openAPIProvider OpenAPIProvider) *Server {
	return &Server{
		svc:             svc,
		openAPIProvider: openAPIProvider,
		tools:           toolDefinitions(),
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// ServeHTTP handles POST /mcp (JSON-RPC 2.0), DELETE /mcp (session close), and GET /mcp (405 per Streamable HTTP spec).
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p, ok := PrincipalFromContext(r.Context())
	if !ok {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"title":  http.StatusText(http.StatusUnauthorized),
			"status": http.StatusUnauthorized,
			"detail": "Bearer authentication required for /mcp",
			"code":   service.CodeUnauthorized,
		})
		return
	}

	switch r.Method {
	case http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodGet:
		w.Header().Set("Allow", "POST, DELETE")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	case http.MethodPost:
		// handled below
	default:
		w.Header().Set("Allow", "POST, DELETE")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBytes+1))
	if err != nil {
		writeRPCError(w, http.StatusBadRequest, nil, -32700, "failed to read request body")
		return
	}
	if len(body) > maxRequestBytes {
		writeRPCError(w, http.StatusRequestEntityTooLarge, nil, -32600, "request payload exceeds 2 MiB limit")
		return
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		writeRPCError(w, http.StatusBadRequest, nil, -32700, "empty request body")
		return
	}

	meta := metaFromContext(r.Context())
	sessionID := strings.TrimSpace(r.Header.Get("Mcp-Session-Id"))

	// Support JSON-RPC batch arrays as well as single request objects.
	if trimmed[0] == '[' {
		var reqs []rpcRequest
		if err := json.Unmarshal(trimmed, &reqs); err != nil {
			writeRPCError(w, http.StatusBadRequest, nil, -32700, "invalid JSON-RPC batch")
			return
		}
		if len(reqs) == 0 {
			writeRPCError(w, http.StatusBadRequest, nil, -32600, "empty JSON-RPC batch")
			return
		}
		responses := make([]rpcResponse, 0, len(reqs))
		for _, req := range reqs {
			resp, newSessID := s.handleSingle(r.Context(), p, meta, req)
			if newSessID != "" {
				sessionID = newSessID
			}
			if resp != nil {
				responses = append(responses, *resp)
			}
		}
		if sessionID != "" {
			w.Header().Set("Mcp-Session-Id", sessionID)
		}
		if len(responses) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(responses)
		return
	}

	var req rpcRequest
	if err := json.Unmarshal(trimmed, &req); err != nil {
		writeRPCError(w, http.StatusBadRequest, nil, -32700, "parse error: invalid JSON")
		return
	}

	resp, newSessID := s.handleSingle(r.Context(), p, meta, req)
	if newSessID != "" {
		sessionID = newSessID
	}
	if sessionID != "" {
		w.Header().Set("Mcp-Session-Id", sessionID)
	}
	if resp == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(resp)
}

func isNotification(req rpcRequest) bool {
	return len(bytes.TrimSpace(req.ID)) == 0
}

func (s *Server) handleSingle(ctx context.Context, p service.Principal, meta service.RequestMeta, req rpcRequest) (*rpcResponse, string) {
	if req.JSONRPC != "" && req.JSONRPC != "2.0" {
		id := req.ID
		if len(id) == 0 {
			id = json.RawMessage("null")
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Error:   &rpcError{Code: -32600, Message: "jsonrpc must be 2.0"},
		}, ""
	}
	if strings.TrimSpace(req.Method) == "" {
		id := req.ID
		if len(id) == 0 {
			id = json.RawMessage("null")
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      id,
			Error:   &rpcError{Code: -32600, Message: "missing method"},
		}, ""
	}

	// Notifications return nil (202 Accepted)
	if strings.HasPrefix(req.Method, "notifications/") && isNotification(req) {
		return nil, ""
	}

	switch req.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 {
			_ = json.Unmarshal(req.Params, &params)
		}
		proto := ProtocolVersion
		if params.ProtocolVersion == "2024-11-05" || params.ProtocolVersion == "2025-03-26" {
			proto = params.ProtocolVersion
		}
		sessID := model.NewID().String()
		if isNotification(req) {
			return nil, sessID
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": proto,
				"capabilities": map[string]any{
					"tools":     map[string]any{"listChanged": false},
					"resources": map[string]any{"subscribe": false, "listChanged": false},
				},
				"serverInfo": map[string]any{
					"name":    "flow",
					"version": version.Version,
				},
			},
		}, sessID

	case "ping":
		if isNotification(req) {
			return nil, ""
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  map[string]any{},
		}, ""

	case "tools/list":
		if isNotification(req) {
			return nil, ""
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": s.tools,
			},
		}, ""

	case "tools/call":
		if isNotification(req) {
			return nil, ""
		}
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid tools/call params"},
			}, ""
		}
		res, err := s.callTool(ctx, p, meta, strings.TrimSpace(params.Name), params.Arguments)
		if errors.Is(err, errUnknownTool) {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "unknown tool: " + params.Name},
			}, ""
		}
		if err != nil {
			errPayload, _ := json.Marshal(formatToolError(err))
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Result: map[string]any{
					"content": []map[string]any{
						{"type": "text", "text": string(errPayload)},
					},
					"isError": true,
				},
			}, ""
		}
		payload, _ := json.Marshal(res)
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": string(payload)},
				},
				"isError": false,
			},
		}, ""

	case "resources/list":
		if isNotification(req) {
			return nil, ""
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"resources": []map[string]any{
					{
						"uri":         "flow://inbox",
						"name":        "My Pending Inbox",
						"description": "Pending Inbox sessions requiring action from the authenticated caller.",
						"mimeType":    "application/json",
					},
					{
						"uri":         "flow://openapi",
						"name":        "flow OpenAPI 3.1 Specification",
						"description": "Complete machine-readable OpenAPI 3.1 schema for the flow REST API.",
						"mimeType":    "application/json",
					},
				},
			},
		}, ""

	case "resources/templates/list":
		if isNotification(req) {
			return nil, ""
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"resourceTemplates": []map[string]any{
					{
						"uriTemplate": "flow://tasks/{id}",
						"name":        "Task Detail",
						"description": "Full authorized task detail JSON for a given task UUID.",
						"mimeType":    "application/json",
					},
				},
			},
		}, ""

	case "resources/read":
		if isNotification(req) {
			return nil, ""
		}
		var params struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.URI) == "" {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "missing resource uri"},
			}, ""
		}
		text, rpcErr := s.readResource(ctx, p, strings.TrimSpace(params.URI))
		if rpcErr != nil {
			return &rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   rpcErr,
			}, ""
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"contents": []map[string]any{
					{
						"uri":      strings.TrimSpace(params.URI),
						"mimeType": "application/json",
						"text":     text,
					},
				},
			},
		}, ""

	default:
		if isNotification(req) {
			return nil, ""
		}
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}, ""
	}
}

func (s *Server) readResource(ctx context.Context, p service.Principal, uri string) (string, *rpcError) {
	switch {
	case uri == "flow://inbox":
		res, err := s.svc.ListInbox(ctx, p, "ddl", nil, nil)
		if err != nil {
			return "", mapResourceErr(err)
		}
		b, _ := json.Marshal(presentInboxResult(res))
		return string(b), nil

	case uri == "flow://openapi":
		if s.openAPIProvider == nil {
			return "", &rpcError{Code: -32002, Message: "OpenAPI specification unavailable"}
		}
		b, err := s.openAPIProvider()
		if err != nil {
			return "", &rpcError{Code: -32603, Message: "failed to render OpenAPI spec"}
		}
		return string(b), nil

	case strings.HasPrefix(uri, "flow://tasks/"):
		rawID := strings.TrimPrefix(uri, "flow://tasks/")
		taskID, err := uuid.Parse(strings.TrimSpace(rawID))
		if err != nil {
			return "", &rpcError{Code: -32602, Message: "invalid task UUID in resource URI"}
		}
		detail, err := s.svc.GetTaskDetail(ctx, p, taskID)
		if err != nil {
			return "", mapResourceErr(err)
		}
		b, _ := json.Marshal(presentTaskDetail(detail))
		return string(b), nil

	default:
		return "", &rpcError{Code: -32002, Message: "resource not found: " + uri}
	}
}

func mapResourceErr(err error) *rpcError {
	var appErr *service.AppError
	if errors.As(err, &appErr) {
		code := -32002
		if appErr.Status == http.StatusForbidden {
			code = -32003
		}
		return &rpcError{
			Code:    code,
			Message: appErr.Detail,
			Data: map[string]any{
				"code":   appErr.Code,
				"status": appErr.Status,
			},
		}
	}
	return &rpcError{Code: -32603, Message: "internal error"}
}

func writeRPCError(w http.ResponseWriter, status int, id json.RawMessage, code int, msg string) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(rpcResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error:   &rpcError{Code: code, Message: msg},
	})
}
