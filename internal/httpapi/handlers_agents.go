package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/service"
)

type ListAgentsRequest struct {
	Mine bool `query:"mine"`
}

type ListAgentsResponse struct {
	Body struct {
		Agents []AgentDTO `json:"agents"`
	}
}

type AgentResponse struct {
	Body struct {
		Agent AgentDTO `json:"agent"`
	}
}

type CreateAgentRequest struct {
	Body struct {
		Username    string   `json:"username" minLength:"2" maxLength:"32"`
		DisplayName string   `json:"display_name" minLength:"1" maxLength:"64"`
		TeamIDs     []string `json:"team_ids,omitempty"`
		ProjectIDs  []string `json:"project_ids,omitempty"`
	}
}

type UpdateAgentRequest struct {
	ID   string `path:"id"`
	Body struct {
		DisplayName string `json:"display_name" minLength:"1" maxLength:"64"`
	}
}

type AgentIDRequest struct {
	ID string `path:"id"`
}

type CreateAgentTokenRequest struct {
	ID   string `path:"id"`
	Body struct {
		Name          string `json:"name" minLength:"1" maxLength:"64"`
		ExpiresInDays *int   `json:"expires_in_days,omitempty"`
	}
}

type RevokeAgentTokenRequest struct {
	ID      string `path:"id"`
	TokenID string `path:"token_id"`
}

func (s *Server) registerAgentRoutes() {
	huma.Register(s.api, huma.Operation{
		OperationID: "list-agents",
		Method:      http.MethodGet,
		Path:        "/api/v1/agents",
		Summary:     "List accessible or owned Agent accounts",
		Tags:        []string{"Agents"},
	}, func(ctx context.Context, in *ListAgentsRequest) (*ListAgentsResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		recs, err := s.svc.ListAgents(ctx, p, in.Mine)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListAgentsResponse{}
		resp.Body.Agents = make([]AgentDTO, 0, len(recs))
		for _, r := range recs {
			resp.Body.Agents = append(resp.Body.Agents, toAgentDTO(r))
		}
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "create-agent",
		Method:        http.MethodPost,
		Path:          "/api/v1/agents",
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a new independent Agent account owned by the caller",
		Tags:          []string{"Agents"},
	}, func(ctx context.Context, in *CreateAgentRequest) (*AgentResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		teamIDs := make([]uuid.UUID, 0, len(in.Body.TeamIDs))
		for _, raw := range in.Body.TeamIDs {
			id, err := parseUUIDParam(raw, "team_ids")
			if err != nil {
				return nil, err
			}
			teamIDs = append(teamIDs, id)
		}
		projectIDs := make([]uuid.UUID, 0, len(in.Body.ProjectIDs))
		for _, raw := range in.Body.ProjectIDs {
			id, err := parseUUIDParam(raw, "project_ids")
			if err != nil {
				return nil, err
			}
			projectIDs = append(projectIDs, id)
		}
		rec, err := s.svc.CreateAgent(ctx, p, service.CreateAgentInput{
			Username:    in.Body.Username,
			DisplayName: in.Body.DisplayName,
			TeamIDs:     teamIDs,
			ProjectIDs:  projectIDs,
		}, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &AgentResponse{}
		resp.Body.Agent = toAgentDTO(rec)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "update-agent",
		Method:      http.MethodPatch,
		Path:        "/api/v1/agents/{id}",
		Summary:     "Update an Agent's display name (Agent owner or Global Admin)",
		Tags:        []string{"Agents"},
	}, func(ctx context.Context, in *UpdateAgentRequest) (*AgentResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		rec, err := s.svc.UpdateAgent(ctx, p, id, in.Body.DisplayName, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &AgentResponse{}
		resp.Body.Agent = toAgentDTO(rec)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "disable-agent",
		Method:      http.MethodPost,
		Path:        "/api/v1/agents/{id}/disable",
		Summary:     "Globally disable an Agent and revoke its tokens (Agent owner or Global Admin ONLY)",
		Tags:        []string{"Agents"},
	}, func(ctx context.Context, in *AgentIDRequest) (*AgentResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		rec, err := s.svc.DisableAgent(ctx, p, id, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &AgentResponse{}
		resp.Body.Agent = toAgentDTO(rec)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "enable-agent",
		Method:      http.MethodPost,
		Path:        "/api/v1/agents/{id}/enable",
		Summary:     "Re-enable a globally disabled Agent (Agent owner or Global Admin ONLY)",
		Tags:        []string{"Agents"},
	}, func(ctx context.Context, in *AgentIDRequest) (*AgentResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		rec, err := s.svc.EnableAgent(ctx, p, id, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &AgentResponse{}
		resp.Body.Agent = toAgentDTO(rec)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-agent-tokens",
		Method:      http.MethodGet,
		Path:        "/api/v1/agents/{id}/tokens",
		Summary:     "List Bearer API tokens for an Agent (Agent owner or Global Admin)",
		Tags:        []string{"Agents"},
	}, func(ctx context.Context, in *AgentIDRequest) (*ListTokensResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		tokens, err := s.svc.ListAgentTokens(ctx, p, id)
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
		OperationID:   "create-agent-token",
		Method:        http.MethodPost,
		Path:          "/api/v1/agents/{id}/tokens",
		DefaultStatus: http.StatusCreated,
		Summary:       "Issue a Bearer API token for an Agent (plaintext returned once)",
		Tags:          []string{"Agents"},
	}, func(ctx context.Context, in *CreateAgentTokenRequest) (*CreateTokenResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		tok, plain, err := s.svc.CreateAgentToken(ctx, p, id, in.Body.Name, in.Body.ExpiresInDays, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &CreateTokenResponse{}
		resp.Body.APIToken = toAPITokenDTO(tok)
		resp.Body.Token = plain
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "revoke-agent-token",
		Method:        http.MethodDelete,
		Path:          "/api/v1/agents/{id}/tokens/{token_id}",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Revoke an Agent Bearer API token immediately",
		Tags:          []string{"Agents"},
	}, func(ctx context.Context, in *RevokeAgentTokenRequest) (*struct{}, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		agentID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		tokenID, err := parseUUIDParam(in.TokenID, "token_id")
		if err != nil {
			return nil, err
		}
		if err := s.svc.RevokeAgentToken(ctx, p, agentID, tokenID, metaFromCtx(ctx)); err != nil {
			return nil, mapServiceErr(err)
		}
		return nil, nil
	})
}
