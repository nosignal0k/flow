package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/service"
)

type ListAccountsRequest struct {
	Kind   string `query:"kind"`
	Status string `query:"status"`
	Q      string `query:"q"`
}

type ListAccountsResponse struct {
	Body struct {
		Accounts []AccountDTO `json:"accounts"`
	}
}

type UpdateAccountStatusRequest struct {
	ID   string `path:"id"`
	Body struct {
		Status string `json:"status" enum:"active,disabled"`
	}
}

type ListTeamsResponse struct {
	Body struct {
		Teams []TeamDTO `json:"teams"`
	}
}

type TeamResponse struct {
	Body struct {
		Team TeamDTO `json:"team"`
	}
}

type CreateTeamRequest struct {
	Body struct {
		Name           string  `json:"name" minLength:"1" maxLength:"80"`
		Timezone       string  `json:"timezone,omitempty"`
		AdminAccountID *string `json:"admin_account_id,omitempty"`
	}
}

type TeamIDRequest struct {
	ID string `path:"id"`
}

type UpdateTeamRequest struct {
	ID   string `path:"id"`
	Body struct {
		Name           *string `json:"name,omitempty"`
		Timezone       *string `json:"timezone,omitempty"`
		AdminAccountID *string `json:"admin_account_id,omitempty"`
	}
}

type ListTeamMembersResponse struct {
	Body struct {
		Members []TeamMemberDTO `json:"members"`
	}
}

type AddTeamMemberRequest struct {
	ID   string `path:"id"`
	Body struct {
		AccountID string `json:"account_id"`
	}
}

type TeamMemberResponse struct {
	Body struct {
		Member TeamMemberDTO `json:"member"`
	}
}

type RemoveTeamMemberRequest struct {
	ID        string `path:"id"`
	AccountID string `path:"account_id"`
}

type ListProjectsRequest struct {
	TeamID string `query:"team_id"`
}

type TeamProjectsPathRequest struct {
	TeamID string `path:"team_id"`
}

type ListProjectsResponse struct {
	Body struct {
		Projects []ProjectDTO `json:"projects"`
	}
}

type ProjectResponse struct {
	Body struct {
		Project ProjectDTO `json:"project"`
	}
}

type CreateProjectRequest struct {
	TeamID string `path:"team_id"`
	Body   struct {
		Name           string  `json:"name" minLength:"1" maxLength:"80"`
		Description    string  `json:"description,omitempty" maxLength:"500"`
		AdminAccountID *string `json:"admin_account_id,omitempty"`
	}
}

type ProjectIDRequest struct {
	ID string `path:"id"`
}

type UpdateProjectRequest struct {
	ID   string `path:"id"`
	Body struct {
		Name           *string `json:"name,omitempty"`
		Description    *string `json:"description,omitempty"`
		AdminAccountID *string `json:"admin_account_id,omitempty"`
	}
}

type ListProjectMembersResponse struct {
	Body struct {
		Members []ProjectMemberDTO `json:"members"`
	}
}

type AddProjectMemberRequest struct {
	ID   string `path:"id"`
	Body struct {
		AccountID string `json:"account_id"`
	}
}

type ProjectMemberResponse struct {
	Body struct {
		Member ProjectMemberDTO `json:"member"`
	}
}

type RemoveProjectMemberRequest struct {
	ID        string `path:"id"`
	AccountID string `path:"account_id"`
}

type ListAuditLogsRequest struct {
	Limit  int `query:"limit" default:"50"`
	Offset int `query:"offset" default:"0"`
}

type ListAuditLogsResponse struct {
	Body struct {
		Logs []AuditLogDTO `json:"logs"`
	}
}

