package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/mcp"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/sse"
	"github.com/nosignal0k/flow/internal/version"
	"github.com/nosignal0k/flow/internal/webui"
)

// APIError implements huma.StatusError with a stable machine-readable Code field alongside RFC 9457 fields.
type APIError struct {
	Title  string              `json:"title,omitempty"`
	Status int                 `json:"status,omitempty"`
	Detail string              `json:"detail,omitempty"`
	Code   string              `json:"code,omitempty"`
	Errors []*huma.ErrorDetail `json:"errors,omitempty"`
}

func (e *APIError) Error() string  { return e.Detail }
func (e *APIError) GetStatus() int { return e.Status }

func defaultCodeForStatus(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return service.CodeUnauthorized
	case http.StatusForbidden:
		return service.CodeForbidden
	case http.StatusNotFound:
		return service.CodeNotFound
	case http.StatusConflict:
		return service.CodeConflict
	case http.StatusUnprocessableEntity, http.StatusBadRequest:
		return service.CodeValidationError
	case http.StatusRequestEntityTooLarge:
		return service.CodeBackupTooLarge
	case http.StatusTooManyRequests:
		return service.CodeRateLimited
	case http.StatusNotImplemented:
		return service.CodeNotImplemented
	default:
		return service.CodeInternalError
	}
}

func init() {
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		details := make([]*huma.ErrorDetail, 0, len(errs))
		for _, err := range errs {
			if err == nil {
				continue
			}
			var ed *huma.ErrorDetail
			if errors.As(err, &ed) {
				details = append(details, ed)
			} else {
				details = append(details, &huma.ErrorDetail{Message: err.Error()})
			}
		}
		return &APIError{
			Title:  http.StatusText(status),
			Status: status,
			Detail: msg,
			Code:   defaultCodeForStatus(status),
			Errors: details,
		}
	}
}

func mapServiceErr(err error) error {
	if err == nil {
		return nil
	}
	var appErr *service.AppError
	if errors.As(err, &appErr) {
		return &APIError{
			Title:  http.StatusText(appErr.Status),
			Status: appErr.Status,
			Detail: appErr.Detail,
			Code:   appErr.Code,
		}
	}
	return &APIError{
		Title:  http.StatusText(http.StatusInternalServerError),
		Status: http.StatusInternalServerError,
		Detail: "internal server error",
		Code:   service.CodeInternalError,
	}
}

func requirePrincipal(ctx context.Context) (service.Principal, error) {
	p, ok := principalFromCtx(ctx)
	if !ok {
		return service.Principal{}, &APIError{
			Title:  http.StatusText(http.StatusUnauthorized),
			Status: http.StatusUnauthorized,
			Detail: "authentication required",
			Code:   service.CodeUnauthorized,
		}
	}
	return *p, nil
}

func parseUUIDParam(raw, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return uuid.Nil, &APIError{
			Title:  http.StatusText(http.StatusUnprocessableEntity),
			Status: http.StatusUnprocessableEntity,
			Detail: "invalid UUID for " + field,
			Code:   service.CodeValidationError,
		}
	}
	return id, nil
}

// Server wraps chi router, huma OpenAPI 3.1 API, SSE Hub, rate limiters, and optional static SPA handler.
type Server struct {
	router            chi.Router
	api               huma.API
	svc               *service.Service
	cfg               config.Config
	sseHub            *sse.Hub
	authLimiter       *auth.KeyRateLimiter
	bearerFailLimiter *auth.KeyRateLimiter
}

