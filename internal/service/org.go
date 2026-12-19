package service

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/domain/schedule"
	"github.com/nosignal0k/flow/internal/store"
)

type CreateTeamInput struct {
	Name           string
	Timezone       string
	AdminAccountID *uuid.UUID
}

type UpdateTeamInput struct {
	Name           *string
	Timezone       *string
	AdminAccountID *uuid.UUID
}

type CreateProjectInput struct {
	Name           string
	Description    string
	AdminAccountID *uuid.UUID
}

type UpdateProjectInput struct {
	Name           *string
	Description    *string
	AdminAccountID *uuid.UUID
}

type CreateAgentInput struct {
	Username    string
	DisplayName string
	TeamIDs     []uuid.UUID
	ProjectIDs  []uuid.UUID
}

// --- Accounts ---

func (s *Service) ListAccounts(ctx context.Context, p Principal, kind *model.AccountKind, status *model.AccountStatus, q string) ([]model.Account, error) {
	filter := store.AccountFilter{
		Kind:   kind,
		Status: status,
		Query:  q,
	}
	isGlobalOrTeamAdmin := p.Account.IsGlobalAdmin
	if !isGlobalOrTeamAdmin {
		ok, err := s.store.IsAnyTeamAdmin(ctx, p.Account.ID)
		if err != nil {
			return nil, mapStoreErr(err, "not found", "conflict")
		}
		isGlobalOrTeamAdmin = ok
	}
	if !isGlobalOrTeamAdmin {
		ids, err := s.store.ListVisibleAccountIDsForMember(ctx, p.Account.ID)
		if err != nil {
			return nil, mapStoreErr(err, "not found", "conflict")
		}
		filter.RestrictID = true
		filter.OnlyIDs = ids
	}

	accounts, err := s.store.ListAccounts(ctx, filter)
	if err != nil {
		return nil, mapStoreErr(err, "not found", "conflict")
	}

	// Hide email addresses from non-Global-Admin callers for other users.
	if !p.Account.IsGlobalAdmin {
		for i := range accounts {
			if accounts[i].ID != p.Account.ID {
				accounts[i].Email = nil
			}
		}
	}
	return accounts, nil
}

func (s *Service) collectMemberTaskIDs(ctx context.Context, accountID uuid.UUID, teamID, projectID *uuid.UUID) []uuid.UUID {
	bundles, err := s.store.ListAccessibleTasks(ctx, accountID, false, store.TaskQueryFilter{
		TeamID:    teamID,
		ProjectID: projectID,
	})
	if err != nil {
		return nil
	}
	ids := make([]uuid.UUID, 0, len(bundles))
	for _, b := range bundles {
		if viewerCardRoles(b.Members, accountID).HasAny() {
			ids = append(ids, b.Task.ID)
		}
	}
	return ids
}

func (s *Service) publishOffboardingEvents(ctx context.Context, removedAccountID uuid.UUID, affectedTaskIDs []uuid.UUID) {
	if len(affectedTaskIDs) == 0 {
		s.publishEvents([]uuid.UUID{removedAccountID}, "inbox.changed", map[string]any{})
		return
	}
	for _, tid := range affectedTaskIDs {
		tidStr := tid.String()
		s.publishEvents([]uuid.UUID{removedAccountID}, "task.access_revoked", map[string]any{"task_id": tidStr})
		s.publishEvents([]uuid.UUID{removedAccountID}, "inbox.changed", map[string]any{"task_id": tidStr})
		if updated, err := s.store.GetTaskBundle(ctx, tid); err == nil {
			audience := s.taskAudience(ctx, updated)
			s.publishEvents(audience, "task.updated", map[string]any{"task_id": tidStr})
			s.enqueueWebhookEvent(ctx, audience, "task.offboarding_succession", map[string]any{
				"task_id":            tidStr,
				"removed_account_id": removedAccountID.String(),
				"creator_id":         updated.Task.CreatorID.String(),
				"owner_id":           updated.Task.OwnerID.String(),
			})
			s.enqueueWebhookEvent(ctx, audience, "task.member_changed", map[string]any{
				"task_id":            tidStr,
				"action":             "offboarded",
				"removed_account_id": removedAccountID.String(),
			})
		}
	}
}

