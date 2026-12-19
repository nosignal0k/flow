import { apiRequest } from '@/api/client';
import type {
  APITokenDTO,
  AccountDTO,
  AccountKind,
  AccountStatus,
  AgentDTO,
  AuditLogDTO,
  AuthMeResponse,
  ChangePasswordRequest,
  CreateAPITokenRequest,
  CreateAPITokenResponse,
  CreateAgentRequest,
  CreateInviteRequest,
  CreateInviteResponse,
  CreateProjectRequest,
  CreateTeamRequest,
  HealthResponse,
  InviteLinkDTO,
  LoginRequest,
  OAuthProviderDTO,
  ProjectDTO,
  ProjectMemberDTO,
  RegisterByInviteRequest,
  SetupInitRequest,
  SetupInitResponse,
  SetupStatusResponse,
  TeamDTO,
  TeamMemberDTO,
  UpdateMeRequest,
  UpdateProjectRequest,
  UpdateTeamRequest,
  ValidateInviteResponse,
} from '@/api/types';

export const api = {
  // Health & Setup
  getHealth: () => apiRequest<HealthResponse>('/api/v1/health'),
  getSetupStatus: () => apiRequest<SetupStatusResponse>('/api/v1/setup/status'),
  initSetup: (data: SetupInitRequest) =>
    apiRequest<SetupInitResponse>('/api/v1/setup/init', { method: 'POST', body: data }),
  restoreSetup: (backupJson: string) =>
    apiRequest<unknown>('/api/v1/setup/restore', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: backupJson,
    }),

  // Auth & Self
  getAuthProviders: () =>
    apiRequest<{ providers: OAuthProviderDTO[] }>('/api/v1/auth/providers'),
  login: (data: LoginRequest) =>
    apiRequest<{ account: AccountDTO }>('/api/v1/auth/login', { method: 'POST', body: data }),
  logout: () => apiRequest<void>('/api/v1/auth/logout', { method: 'POST' }),
  getMe: () => apiRequest<AuthMeResponse>('/api/v1/auth/me'),
  updateMe: (data: UpdateMeRequest) =>
    apiRequest<{ account: AccountDTO }>('/api/v1/auth/me', { method: 'PATCH', body: data }),
  changePassword: (data: ChangePasswordRequest) =>
    apiRequest<void>('/api/v1/auth/me/password', { method: 'POST', body: data }),
  unlinkOAuthIdentity: (id: string) =>
    apiRequest<void>(`/api/v1/auth/me/oauth/${encodeURIComponent(id)}`, { method: 'DELETE' }),

  // Invites
  createInvite: (data: CreateInviteRequest) =>
    apiRequest<CreateInviteResponse>('/api/v1/admin/invites', { method: 'POST', body: data }),
  listInvites: () => apiRequest<{ invites: InviteLinkDTO[] }>('/api/v1/admin/invites'),
  revokeInvite: (id: string) =>
    apiRequest<void>(`/api/v1/admin/invites/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  validateInvite: (token: string) =>
    apiRequest<ValidateInviteResponse>(`/api/v1/invites/${encodeURIComponent(token)}`),
  registerByInvite: (data: RegisterByInviteRequest) =>
    apiRequest<{ account: AccountDTO }>('/api/v1/auth/register-by-invite', {
      method: 'POST',
      body: data,
    }),

  // Accounts & Personal API Tokens
  listAccounts: (params?: { kind?: AccountKind; status?: AccountStatus; q?: string }) =>
    apiRequest<{ accounts: AccountDTO[] }>('/api/v1/accounts', { query: params }),
  updateAccountStatus: (id: string, status: AccountStatus) =>
    apiRequest<{ account: AccountDTO }>(`/api/v1/admin/accounts/${encodeURIComponent(id)}/status`, {
      method: 'PATCH',
      body: { status },
    }),
  listMyTokens: () => apiRequest<{ tokens: APITokenDTO[] }>('/api/v1/auth/me/tokens'),
  createMyToken: (data: CreateAPITokenRequest) =>
    apiRequest<CreateAPITokenResponse>('/api/v1/auth/me/tokens', { method: 'POST', body: data }),
  revokeMyToken: (tokenId: string) =>
    apiRequest<void>(`/api/v1/auth/me/tokens/${encodeURIComponent(tokenId)}`, {
      method: 'DELETE',
    }),

  // Agents & Agent API Tokens
  listAgents: (mine?: boolean) =>
    apiRequest<{ agents: AgentDTO[] }>('/api/v1/agents', {
      query: mine === undefined ? undefined : { mine },
    }),
  createAgent: (data: CreateAgentRequest) =>
    apiRequest<{ agent: AgentDTO }>('/api/v1/agents', { method: 'POST', body: data }),
  updateAgent: (id: string, displayName: string) =>
    apiRequest<{ agent: AgentDTO }>(`/api/v1/agents/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: { display_name: displayName },
    }),
  disableAgent: (id: string) =>
    apiRequest<{ agent: AgentDTO }>(`/api/v1/agents/${encodeURIComponent(id)}/disable`, {
      method: 'POST',
    }),
  enableAgent: (id: string) =>
    apiRequest<{ agent: AgentDTO }>(`/api/v1/agents/${encodeURIComponent(id)}/enable`, {
      method: 'POST',
    }),
  listAgentTokens: (agentId: string) =>
    apiRequest<{ tokens: APITokenDTO[] }>(`/api/v1/agents/${encodeURIComponent(agentId)}/tokens`),
  createAgentToken: (agentId: string, data: CreateAPITokenRequest) =>
    apiRequest<CreateAPITokenResponse>(`/api/v1/agents/${encodeURIComponent(agentId)}/tokens`, {
      method: 'POST',
      body: data,
    }),
  revokeAgentToken: (agentId: string, tokenId: string) =>
    apiRequest<void>(
      `/api/v1/agents/${encodeURIComponent(agentId)}/tokens/${encodeURIComponent(tokenId)}`,
      { method: 'DELETE' },
    ),

  // Teams & Members
  listTeams: () => apiRequest<{ teams: TeamDTO[] }>('/api/v1/teams'),
  createTeam: (data: CreateTeamRequest) =>
    apiRequest<{ team: TeamDTO }>('/api/v1/teams', { method: 'POST', body: data }),
  getTeam: (id: string) => apiRequest<{ team: TeamDTO }>(`/api/v1/teams/${encodeURIComponent(id)}`),
  updateTeam: (id: string, data: UpdateTeamRequest) =>
    apiRequest<{ team: TeamDTO }>(`/api/v1/teams/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: data,
    }),
  listTeamMembers: (teamId: string) =>
    apiRequest<{ members: TeamMemberDTO[] }>(`/api/v1/teams/${encodeURIComponent(teamId)}/members`),
  addTeamMember: (teamId: string, accountId: string) =>
    apiRequest<{ member: TeamMemberDTO }>(`/api/v1/teams/${encodeURIComponent(teamId)}/members`, {
      method: 'POST',
      body: { account_id: accountId },
    }),
  removeTeamMember: (teamId: string, accountId: string) =>
    apiRequest<void>(
      `/api/v1/teams/${encodeURIComponent(teamId)}/members/${encodeURIComponent(accountId)}`,
      { method: 'DELETE' },
    ),

  // Projects & Members
  listProjects: (teamId?: string) =>
    apiRequest<{ projects: ProjectDTO[] }>('/api/v1/projects', {
      query: teamId ? { team_id: teamId } : undefined,
    }),
  listTeamProjects: (teamId: string) =>
    apiRequest<{ projects: ProjectDTO[] }>(`/api/v1/teams/${encodeURIComponent(teamId)}/projects`),
  createProject: (teamId: string, data: CreateProjectRequest) =>
    apiRequest<{ project: ProjectDTO }>(`/api/v1/teams/${encodeURIComponent(teamId)}/projects`, {
      method: 'POST',
      body: data,
    }),
  getProject: (id: string) =>
    apiRequest<{ project: ProjectDTO }>(`/api/v1/projects/${encodeURIComponent(id)}`),
  updateProject: (id: string, data: UpdateProjectRequest) =>
    apiRequest<{ project: ProjectDTO }>(`/api/v1/projects/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: data,
    }),
  listProjectMembers: (projectId: string) =>
    apiRequest<{ members: ProjectMemberDTO[] }>(
      `/api/v1/projects/${encodeURIComponent(projectId)}/members`,
    ),
  addProjectMember: (projectId: string, accountId: string) =>
    apiRequest<{ member: ProjectMemberDTO }>(
      `/api/v1/projects/${encodeURIComponent(projectId)}/members`,
      { method: 'POST', body: { account_id: accountId } },
    ),
  removeProjectMember: (projectId: string, accountId: string) =>
    apiRequest<void>(
      `/api/v1/projects/${encodeURIComponent(projectId)}/members/${encodeURIComponent(accountId)}`,
      { method: 'DELETE' },
    ),

  // Audit Logs (Global Admin)
  listAuditLogs: (params?: { limit?: number; offset?: number }) =>
    apiRequest<{ logs: AuditLogDTO[] }>('/api/v1/admin/audit-logs', { query: params }),
};