func (s *Server) registerOrgRoutes() {
	// Accounts
	huma.Register(s.api, huma.Operation{
		OperationID: "list-accounts",
		Method:      http.MethodGet,
		Path:        "/api/v1/accounts",
		Summary:     "List accessible accounts",
		Tags:        []string{"Accounts"},
	}, func(ctx context.Context, in *ListAccountsRequest) (*ListAccountsResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		var kindPtr *model.AccountKind
		if in.Kind != "" {
			k := model.AccountKind(in.Kind)
			if k != model.AccountKindHuman && k != model.AccountKindAgent {
				return nil, &APIError{Title: "Unprocessable Entity", Status: http.StatusUnprocessableEntity, Detail: "kind must be human or agent", Code: service.CodeValidationError}
			}
			kindPtr = &k
		}
		var statusPtr *model.AccountStatus
		if in.Status != "" {
			st := model.AccountStatus(in.Status)
			if st != model.AccountStatusActive && st != model.AccountStatusDisabled {
				return nil, &APIError{Title: "Unprocessable Entity", Status: http.StatusUnprocessableEntity, Detail: "status must be active or disabled", Code: service.CodeValidationError}
			}
			statusPtr = &st
		}
		accs, err := s.svc.ListAccounts(ctx, p, kindPtr, statusPtr, in.Q)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListAccountsResponse{}
		resp.Body.Accounts = make([]AccountDTO, 0, len(accs))
		for _, a := range accs {
			resp.Body.Accounts = append(resp.Body.Accounts, toAccountDTO(a))
		}
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "admin-update-account-status",
		Method:      http.MethodPatch,
		Path:        "/api/v1/admin/accounts/{id}/status",
		Summary:     "Enable or globally disable a human or agent account (Global Admin only)",
		Tags:        []string{"Admin", "Accounts"},
	}, func(ctx context.Context, in *UpdateAccountStatusRequest) (*AccountResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		targetID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		acc, err := s.svc.UpdateAccountStatus(ctx, p, targetID, model.AccountStatus(in.Body.Status), metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &AccountResponse{}
		resp.Body.Account = toAccountDTO(acc)
		return resp, nil
	})

	// Teams
	huma.Register(s.api, huma.Operation{
		OperationID: "list-teams",
		Method:      http.MethodGet,
		Path:        "/api/v1/teams",
		Summary:     "List teams visible to caller",
		Tags:        []string{"Teams"},
	}, func(ctx context.Context, _ *struct{}) (*ListTeamsResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		teams, err := s.svc.ListTeams(ctx, p)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListTeamsResponse{}
		resp.Body.Teams = make([]TeamDTO, 0, len(teams))
		for _, t := range teams {
			resp.Body.Teams = append(resp.Body.Teams, toTeamDTO(t))
		}
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "create-team",
		Method:        http.MethodPost,
		Path:          "/api/v1/teams",
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a team and assign its Team Admin (Global Admin only)",
		Tags:          []string{"Teams"},
	}, func(ctx context.Context, in *CreateTeamRequest) (*TeamResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		var adminID *uuid.UUID
		if in.Body.AdminAccountID != nil && *in.Body.AdminAccountID != "" {
			id, err := parseUUIDParam(*in.Body.AdminAccountID, "admin_account_id")
			if err != nil {
				return nil, err
			}
			adminID = &id
		}
		team, err := s.svc.CreateTeam(ctx, p, service.CreateTeamInput{
			Name:           in.Body.Name,
			Timezone:       in.Body.Timezone,
			AdminAccountID: adminID,
		}, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TeamResponse{}
		resp.Body.Team = toTeamDTO(team)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "get-team",
		Method:      http.MethodGet,
		Path:        "/api/v1/teams/{id}",
		Summary:     "Get team details",
		Tags:        []string{"Teams"},
	}, func(ctx context.Context, in *TeamIDRequest) (*TeamResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		team, err := s.svc.GetTeam(ctx, p, id)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TeamResponse{}
		resp.Body.Team = toTeamDTO(team)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "update-team",
		Method:      http.MethodPatch,
		Path:        "/api/v1/teams/{id}",
		Summary:     "Update team name/timezone (Team/Global Admin) or reassign Team Admin (Global Admin only)",
		Tags:        []string{"Teams"},
	}, func(ctx context.Context, in *UpdateTeamRequest) (*TeamResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		var adminID *uuid.UUID
		if in.Body.AdminAccountID != nil && *in.Body.AdminAccountID != "" {
			aid, err := parseUUIDParam(*in.Body.AdminAccountID, "admin_account_id")
			if err != nil {
				return nil, err
			}
			adminID = &aid
		}
		team, err := s.svc.UpdateTeam(ctx, p, id, service.UpdateTeamInput{
			Name:           in.Body.Name,
			Timezone:       in.Body.Timezone,
			AdminAccountID: adminID,
		}, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TeamResponse{}
		resp.Body.Team = toTeamDTO(team)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-team-members",
		Method:      http.MethodGet,
		Path:        "/api/v1/teams/{id}/members",
		Summary:     "List members of a team",
		Tags:        []string{"Teams"},
	}, func(ctx context.Context, in *TeamIDRequest) (*ListTeamMembersResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		members, err := s.svc.ListTeamMembers(ctx, p, id)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListTeamMembersResponse{}
		resp.Body.Members = make([]TeamMemberDTO, 0, len(members))
		for _, m := range members {
			resp.Body.Members = append(resp.Body.Members, toTeamMemberDTO(m))
		}
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "add-team-member",
		Method:        http.MethodPost,
		Path:          "/api/v1/teams/{id}/members",
		DefaultStatus: http.StatusCreated,
		Summary:       "Add an active human or agent account to a team",
		Tags:          []string{"Teams"},
	}, func(ctx context.Context, in *AddTeamMemberRequest) (*TeamMemberResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		teamID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		accID, err := parseUUIDParam(in.Body.AccountID, "account_id")
		if err != nil {
			return nil, err
		}
		m, err := s.svc.AddTeamMember(ctx, p, teamID, accID, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &TeamMemberResponse{}
		resp.Body.Member = toTeamMemberDTO(m)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "remove-team-member",
		Method:        http.MethodDelete,
		Path:          "/api/v1/teams/{id}/members/{account_id}",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove a member or revoke an Agent's access from a team",
		Tags:          []string{"Teams"},
	}, func(ctx context.Context, in *RemoveTeamMemberRequest) (*struct{}, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		teamID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		accID, err := parseUUIDParam(in.AccountID, "account_id")
		if err != nil {
			return nil, err
		}
		if err := s.svc.RemoveTeamMember(ctx, p, teamID, accID, metaFromCtx(ctx)); err != nil {
			return nil, mapServiceErr(err)
		}
		return nil, nil
	})

	// Projects
	huma.Register(s.api, huma.Operation{
		OperationID: "list-projects",
		Method:      http.MethodGet,
		Path:        "/api/v1/projects",
		Summary:     "List all accessible projects across teams",
		Tags:        []string{"Projects"},
	}, func(ctx context.Context, in *ListProjectsRequest) (*ListProjectsResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		var teamID *uuid.UUID
		if in.TeamID != "" {
			tid, err := parseUUIDParam(in.TeamID, "team_id")
			if err != nil {
				return nil, err
			}
			teamID = &tid
		}
		projects, err := s.svc.ListProjects(ctx, p, teamID)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListProjectsResponse{}
		resp.Body.Projects = make([]ProjectDTO, 0, len(projects))
		for _, pr := range projects {
			resp.Body.Projects = append(resp.Body.Projects, toProjectDTO(pr))
		}
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-team-projects",
		Method:      http.MethodGet,
		Path:        "/api/v1/teams/{team_id}/projects",
		Summary:     "List projects within a team",
		Tags:        []string{"Projects"},
	}, func(ctx context.Context, in *TeamProjectsPathRequest) (*ListProjectsResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		tid, err := parseUUIDParam(in.TeamID, "team_id")
		if err != nil {
			return nil, err
		}
		projects, err := s.svc.ListTeamProjects(ctx, p, tid)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListProjectsResponse{}
		resp.Body.Projects = make([]ProjectDTO, 0, len(projects))
		for _, pr := range projects {
			resp.Body.Projects = append(resp.Body.Projects, toProjectDTO(pr))
		}
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "create-project",
		Method:        http.MethodPost,
		Path:          "/api/v1/teams/{team_id}/projects",
		DefaultStatus: http.StatusCreated,
		Summary:       "Create a project within a team (Team Admin or Global Admin)",
		Tags:          []string{"Projects"},
	}, func(ctx context.Context, in *CreateProjectRequest) (*ProjectResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		tid, err := parseUUIDParam(in.TeamID, "team_id")
		if err != nil {
			return nil, err
		}
		var adminID *uuid.UUID
		if in.Body.AdminAccountID != nil && *in.Body.AdminAccountID != "" {
			aid, err := parseUUIDParam(*in.Body.AdminAccountID, "admin_account_id")
			if err != nil {
				return nil, err
			}
			adminID = &aid
		}
		proj, err := s.svc.CreateProject(ctx, p, tid, service.CreateProjectInput{
			Name:           in.Body.Name,
			Description:    in.Body.Description,
			AdminAccountID: adminID,
		}, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ProjectResponse{}
		resp.Body.Project = toProjectDTO(proj)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "get-project",
		Method:      http.MethodGet,
		Path:        "/api/v1/projects/{id}",
		Summary:     "Get project details",
		Tags:        []string{"Projects"},
	}, func(ctx context.Context, in *ProjectIDRequest) (*ProjectResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		proj, err := s.svc.GetProject(ctx, p, id)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ProjectResponse{}
		resp.Body.Project = toProjectDTO(proj)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "update-project",
		Method:      http.MethodPatch,
		Path:        "/api/v1/projects/{id}",
		Summary:     "Update project details (Project/Team/Global Admin) or reassign Project Admin (Team/Global Admin)",
		Tags:        []string{"Projects"},
	}, func(ctx context.Context, in *UpdateProjectRequest) (*ProjectResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		var adminID *uuid.UUID
		if in.Body.AdminAccountID != nil && *in.Body.AdminAccountID != "" {
			aid, err := parseUUIDParam(*in.Body.AdminAccountID, "admin_account_id")
			if err != nil {
				return nil, err
			}
			adminID = &aid
		}
		proj, err := s.svc.UpdateProject(ctx, p, id, service.UpdateProjectInput{
			Name:           in.Body.Name,
			Description:    in.Body.Description,
			AdminAccountID: adminID,
		}, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ProjectResponse{}
		resp.Body.Project = toProjectDTO(proj)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID: "list-project-members",
		Method:      http.MethodGet,
		Path:        "/api/v1/projects/{id}/members",
		Summary:     "List members of a project",
		Tags:        []string{"Projects"},
	}, func(ctx context.Context, in *ProjectIDRequest) (*ListProjectMembersResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		id, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		members, err := s.svc.ListProjectMembers(ctx, p, id)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListProjectMembersResponse{}
		resp.Body.Members = make([]ProjectMemberDTO, 0, len(members))
		for _, m := range members {
			resp.Body.Members = append(resp.Body.Members, toProjectMemberDTO(m))
		}
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "add-project-member",
		Method:        http.MethodPost,
		Path:          "/api/v1/projects/{id}/members",
		DefaultStatus: http.StatusCreated,
		Summary:       "Add an existing team member into a project",
		Tags:          []string{"Projects"},
	}, func(ctx context.Context, in *AddProjectMemberRequest) (*ProjectMemberResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		projID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		accID, err := parseUUIDParam(in.Body.AccountID, "account_id")
		if err != nil {
			return nil, err
		}
		m, err := s.svc.AddProjectMember(ctx, p, projID, accID, metaFromCtx(ctx))
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ProjectMemberResponse{}
		resp.Body.Member = toProjectMemberDTO(m)
		return resp, nil
	})

	huma.Register(s.api, huma.Operation{
		OperationID:   "remove-project-member",
		Method:        http.MethodDelete,
		Path:          "/api/v1/projects/{id}/members/{account_id}",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Remove a member from a project",
		Tags:          []string{"Projects"},
	}, func(ctx context.Context, in *RemoveProjectMemberRequest) (*struct{}, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		projID, err := parseUUIDParam(in.ID, "id")
		if err != nil {
			return nil, err
		}
		accID, err := parseUUIDParam(in.AccountID, "account_id")
		if err != nil {
			return nil, err
		}
		if err := s.svc.RemoveProjectMember(ctx, p, projID, accID, metaFromCtx(ctx)); err != nil {
			return nil, mapServiceErr(err)
		}
		return nil, nil
	})

	// Audit Logs
	huma.Register(s.api, huma.Operation{
		OperationID: "list-audit-logs",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/audit-logs",
		Summary:     "List security audit log entries (Global Admin only)",
		Tags:        []string{"Admin"},
	}, func(ctx context.Context, in *ListAuditLogsRequest) (*ListAuditLogsResponse, error) {
		p, err := requirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		logs, err := s.svc.ListAuditLogs(ctx, p, in.Limit, in.Offset)
		if err != nil {
			return nil, mapServiceErr(err)
		}
		resp := &ListAuditLogsResponse{}
		resp.Body.Logs = make([]AuditLogDTO, 0, len(logs))
		for _, l := range logs {
			resp.Body.Logs = append(resp.Body.Logs, toAuditLogDTO(l))
		}
		return resp, nil
	})
}