func (s *Service) UpdateAccountStatus(ctx context.Context, p Principal, targetID uuid.UUID, newStatus model.AccountStatus, meta RequestMeta) (model.Account, error) {
	if newStatus != model.AccountStatusActive && newStatus != model.AccountStatusDisabled {
		return model.Account{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "status must be active or disabled")
	}
	target, err := s.store.GetAccountByID(ctx, targetID)
	if err != nil {
		return model.Account{}, mapStoreErr(err, "account not found", "conflict")
	}
	holdsAdmin, err := s.store.AccountHoldsActiveAdminRole(ctx, targetID)
	if err != nil {
		return model.Account{}, mapStoreErr(err, "not found", "conflict")
	}
	if err := s.policy.CanChangeAccountStatus(p.Account, target, newStatus, holdsAdmin); err != nil {
		return model.Account{}, mapPolicyErr(err)
	}
	var affectedTasks []uuid.UUID
	if newStatus == model.AccountStatusDisabled {
		affectedTasks = s.collectMemberTaskIDs(ctx, targetID, nil, nil)
	}
	updated, err := s.store.SetAccountStatus(ctx, targetID, newStatus, s.now())
	if err != nil {
		return model.Account{}, mapStoreErr(err, "account not found", "conflict")
	}
	if newStatus == model.AccountStatusDisabled {
		s.publishOffboardingEvents(ctx, targetID, affectedTasks)
	}
	s.audit(ctx, &p.Account.ID, "account.status_changed", "account", targetID.String(), meta, map[string]any{
		"status": newStatus,
		"kind":   target.Kind,
	})
	return updated, nil
}

// --- Agents & Agent Tokens ---

func (s *Service) ListAgents(ctx context.Context, p Principal, mineOnly bool) ([]store.AgentRecord, error) {
	var ownerFilter *uuid.UUID
	if mineOnly {
		id := p.Account.ID
		ownerFilter = &id
	}
	records, err := s.store.ListAgents(ctx, ownerFilter, p.Account.ID, p.Account.IsGlobalAdmin)
	if err != nil {
		return nil, mapStoreErr(err, "not found", "conflict")
	}
	return records, nil
}

func (s *Service) CreateAgent(ctx context.Context, p Principal, in CreateAgentInput, meta RequestMeta) (store.AgentRecord, error) {
	if err := s.policy.CanCreateAgent(p.Account); err != nil {
		return store.AgentRecord{}, mapPolicyErr(err)
	}
	username, err := validateUsername(in.Username)
	if err != nil {
		return store.AgentRecord{}, err
	}
	displayName, err := validateDisplayName(in.DisplayName)
	if err != nil {
		return store.AgentRecord{}, err
	}

	// Deduplicate and authorize optional initial team memberships
	teamSet := make(map[uuid.UUID]model.Team, len(in.TeamIDs))
	dedupTeams := make([]uuid.UUID, 0, len(in.TeamIDs))
	for _, tid := range in.TeamIDs {
		if _, exists := teamSet[tid]; exists {
			continue
		}
		team, err := s.store.GetTeam(ctx, tid)
		if err != nil {
			return store.AgentRecord{}, mapStoreErr(err, "team not found", "conflict")
		}
		if err := s.policy.CanManageTeam(p.Account, team); err != nil {
			return store.AgentRecord{}, mapPolicyErr(err)
		}
		teamSet[tid] = team
		dedupTeams = append(dedupTeams, tid)
	}

	// Deduplicate and authorize optional initial project memberships (project's team must be in teamSet)
	projSeen := make(map[uuid.UUID]bool, len(in.ProjectIDs))
	dedupProjs := make([]uuid.UUID, 0, len(in.ProjectIDs))
	for _, pid := range in.ProjectIDs {
		if projSeen[pid] {
			continue
		}
		proj, err := s.store.GetProject(ctx, pid)
		if err != nil {
			return store.AgentRecord{}, mapStoreErr(err, "project not found", "conflict")
		}
		team, inTeams := teamSet[proj.TeamID]
		if !inTeams {
			return store.AgentRecord{}, newErr(http.StatusUnprocessableEntity, CodeNotTeamMember,
				"agent must be added to the project's team before joining the project")
		}
		if err := s.policy.CanManageProject(p.Account, team, proj); err != nil {
			return store.AgentRecord{}, mapPolicyErr(err)
		}
		projSeen[pid] = true
		dedupProjs = append(dedupProjs, pid)
	}

	ownerID := p.Account.ID
	agent := model.Account{
		ID:            model.NewID(),
		Kind:          model.AccountKindAgent,
		Username:      username,
		DisplayName:   displayName,
		IsGlobalAdmin: false,
		AgentOwnerID:  &ownerID,
		Status:        model.AccountStatusActive,
		Locale:        p.Account.Locale,
		Theme:         model.ThemeSystem,
		CreatedAt:     s.now(),
	}
	rec, err := s.store.CreateAgent(ctx, agent, dedupTeams, dedupProjs)
	if err != nil {
		return store.AgentRecord{}, mapStoreErr(err, "not found", "agent username already exists")
	}

	s.audit(ctx, &p.Account.ID, "agent.created", "agent", rec.Account.ID.String(), meta, map[string]any{
		"username": rec.Account.Username,
	})
	return rec, nil
}