// NewServer constructs the full HTTP server handler. staticFS may be nil when building without embedded SPA assets.
func NewServer(svc *service.Service, cfg config.Config, staticFS fs.FS) *Server {
	hub := sse.NewHub()
	svc.SetEventPublisher(hub)
	s := &Server{
		svc:    svc,
		cfg:    cfg,
		sseHub: hub,
		// 10 auth/invite attempts per minute burst 20 per IP
		authLimiter: auth.NewKeyRateLimiter(rate.Limit(10.0/60.0), 20, 15*time.Minute),
		// 10 failed Bearer token verification attempts per minute burst 20 per IP (valid tokens unthrottled)
		bearerFailLimiter: auth.NewKeyRateLimiter(rate.Limit(10.0/60.0), 20, 15*time.Minute),
	}

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(securityHeadersMiddleware)
	r.Use(s.clientMetaMiddleware)
	r.Use(s.authAndCSRFMiddleware)

	humaCfg := huma.DefaultConfig("flow API", version.Version)
	humaCfg.Info.Description = "Self-hosted minimalist team & Agent project management system API."
	humaCfg.OpenAPIPath = "/api/openapi"
	humaCfg.DocsPath = "/api/docs"
	humaCfg.SchemasPath = "/api/schemas"
	humaCfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearerAuth": {
			Type:         "http",
			Scheme:       "bearer",
			BearerFormat: "flow_pat / flow_agt",
			Description:  "Personal (flow_pat_...) or Agent (flow_agt_...) Bearer API token.",
		},
		"cookieAuth": {
			Type:        "apiKey",
			In:          "cookie",
			Name:        cfg.SessionCookieName,
			Description: "HttpOnly web session cookie (mutating requests require X-Flow-CSRF: 1 header).",
		},
	}
	humaCfg.Security = []map[string][]string{
		{"bearerAuth": {}},
		{"cookieAuth": {}},
	}

	s.router = r
	s.api = humachi.New(r, humaCfg)

	// Register M1, M2, M3, M4 & M5 routes
	s.registerHealthAndSetupRoutes()
	s.registerAuthRoutes()
	s.registerInviteRoutes()
	s.registerOrgRoutes()
	s.registerAgentRoutes()
	s.registerTaskRoutes()
	s.registerSessionAndInboxRoutes()
	s.registerWebhookRoutes()
	s.registerBackupRoutes()

	// Streamable HTTP MCP server (/mcp) — strictly Bearer-authenticated
	mcpSrv := mcp.NewServer(svc, func() ([]byte, error) {
		return json.Marshal(s.api.OpenAPI())
	})
	r.Handle("/mcp", s.mcpBearerAuthMiddleware(mcpSrv))

	// Real-time SSE stream (/api/v1/events)
	r.Get("/api/v1/events", s.handleSSE)

	// OAuth redirect endpoints directly on chi (HTTP 302 + signed HttpOnly state cookie)
	r.Get("/api/v1/auth/oauth/{provider}/start", s.handleOAuthStart)
	r.Get("/api/v1/auth/oauth/{provider}/callback", s.handleOAuthCallback)

	// Static SPA fallback for non-API routes
	webHandler := webui.NewHandler(staticFS)
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, "/api/") || strings.HasPrefix(req.URL.Path, "/mcp/") {
			writeProblem(w, http.StatusNotFound, service.CodeNotFound, "endpoint not found")
			return
		}
		webHandler.ServeHTTP(w, req)
	})

	return s
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

// Close releases server-owned streaming resources (SSE hub connections).
func (s *Server) Close() {
	if s.sseHub != nil {
		s.sseHub.Close()
	}
}

// SSEHub exposes the underlying SSE Hub (useful for testing and graceful shutdown).
func (s *Server) SSEHub() *sse.Hub {
	return s.sseHub
}

// SetAuthRateLimiter replaces the auth/invite rate limiter (useful for deterministic rate-limit tests).
func (s *Server) SetAuthRateLimiter(l *auth.KeyRateLimiter) {
	s.authLimiter = l
}

// SetBearerFailRateLimiter replaces the failed-Bearer-auth rate limiter (useful for deterministic tests).
func (s *Server) SetBearerFailRateLimiter(l *auth.KeyRateLimiter) {
	s.bearerFailLimiter = l
}

func (s *Server) checkRateLimit(ctx context.Context) error {
	key := metaFromCtx(ctx).IPAddress
	if key == "" {
		key = "unknown"
	}
	if !s.authLimiter.Allow(key) {
		return &APIError{
			Title:  http.StatusText(http.StatusTooManyRequests),
			Status: http.StatusTooManyRequests,
			Detail: "too many requests; please retry shortly",
			Code:   service.CodeRateLimited,
		}
	}
	return nil
}
