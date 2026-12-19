package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/nosignal0k/flow/internal/service"
)

type CreateInviteRequest struct {
	Body struct {
		Note           string `json:"note,omitempty" maxLength:"200"`
		ExpiresInHours *int   `json:"expires_in_hours,omitempty"`
	}
}

type CreateInviteResponse struct {
	Body struct {
		Invite    InviteLinkDTO `json:"invite"`
		Token     string        `json:"token"`
		InviteURL string        `json:"invite_url"`
	}
}

type ListInvitesResponse struct {
	Body struct {
		Invites []InviteLinkDTO `json:"invites"`
	}
}

type RevokeInviteRequest struct {
	ID string `path:"id"`
}

type ValidateInviteRequest struct {
	Token string `path:"token"`
}

type ValidateInviteResponse struct {
	Body struct {
		Valid          bool               `json:"valid"`
		Note           string             `json:"note"`
		ExpiresAt      string             `json:"expires_at"`
		OAuthProviders []OAuthProviderDTO `json:"oauth_providers"`
	}
}

type RegisterByInviteRequest struct {
	Body struct {
		Token       string  `json:"token" minLength:"1"`
		Username    string  `json:"username" minLength:"2" maxLength:"32"`
		DisplayName string  `json:"display_name" minLength:"1" maxLength:"64"`
		Email       *string `json:"email,omitempty"`
		Password    string  `json:"password" minLength:"8" maxLength:"128"`
		Locale      string  `json:"locale,omitempty"`
	}
}

type RegisterByInviteResponse struct {
	SetCookie http.Cookie `header:"Set-Cookie"`
	Body      struct {
		Account AccountDTO `json:"account"`
	}
}

func (s *Server) registerInviteRoutes() {
	huma.Register(s.api, huma.Operation{
		OperationID:   "create-invite",
		Method:        http.MethodPost,
		Path:          "/api/v1/admin/invites",
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a one-time registration invite link (Global Admin only)",
		Tags:          []string{"Invites"},
	}, func(ctx context.Context, in *CreateInviteRequest) (*CreateInviteResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		res, err := s.svc.CreateInvite(ctx, p, in.Body.Note, in.Body.ExpiresInHours, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &CreateInviteResponse{}
		resp.Body.Invite = toInviteLinkDTO(res.Invite, time.Now().UTC())
		resp.Body.Token = res.Token
		resp.Body.InviteURL = res.InviteURL
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-invites",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/invites",
		Summary:     "List all invite links (Global Admin only)",
		Tags:        []string{"Invites"},
	}, func(ctx context.Context, _ *struct{}) (*ListInvitesResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		invites, err := s.svc.ListInvites(ctx, p)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		now := time.Now().UTC()
		resp := &ListInvitesResponse{}
		resp.Body.Invites = make([]InviteLinkDTO, 0, len(invites))
		for _, inv := range invites {
			resp.Body.Invites = append(resp.Body.Invites, toInviteLinkDTO(inv, now))
		}
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "revoke-invite",
		Method:        http.MethodDelete,
		Path:          "/api/v1/admin/invites/{id}",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Revoke an unused invite link (Global Admin only)",
		Tags:          []string{"Invites"},
	}, func(ctx context.Context, in *RevokeInviteRequest) (*struct{}, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		if err := s.svc.RevokeInvite(ctx, p, id, metaFromCtx(ctx)); err != nil {
			return nil, mapServiceErr(err)
		}
		return nil, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "validate-invite",
		Method:      http.MethodGet,
		Path:        "/api/v1/invites/{token}",
		Summary:     "Validate a public one-time invite token without consuming it",
		Tags:        []string{"Invites"},
	}, func(ctx context.Context, in *ValidateInviteRequest) (*ValidateInviteResponse, error) {
		if err := s.checkRateLimit(ctx); err != nil {
			return nil, err
		}
		res, err := s.svc.ValidateInvite(ctx, in.Token)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ValidateInviteResponse{}
		resp.Body.Valid = res.Valid
		resp.Body.Note = res.Note
		resp.Body.ExpiresAt = res.ExpiresAt.UTC().Format(time.RFC3339)
		resp.Body.OAuthProviders = toOAuthProviderDTOs(res.OAuthProviders)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "register-by-invite",
		Method:        http.MethodPost,
		Path:          "/api/v1/auth/register-by-invite",
		DefaultStatus: http.StatusCreated,
		Summary:       "Register a human account using a one-time invite token",
		Tags:          []string{"Auth", "Invites"},
	}, func(ctx context.Context, in *RegisterByInviteRequest) (*RegisterByInviteResponse, error) {
		if err := s.checkRateLimit(ctx); err != nil {
			return nil, err
		}
		acc, sessToken, err := s.svc.RegisterByInvite(ctx, service.RegisterByInviteInput{
			Token:       in.Body.Token,
			Username:    in.Body.Username,
			DisplayName: in.Body.DisplayName,
			Email:       in.Body.Email,
			Password:    in.Body.Password,
			Locale:      in.Body.Locale,
		}, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &RegisterByInviteResponse{
			SetCookie: s.buildSessionCookie(sessToken, isSecureFromCtx(ctx)),
		}
		resp.Body.Account = toAccountDTO(acc)
		return resp, nil
	})
}