func (s *Service) UpdateAgent(ctx context.Context, p Principal, agentID uuid.UUID, displayName string, meta RequestMeta) (store.AgentRecord, error) {
	rec, err := s.store.GetAgentRecord(ctx, agentID)
	if err != nil {
		return store.AgentRecord{}, mapStoreErr(err, "agent not found", "conflict")
	}
	if err := s.policy.CanManageAgent(p.Account, rec.Account); err != nil {
		return store.AgentRecord{}, mapPolicyErr(err)
	}
	dn, err := validateDisplayName(displayName)
	if err != nil {
		return store.AgentRecord{}, err
	}
	if _, err := s.store.UpdateAccountProfile(ctx, agentID, &dn, nil, nil); err != nil {
		return store.AgentRecord{}, mapStoreErr(err, "agent not found", "conflict")
	}
	s.audit(ctx, &p.Account.ID, "agent.updated", "agent", agentID.String(), meta, map[string]any{"display_name": dn})
	return s.store.GetAgentRecord(ctx, agentID)
}

func (s *Service) DisableAgent(ctx context.Context, p Principal, agentID uuid.UUID, meta RequestMeta) (store.AgentRecord, error) {
	rec, err := s.store.GetAgentRecord(ctx, agentID)
	if err != nil {
		return store.AgentRecord{}, mapStoreErr(err, "agent not found", "conflict")
	}
	// STRICT PRD RULE: ONLY Global Admin or Agent's owner can globally disable an Agent (NOT Team Admin!)
	if err := s.policy.CanGloballyDisableAgent(p.Account, rec.Account); err != nil {
		return store.AgentRecord{}, mapPolicyErr(err)
	}
	affectedTasks := s.collectMemberTaskIDs(ctx, agentID, nil, nil)
	updated, err := s.store.DisableAgentGlobally(ctx, agentID, s.now())
	if err != nil {
		return store.AgentRecord{}, mapStoreErr(err, "agent not found", "conflict")
	}
	s.publishOffboardingEvents(ctx, agentID, affectedTasks)
	s.audit(ctx, &p.Account.ID, "agent.disabled", "agent", agentID.String(), meta, nil)
	return updated, nil
}

