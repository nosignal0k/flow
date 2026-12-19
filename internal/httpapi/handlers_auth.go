package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/service"
)

type OAuthProvidersResponse struct {
	Body struct {
		Providers []OAuthProviderDTO `json:"providers"`
	}
}

type LoginRequest struct {
	Body struct {
		Identifier string `json:"identifier" minLength:"1"`
		Password   string `json:"password" minLength:"1"`
	}
}

type LoginResponse struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      struct {
		Account AccountDTO `json:"account"`
	}
}

type LogoutResponse struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
}

type MeResponse struct {
	Body struct {
		Account         AccountDTO         `json:"account"`
		OAuthIdentities []OAuthIdentityDTO `json:"oauth_identities"`
		AdminTeamIDs    []string           `json:"admin_team_ids"`
		AdminProjectIDs []string           `json:"admin_project_ids"`
	}
}

type UpdateMeRequest struct {
	Body struct {
		DisplayName *string `json:"display_name,omitempty"`
		Locale      *string `json:"locale,omitempty"`
		Theme       *string `json:"theme,omitempty"`
	}
}

type AccountResponse struct {
	Body struct {
		Account AccountDTO `json:"account"`
	}
}

type ChangePasswordRequest struct {
	Body struct {
		CurrentPassword string `json:"current_password,omitempty"`
		NewPassword     string `json:"new_password" minLength:"8" maxLength:"128"`
	}
}

type UnlinkOAuthRequest struct {
	ID string `path:"id"`
}

type ListTokensResponse struct {
	Body struct {
		Tokens []APITokenDTO `json:"tokens"`
	}
}

type CreateTokenRequest struct {
	Body struct {
		Name          string `json:"name" minLength:"1" maxLength:"64"`
		ExpiresInDays *int   `json:"expires_in_days,omitempty"`
	}
}

type CreateTokenResponse struct {
	Body struct {
		APIToken APITokenDTO `json:"api_token"`
		Token    string      `json:"token"`
	}
}

type RevokePersonalTokenRequest struct {
	TokenID string `path:"token_id"`
}

