package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/version"
)

type HealthResponse struct {
	Status int
	Body   struct {
		Status   string `json:"status"`
		Database string `json:"database"`
		Version  string `json:"version"`
	}
}

type SetupStatusResponse struct {
	Body struct {
		Initialized     bool               `json:"initialized"`
		DefaultTimezone string             `json:"default_timezone"`
		OAuthProviders  []OAuthProviderDTO `json:"oauth_providers"`
	}
}

type SetupInitRequest struct {
	Body struct {
		Username        string  `json:"username" minLength:"2" maxLength:"32"`
		DisplayName     string  `json:"display_name" minLength:"1" maxLength:"64"`
		Email           *string `json:"email,omitempty"`
		Password        string  `json:"password" minLength:"8" maxLength:"128"`
		DefaultTimezone string  `json:"default_timezone,omitempty"`
		Locale          string  `json:"locale,omitempty"`
	}
}

type SetupInitResponse struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      struct {
		Account       AccountDTO `json:"account"`
		InitializedAt string     `json:"initialized_at"`
	}
}

type SetupRestoreRequest struct{}

func (s *Server) registerHealthAndSetupRoutes() {
	healthHandler := func(ctx context.Context, _ *struct{}) (*HealthResponse, error) {
		resp := &HealthResponse{Status: http.StatusOK}
		resp.Body.Status = "ok"
		resp.Body.Database = "ok"
		resp.Body.Version = version.Version
		if err := s.svc.Ping(ctx); err != nil {
			resp.Status = http.StatusServiceUnavailable
			resp.Body.Status = "degraded"
			resp.Body.Database = "unavailable"
		}
		return resp, nil
	}

	huma.Register(s.api, huma.Operation{
		OperationID: "get-health",
		Method:      http.MethodGet,
		Path:        "/api/v1/health",
		Summary:     "Health check",
		Tags:        []string{"System"},
	}, healthHandler)

	huma.Register(s.api, huma.Operation{
		OperationID: "get-healthz",
		Method:      http.MethodGet,
		Path:        "/api/healthz",
		Summary:     "Health check alias",
		Tags:        []string{"System"},
		Hidden:      true,
	}, healthHandler)

	huma.Register(s.api, huma.Operation{
		OperationID: "get-setup-status",
		Method:      http.MethodGet,
		Path:        "/api/v1/setup/status",
		Summary:     "Get instance initialization status and configured OAuth providers",
		Tags:        []string{"Setup"},
	}, func(ctx context.Context, _ *struct{}) (*SetupStatusResponse, error) {
		st, err := s.svc.GetSetupStatus(ctx)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &SetupStatusResponse{}
		resp.Body.Initialized = st.Initialized
		resp.Body.DefaultTimezone = st.DefaultTimezone
		resp.Body.OAuthProviders = toOAuthProviderDTOs(st.OAuthProviders)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "post-setup-init",
		Method:        http.MethodPost,
		Path:          "/api/v1/setup/init",
		DefaultStatus: http.StatusCreated,
		Summary:       "First-run instance initialization creating the Global Admin",
		Tags:          []string{"Setup"},
	}, func(ctx context.Context, in *SetupInitRequest) (*SetupInitResponse, error) {
		if err := s.checkRateLimit(ctx); err != nil {
			return nil, err
		}
		res, err := s.svc.InitializeInstance(ctx, service.SetupInitInput{
			Username:        in.Body.Username,
			DisplayName:     in.Body.DisplayName,
			Email:           in.Body.Email,
			Password:        in.Body.Password,
			DefaultTimezone: in.Body.DefaultTimezone,
			Locale:          in.Body.Locale,
		}, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &SetupInitResponse{
			SetCookie: s.buildSessionCookie(res.SessionToken, isSecureFromCtx(ctx)),
		}
		resp.Body.Account = toAccountDTO(res.Account)
		resp.Body.InitializedAt = res.InitializedAt.UTC().Format(time.RFC3339)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "post-setup-restore",
		Method:      http.MethodPost,
		Path:        "/api/v1/setup/restore",
		Summary:     "Restore instance from JSON backup (Milestone 5)",
		Tags:        []string{"Setup"},
	}, func(ctx context.Context, _ *SetupRestoreRequest) (*struct{}, error) {
		return nil, &APIError{
			Title:  http.StatusText(http.StatusNotImplemented),
			Status: http.StatusNotImplemented,
			Detail: "backup restore will be implemented in Milestone 5",
			Code:   service.CodeNotImplemented,
		}
	})
}