func (s *Service) EnableAgent(ctx context.Context, p Principal, agentID uuid.UUID, meta RequestMeta) (store.AgentRecord, error) {
	rec, err := s.store.GetAgentRecord(ctx, agentID)
	if err != nil {
		return store.AgentRecord{}, mapStoreErr(err, "agent not found", "conflict")
	}
	if err := s.policy.CanGloballyDisableAgent(p.Account, rec.Account); err != nil {
		return store.AgentRecord{}, mapPolicyErr(err)
	}
	updated, err := s.store.EnableAgentGlobally(ctx, agentID)
	if err != nil {
		return store.AgentRecord{}, mapStoreErr(err, "agent not found", "conflict")
	}
	s.audit(ctx, &p.Account.ID, "agent.enabled", "agent", agentID.String(), meta, nil)
	return updated, nil
}

func (s *Service) ListAgentTokens(ctx context.Context, p Principal, agentID uuid.UUID) ([]model.APIToken, error) {
	rec, err := s.store.GetAgentRecord(ctx, agentID)
	if err != nil {
		return nil, mapStoreErr(err, "agent not found", "conflict")
	}
	if err := s.policy.CanManageAgent(p.Account, rec.Account); err != nil {
		return nil, mapPolicyErr(err)
	}
	return s.store.ListAPITokensByAccount(ctx, agentID)
}

func (s *Service) CreateAgentToken(ctx context.Context, p Principal, agentID uuid.UUID, name string, expiresInDays *int, meta RequestMeta) (model.APIToken, string, error) {
	rec, err := s.store.GetAgentRecord(ctx, agentID)
	if err != nil {
		return model.APIToken{}, "", mapStoreErr(err, "agent not found", "conflict")
	}
	if err := s.policy.CanManageAgent(p.Account, rec.Account); err != nil {
		return model.APIToken{}, "", mapPolicyErr(err)
	}
	if !rec.Account.IsActive() {
		return model.APIToken{}, "", newErr(http.StatusConflict, CodeConflict, "cannot issue token for disabled agent")
	}
	return s.createTokenForAccount(ctx, agentID, p.Account.ID, auth.PrefixAgentToken, name, expiresInDays, meta)
}

func (s *Service) RevokeAgentToken(ctx context.Context, p Principal, agentID, tokenID uuid.UUID, meta RequestMeta) error {
	rec, err := s.store.GetAgentRecord(ctx, agentID)
	if err != nil {
		return mapStoreErr(err, "agent not found", "conflict")
	}
	if err := s.policy.CanManageAgent(p.Account, rec.Account); err != nil {
		return mapPolicyErr(err)
	}
	if err := s.store.RevokeAPIToken(ctx, tokenID, agentID, s.now()); err != nil {
		return mapStoreErr(err, "API token not found", "conflict")
	}
	s.audit(ctx, &p.Account.ID, "token.revoked", "api_token", tokenID.String(), meta, map[string]any{"agent_id": agentID.String()})
	return nil
}

// --- Teams & Team Members ---

func (s *Service) ListTeams(ctx context.Context, p Principal) ([]model.Team, error) {
	teams, err := s.store.ListTeamsForAccount(ctx, p.Account.ID, p.Account.IsGlobalAdmin)
	if err != nil {
		return nil, mapStoreErr(err, "not found", "conflict")
	}
	return teams, nil
}

func (s *Service) GetTeam(ctx context.Context, p Principal, teamID uuid.UUID) (model.Team, error) {
	team, err := s.store.GetTeam(ctx, teamID)
	if err != nil {
		return model.Team{}, mapStoreErr(err, "team not found", "conflict")
	}
	isMember, err := s.store.IsTeamMember(ctx, teamID, p.Account.ID)
	if err != nil {
		return model.Team{}, mapStoreErr(err, "not found", "conflict")
	}
	if err := s.policy.CanViewTeam(p.Account, team, isMember); err != nil {
		return model.Team{}, mapPolicyErr(err)
	}
	return team, nil
}