func (s *Server) registerAuthRoutes() {
	huma.Register(s.api, huma.Operation{
		OperationID: "list-oauth-providers",
		Method:      http.MethodGet,
		Path:        "/api/v1/auth/providers",
		Summary:     "List configured OAuth/OIDC login providers",
		Tags:        []string{"Auth"},
	}, func(ctx context.Context, _ *struct{}) (*OAuthProvidersResponse, error) {
		resp := &OAuthProvidersResponse{}
		resp.Body.Providers = toOAuthProviderDTOs(s.svc.ListOAuthProviders())
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "auth-login",
		Method:      http.MethodPost,
		Path:        "/api/v1/auth/login",
		Summary:     "Sign in with local username/email and password",
		Tags:        []string{"Auth"},
	}, func(ctx context.Context, in *LoginRequest) (*LoginResponse, error) {
		if err := s.checkRateLimit(ctx); err != nil {
			return nil, err
		}
		acc, sessToken, err := s.svc.LoginLocal(ctx, in.Body.Identifier, in.Body.Password, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &LoginResponse{
			SetCookie: s.buildSessionCookie(sessToken, isSecureFromCtx(ctx)),
		}
		resp.Body.Account = toAccountDTO(acc)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "auth-logout",
		Method:        http.MethodPost,
		Path:          "/api/v1/auth/logout",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Sign out and revoke current web session",
		Tags:          []string{"Auth"},
	}, func(ctx context.Context, _ *struct{}) (*LogoutResponse, error) {
		if p, ok := principalFromCtx(ctx); ok {
			if err := s.svc.Logout(ctx, *p, metaFromCtx(ctx)); err != nil {
				return nil, mapServiceErr(err)
			}
		}
		return &LogoutResponse{
			SetCookie: s.clearSessionCookie(isSecureFromCtx(ctx)),
		}, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "auth-me",
		Method:      http.MethodGet,
		Path:        "/api/v1/auth/me",
		Summary:     "Get current authenticated account, OAuth bindings, and admin scope",
		Tags:        []string{"Auth"},
	}, func(ctx context.Context, _ *struct{}) (*MeResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		me, err := s.svc.GetMe(ctx, p)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &MeResponse{}
		resp.Body.Account = toAccountDTO(me.Account)
		resp.Body.OAuthIdentities = make([]OAuthIdentityDTO, 0, len(me.OAuthIdentities))
		for _, o := range me.OAuthIdentities {
			resp.Body.OAuthIdentities = append(resp.Body.OAuthIdentities, toOAuthIdentityDTO(o))
		}
		resp.Body.AdminTeamIDs = make([]string, 0, len(me.AdminTeamIDs))
		for _, id := range me.AdminTeamIDs {
			resp.Body.AdminTeamIDs = append(resp.Body.AdminTeamIDs, id.String())
		}
		resp.Body.AdminProjectIDs = make([]string, 0, len(me.AdminProjectIDs))
		for _, id := range me.AdminProjectIDs {
			resp.Body.AdminProjectIDs = append(resp.Body.AdminProjectIDs, id.String())
		}
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "auth-update-me",
		Method:      http.MethodPatch,
		Path:        "/api/v1/auth/me",
		Summary:     "Update current user's display name, locale, and theme",
		Tags:        []string{"Auth"},
	}, func(ctx context.Context, in *UpdateMeRequest) (*AccountResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		var loc *model.Locale
		if in.Body.Locale != nil {
			l := model.Locale(*in.Body.Locale)
			loc = &l
		}
		var th *model.Theme
		if in.Body.Theme != nil {
			t := model.Theme(*in.Body.Theme)
			th = &t
		}
		acc, err := s.svc.UpdateProfile(ctx, p, service.UpdateProfileInput{
			DisplayName: in.Body.DisplayName,
			Locale:      loc,
			Theme:       th,
		})
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &AccountResponse{}
		resp.Body.Account = toAccountDTO(acc)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "auth-change-password",
		Method:        http.MethodPost,
		Path:          "/api/v1/auth/me/password",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Change current human user's password",
		Tags:          []string{"Auth"},
	}, func(ctx context.Context, in *ChangePasswordRequest) (*struct{}, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		if err := s.svc.ChangePassword(ctx, p, in.Body.CurrentPassword, in.Body.NewPassword, metaFromCtx(ctx)); err != nil {
			return nil, mapServiceErr(err)
		}
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "auth-unlink-oauth",
		Method:        http.MethodDelete,
		Path:          "/api/v1/auth/me/oauth/{id}",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Unlink a third-party OAuth identity from the current account",
		Tags:          []string{"Auth"},
	}, func(ctx context.Context, in *UnlinkOAuthRequest) (*struct{}, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		identID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		if err := s.svc.UnlinkOAuthIdentity(ctx, p, identID, metaFromCtx(ctx)); err != nil {
			return nil, mapServiceErr(err)
		}
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-personal-tokens",
		Method:      http.MethodGet,
		Path:        "/api/v1/auth/me/tokens",
		Summary:     "List current user's personal API tokens",
		Tags:        []string{"Auth"},
	}, func(ctx context.Context, _ *struct{}) (*ListTokensResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		tokens, err := s.svc.ListPersonalTokens(ctx, p)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListTokensResponse{}
		resp.Body.Tokens = make([]APITokenDTO, 0, len(tokens))
		for _, t := range tokens {
			resp.Body.Tokens = append(resp.Body.Tokens, toAPITokenDTO(t))
		}
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "create-personal-token",
		Method:        http.MethodPost,
		Path:          "/api/v1/auth/me/tokens",
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a personal Bearer API token (plaintext shown once)",
		Tags:          []string{"Auth"},
	}, func(ctx context.Context, in *CreateTokenRequest) (*CreateTokenResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		tok, plain, err := s.svc.CreatePersonalToken(ctx, p, in.Body.Name, in.Body.ExpiresInDays, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &CreateTokenResponse{}
		resp.Body.APIToken = toAPITokenDTO(tok)
		resp.Body.Token = plain
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "revoke-personal-token",
		Method:        http.MethodDelete,
		Path:          "/api/v1/auth/me/tokens/{token_id}",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Revoke a personal API token immediately",
		Tags:          []string{"Auth"},
	}, func(ctx context.Context, in *RevokePersonalTokenRequest) (*struct{}, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		tokID, err := parseUUIDParam(in.TokenID, "token_id")
		if err != nil {
			return nil, err
		}
		if err := s.svc.RevokePersonalToken(ctx, p, tokID, metaFromCtx(ctx)); err != nil {
			return nil, mapServiceErr(err)
		}
		return nil, nil
	})
}

func (s *Server) handleOAuthStart(w http.ResponseWriter, r *http.Request) {
	if err := s.checkRateLimit(r.Context()); err != nil {
		w.Header().Set("Retry-After", "60")
		writeProblem(w, http.StatusTooManyRequests, service.CodeRateLimited, "too many requests; please retry shortly")
		return
	}
	provider := model.OAuthProvider(chi.URLParam(r, "provider"))
	q := r.URL.Query()
	caller, _ := principalFromCtx(r.Context())

	res, err := s.svc.StartOAuth(r.Context(), service.OAuthStartInput{
		Provider:    provider,
		Mode:        q.Get("mode"),
		InviteToken: q.Get("invite_token"),
		Username:    q.Get("username"),
		DisplayName: q.Get("display_name"),
		RedirectTo:  q.Get("redirect_to"),
	}, caller)
	if err != nil {
		apiErr := mapServiceErr(err).(*APIError)
		writeProblem(w, apiErr.Status, apiErr.Code, apiErr.Detail)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     auth.OAuthStateCookieName,
		Value:    res.StateCookie,
		Path:     "/api/v1/auth/oauth",
		HttpOnly: true,
		Secure:   isSecureFromCtx(r.Context()),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})
	http.Redirect(w, r, res.AuthURL, http.StatusFound)
}

func (s *Server) handleOAuthCallback(w http.ResponseWriter, r *http.Request) {
	if err := s.checkRateLimit(r.Context()); err != nil {
		w.Header().Set("Retry-After", "60")
		writeProblem(w, http.StatusTooManyRequests, service.CodeRateLimited, "too many requests; please retry shortly")
		return
	}
	provider := model.OAuthProvider(chi.URLParam(r, "provider"))
	stateCookieVal := ""
	if c, err := r.Cookie(auth.OAuthStateCookieName); err == nil {
		stateCookieVal = c.Value
	}
	// Always clear ephemeral OAuth state cookie immediately
	http.SetCookie(w, &http.Cookie{
		Name:     auth.OAuthStateCookieName,
		Value:    "",
		Path:     "/api/v1/auth/oauth",
		HttpOnly: true,
		Secure:   isSecureFromCtx(r.Context()),
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})

	if providerErr := r.URL.Query().Get("error"); providerErr != "" {
		res := s.svc.HandleOAuthProviderError(r.Context(), provider, stateCookieVal, providerErr, metaFromCtx(r.Context()))
		http.Redirect(w, r, res.RedirectURL, http.StatusFound)
		return
	}

	caller, _ := principalFromCtx(r.Context())
	res := s.svc.HandleOAuthCallback(
		r.Context(),
		provider,
		r.URL.Query().Get("code"),
		r.URL.Query().Get("state"),
		stateCookieVal,
		caller,
		metaFromCtx(r.Context()),
	)
	if res.SessionToken != "" {
		c := s.buildSessionCookie(res.SessionToken, isSecureFromCtx(r.Context()))
		http.SetCookie(w, &c)
	}
	http.Redirect(w, r, res.RedirectURL, http.StatusFound)
}