func (s *Service) CreateTeam(ctx context.Context, p Principal, in CreateTeamInput, meta RequestMeta) (model.Team, error) {
	if err := s.policy.CanCreateTeam(p.Account); err != nil {
		return model.Team{}, mapPolicyErr(err)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 80 {
		return model.Team{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "team name must be 1-80 characters")
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		settings, err := s.store.GetInstanceSettings(ctx)
		if err == nil && settings.DefaultTimezone != "" {
			tz = settings.DefaultTimezone
		} else {
			tz = s.cfg.DefaultTimezone
		}
	}
	if err := schedule.ValidateTimezone(tz); err != nil {
		return model.Team{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, err.Error())
	}

	adminID := p.Account.ID
	if in.AdminAccountID != nil {
		adminID = *in.AdminAccountID
	}
	adminAcc, err := s.store.GetAccountByID(ctx, adminID)
	if err != nil {
		return model.Team{}, mapStoreErr(err, "admin account not found", "conflict")
	}
	if adminAcc.Kind != model.AccountKindHuman || !adminAcc.IsActive() {
		return model.Team{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "team admin must be an active human account")
	}

	team := model.Team{
		ID:             model.NewID(),
		Name:           name,
		Timezone:       tz,
		AdminAccountID: adminID,
		CreatedAt:      s.now(),
	}
	created, err := s.store.CreateTeam(ctx, team)
	if err != nil {
		return model.Team{}, mapStoreErr(err, "not found", "team conflict")
	}
	s.audit(ctx, &p.Account.ID, "team.created", "team", created.ID.String(), meta, map[string]any{
		"name":             created.Name,
		"timezone":         created.Timezone,
		"admin_account_id": created.AdminAccountID.String(),
	})
	return created, nil
}

func (s *Service) UpdateTeam(ctx context.Context, p Principal, teamID uuid.UUID, in UpdateTeamInput, meta RequestMeta) (model.Team, error) {
	team, err := s.store.GetTeam(ctx, teamID)
	if err != nil {
		return model.Team{}, mapStoreErr(err, "team not found", "conflict")
	}
	if err := s.policy.CanManageTeam(p.Account, team); err != nil {
		return model.Team{}, mapPolicyErr(err)
	}

	var namePtr *string
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || len([]rune(n)) > 80 {
			return model.Team{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "team name must be 1-80 characters")
		}
		namePtr = &n
	}
	var tzPtr *string
	if in.Timezone != nil {
		tz := strings.TrimSpace(*in.Timezone)
		if err := schedule.ValidateTimezone(tz); err != nil {
			return model.Team{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, err.Error())
		}
		tzPtr = &tz
	}
	if in.AdminAccountID != nil && *in.AdminAccountID != team.AdminAccountID {
		// Changing Team Admin is strictly Global Admin only!
		if err := s.policy.CanAssignTeamAdmin(p.Account); err != nil {
			return model.Team{}, mapPolicyErr(err)
		}
		target, err := s.store.GetAccountByID(ctx, *in.AdminAccountID)
		if err != nil {
			return model.Team{}, mapStoreErr(err, "new team admin account not found", "conflict")
		}
		if target.Kind != model.AccountKindHuman || !target.IsActive() {
			return model.Team{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "team admin must be an active human account")
		}
	}

	updated, err := s.store.UpdateTeam(ctx, teamID, namePtr, tzPtr, in.AdminAccountID)
	if err != nil {
		return model.Team{}, mapStoreErr(err, "team not found", "conflict")
	}
	s.audit(ctx, &p.Account.ID, "team.updated", "team", teamID.String(), meta, map[string]any{
		"name":             updated.Name,
		"timezone":         updated.Timezone,
		"admin_account_id": updated.AdminAccountID.String(),
	})
	return updated, nil
}

func (s *Service) ListTeamMembers(ctx context.Context, p Principal, teamID uuid.UUID) ([]model.TeamMember, error) {
	if _, err := s.GetTeam(ctx, p, teamID); err != nil {
		return nil, err
	}
	return s.store.ListTeamMembers(ctx, teamID)
}

func (s *Service) AddTeamMember(ctx context.Context, p Principal, teamID, accountID uuid.UUID, meta RequestMeta) (model.TeamMember, error) {
	team, err := s.store.GetTeam(ctx, teamID)
	if err != nil {
		return model.TeamMember{}, mapStoreErr(err, "team not found", "conflict")
	}
	if err := s.policy.CanManageTeam(p.Account, team); err != nil {
		return model.TeamMember{}, mapPolicyErr(err)
	}
	target, err := s.store.GetAccountByID(ctx, accountID)
	if err != nil {
		return model.TeamMember{}, mapStoreErr(err, "account not found", "conflict")
	}
	if !target.IsActive() {
		return model.TeamMember{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "cannot add disabled account to team")
	}
	member, err := s.store.AddTeamMember(ctx, teamID, accountID, s.now())
	if err != nil {
		return model.TeamMember{}, mapStoreErr(err, "team or account not found", "account is already a team member")
	}
	s.audit(ctx, &p.Account.ID, "team.member_added", "team", teamID.String(), meta, map[string]any{
		"account_id": accountID.String(),
		"kind":       target.Kind,
	})
	return member, nil
}

func (s *Service) RemoveTeamMember(ctx context.Context, p Principal, teamID, accountID uuid.UUID, meta RequestMeta) error {
	team, err := s.store.GetTeam(ctx, teamID)
	if err != nil {
		return mapStoreErr(err, "team not found", "conflict")
	}
	isProjAdmin, err := s.store.IsProjectAdminInTeam(ctx, teamID, accountID)
	if err != nil {
		return mapStoreErr(err, "not found", "conflict")
	}
	if err := s.policy.CanRemoveTeamMember(p.Account, team, accountID, isProjAdmin); err != nil {
		return mapPolicyErr(err)
	}
	affectedTasks := s.collectMemberTaskIDs(ctx, accountID, &teamID, nil)
	if err := s.store.RemoveTeamMember(ctx, teamID, accountID, s.now()); err != nil {
		return mapStoreErr(err, "team member not found", "conflict")
	}
	s.publishOffboardingEvents(ctx, accountID, affectedTasks)
	s.audit(ctx, &p.Account.ID, "team.member_removed", "team", teamID.String(), meta, map[string]any{
		"account_id": accountID.String(),
	})
	return nil
}

// --- Projects & Project Members ---

func (s *Service) ListProjects(ctx context.Context, p Principal, teamIDFilter *uuid.UUID) ([]model.Project, error) {
	if teamIDFilter != nil {
		if _, err := s.GetTeam(ctx, p, *teamIDFilter); err != nil {
			return nil, err
		}
	}
	return s.store.ListAccessibleProjects(ctx, p.Account.ID, p.Account.IsGlobalAdmin, teamIDFilter)
}

func (s *Service) ListTeamProjects(ctx context.Context, p Principal, teamID uuid.UUID) ([]model.Project, error) {
	team, err := s.GetTeam(ctx, p, teamID)
	if err != nil {
		return nil, err
	}
	isAdmin := p.Account.IsGlobalAdmin || team.AdminAccountID == p.Account.ID
	return s.store.ListProjectsByTeam(ctx, teamID, p.Account.ID, isAdmin)
}

func (s *Service) GetProject(ctx context.Context, p Principal, projectID uuid.UUID) (model.Project, error) {
	proj, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return model.Project{}, mapStoreErr(err, "project not found", "conflict")
	}
	team, err := s.store.GetTeam(ctx, proj.TeamID)
	if err != nil {
		return model.Project{}, mapStoreErr(err, "team not found", "conflict")
	}
	isMember, err := s.store.IsProjectMember(ctx, projectID, p.Account.ID)
	if err != nil {
		return model.Project{}, mapStoreErr(err, "not found", "conflict")
	}
	if err := s.policy.CanViewProject(p.Account, team, proj, isMember); err != nil {
		return model.Project{}, mapPolicyErr(err)
	}
	return proj, nil
}

func (s *Service) CreateProject(ctx context.Context, p Principal, teamID uuid.UUID, in CreateProjectInput, meta RequestMeta) (model.Project, error) {
	team, err := s.store.GetTeam(ctx, teamID)
	if err != nil {
		return model.Project{}, mapStoreErr(err, "team not found", "conflict")
	}
	if err := s.policy.CanCreateProject(p.Account, team); err != nil {
		return model.Project{}, mapPolicyErr(err)
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 80 {
		return model.Project{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "project name must be 1-80 characters")
	}
	desc := strings.TrimSpace(in.Description)
	if len([]rune(desc)) > 500 {
		return model.Project{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "project description must be <= 500 characters")
	}

	var adminID uuid.UUID
	if in.AdminAccountID != nil {
		adminID = *in.AdminAccountID
	} else {
		// Default to caller if caller is a member of the team; otherwise team's admin
		isCallerInTeam, err := s.store.IsTeamMember(ctx, teamID, p.Account.ID)
		if err != nil {
			return model.Project{}, mapStoreErr(err, "not found", "conflict")
		}
		if isCallerInTeam {
			adminID = p.Account.ID
		} else {
			adminID = team.AdminAccountID
		}
	}

	adminAcc, err := s.store.GetAccountByID(ctx, adminID)
	if err != nil {
		return model.Project{}, mapStoreErr(err, "project admin account not found", "conflict")
	}
	if adminAcc.Kind != model.AccountKindHuman || !adminAcc.IsActive() {
		return model.Project{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "project admin must be an active human account")
	}
	isTeamMember, err := s.store.IsTeamMember(ctx, teamID, adminID)
	if err != nil {
		return model.Project{}, mapStoreErr(err, "not found", "conflict")
	}
	if !isTeamMember {
		return model.Project{}, newErr(http.StatusUnprocessableEntity, CodeNotTeamMember, "project admin must already be a member of the team")
	}

	proj := model.Project{
		ID:             model.NewID(),
		TeamID:         teamID,
		Name:           name,
		Description:    desc,
		AdminAccountID: adminID,
		CreatedAt:      s.now(),
	}
	created, err := s.store.CreateProject(ctx, proj)
	if err != nil {
		return model.Project{}, mapStoreErr(err, "team not found", "project conflict")
	}
	s.audit(ctx, &p.Account.ID, "project.created", "project", created.ID.String(), meta, map[string]any{
		"team_id":          teamID.String(),
		"name":             created.Name,
		"admin_account_id": created.AdminAccountID.String(),
	})
	return created, nil
}

func (s *Service) UpdateProject(ctx context.Context, p Principal, projectID uuid.UUID, in UpdateProjectInput, meta RequestMeta) (model.Project, error) {
	proj, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return model.Project{}, mapStoreErr(err, "project not found", "conflict")
	}
	team, err := s.store.GetTeam(ctx, proj.TeamID)
	if err != nil {
		return model.Project{}, mapStoreErr(err, "team not found", "conflict")
	}
	if err := s.policy.CanManageProject(p.Account, team, proj); err != nil {
		return model.Project{}, mapPolicyErr(err)
	}

	var namePtr *string
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || len([]rune(n)) > 80 {
			return model.Project{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "project name must be 1-80 characters")
		}
		namePtr = &n
	}
	var descPtr *string
	if in.Description != nil {
		d := strings.TrimSpace(*in.Description)
		if len([]rune(d)) > 500 {
			return model.Project{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "project description must be <= 500 characters")
		}
		descPtr = &d
	}
	if in.AdminAccountID != nil && *in.AdminAccountID != proj.AdminAccountID {
		// Changing Project Admin requires Team Admin or Global Admin!
		if err := s.policy.CanAssignProjectAdmin(p.Account, team); err != nil {
			return model.Project{}, mapPolicyErr(err)
		}
		target, err := s.store.GetAccountByID(ctx, *in.AdminAccountID)
		if err != nil {
			return model.Project{}, mapStoreErr(err, "new project admin not found", "conflict")
		}
		if target.Kind != model.AccountKindHuman || !target.IsActive() {
			return model.Project{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "project admin must be an active human account")
		}
		inTeam, err := s.store.IsTeamMember(ctx, proj.TeamID, target.ID)
		if err != nil {
			return model.Project{}, mapStoreErr(err, "not found", "conflict")
		}
		if !inTeam {
			return model.Project{}, newErr(http.StatusUnprocessableEntity, CodeNotTeamMember, "project admin must be a member of the team")
		}
	}

	updated, err := s.store.UpdateProject(ctx, projectID, namePtr, descPtr, in.AdminAccountID)
	if err != nil {
		return model.Project{}, mapStoreErr(err, "project not found", "conflict")
	}
	s.audit(ctx, &p.Account.ID, "project.updated", "project", projectID.String(), meta, map[string]any{
		"name":             updated.Name,
		"admin_account_id": updated.AdminAccountID.String(),
	})
	return updated, nil
}

func (s *Service) ListProjectMembers(ctx context.Context, p Principal, projectID uuid.UUID) ([]model.ProjectMember, error) {
	if _, err := s.GetProject(ctx, p, projectID); err != nil {
		return nil, err
	}
	return s.store.ListProjectMembers(ctx, projectID)
}

func (s *Service) AddProjectMember(ctx context.Context, p Principal, projectID, accountID uuid.UUID, meta RequestMeta) (model.ProjectMember, error) {
	proj, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return model.ProjectMember{}, mapStoreErr(err, "project not found", "conflict")
	}
	team, err := s.store.GetTeam(ctx, proj.TeamID)
	if err != nil {
		return model.ProjectMember{}, mapStoreErr(err, "team not found", "conflict")
	}
	target, err := s.store.GetAccountByID(ctx, accountID)
	if err != nil {
		return model.ProjectMember{}, mapStoreErr(err, "account not found", "conflict")
	}
	if !target.IsActive() {
		return model.ProjectMember{}, newErr(http.StatusUnprocessableEntity, CodeValidationError, "cannot add disabled account to project")
	}
	inTeam, err := s.store.IsTeamMember(ctx, proj.TeamID, accountID)
	if err != nil {
		return model.ProjectMember{}, mapStoreErr(err, "not found", "conflict")
	}
	if err := s.policy.CanAddProjectMember(p.Account, team, proj, inTeam); err != nil {
		return model.ProjectMember{}, mapPolicyErr(err)
	}
	member, err := s.store.AddProjectMember(ctx, projectID, accountID, s.now())
	if err != nil {
		return model.ProjectMember{}, mapStoreErr(err, "project or account not found", "account is already a project member")
	}
	s.audit(ctx, &p.Account.ID, "project.member_added", "project", projectID.String(), meta, map[string]any{
		"account_id": accountID.String(),
	})
	return member, nil
}

func (s *Service) RemoveProjectMember(ctx context.Context, p Principal, projectID, accountID uuid.UUID, meta RequestMeta) error {
	proj, err := s.store.GetProject(ctx, projectID)
	if err != nil {
		return mapStoreErr(err, "project not found", "conflict")
	}
	team, err := s.store.GetTeam(ctx, proj.TeamID)
	if err != nil {
		return mapStoreErr(err, "team not found", "conflict")
	}
	if err := s.policy.CanRemoveProjectMember(p.Account, team, proj, accountID); err != nil {
		return mapPolicyErr(err)
	}
	affectedTasks := s.collectMemberTaskIDs(ctx, accountID, nil, &projectID)
	if err := s.store.RemoveProjectMember(ctx, projectID, accountID, s.now()); err != nil {
		return mapStoreErr(err, "project member not found", "conflict")
	}
	s.publishOffboardingEvents(ctx, accountID, affectedTasks)
	s.audit(ctx, &p.Account.ID, "project.member_removed", "project", projectID.String(), meta, map[string]any{
		"account_id": accountID.String(),
	})
	return nil
}

// --- Audit Logs ---

func (s *Service) ListAuditLogs(ctx context.Context, p Principal, limit, offset int) ([]model.SecurityAuditLog, error) {
	if !p.Account.IsGlobalAdmin {
		return nil, newErr(http.StatusForbidden, CodeForbidden, "global admin required")
	}
	return s.store.ListAuditLogs(ctx, limit, offset)
}
