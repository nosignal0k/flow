import { apiDownloadFile, apiRequest } from '@/api/client';
import type {
  APITokenDTO,
  AccountDTO,
  AccountKind,
  AccountStatus,
  AgentDTO,
  AuditLogDTO,
  AuthMeResponse,
  BackupSummaryResponse,
  ChangePasswordRequest,
  ChecklistItemDTO,
  CreateAPITokenRequest,
  CreateAPITokenResponse,
  CreateAgentRequest,
  CreateInviteRequest,
  CreateInviteResponse,
  CreateProjectRequest,
  CreateTaskRequest,
  CreateTeamRequest,
  CreateWebhookRequest,
  CreateWebhookResponse,
  ExportBackupRequest,
  HealthResponse,
  InboxItemDTO,
  InboxSortParam,
  InviteLinkDTO,
  ListInboxResponse,
  ListTaskMessagesResponse,
  ListTasksParams,
  ListTasksResponse,
  ListWebhooksResponse,
  LoginRequest,
  OAuthProviderDTO,
  ProjectDTO,
  ProjectMemberDTO,
  RegisterByInviteRequest,
  ReplyInboxItemResponse,
  RequestHandoverRequest,
  RequestReviewRequest,
  RestoreSetupResponse,
  SearchTasksResponse,
  SendSessionMessageRequest,
  SessionMessageDTO,
  SetupInitRequest,
  SetupInitResponse,
  SetupStatusResponse,
  TaskDetailDTO,
  TaskMemberDTO,
  TeamDTO,
  TeamMemberDTO,
  TimelineTasksParams,
  TimelineTasksResponse,
  UpdateMeRequest,
  UpdateProjectRequest,
  UpdateTaskRequest,
  UpdateTeamRequest,
  UpdateWebhookRequest,
  UpdateWebhookResponse,
  ValidateInviteResponse,
  WebhookDeliveryDTO,
} from '@/api/types';

export const api = {
  // Health & Setup
  getHealth: () => apiRequest<HealthResponse>('/api/v1/health'),
  getSetupStatus: () => apiRequest<SetupStatusResponse>('/api/v1/setup/status'),
  initSetup: (data: SetupInitRequest) =>
    apiRequest<SetupInitResponse>('/api/v1/setup/init', { method: 'POST', body: data }),
  restoreSetup: (backupJson: string) =>
    apiRequest<RestoreSetupResponse>('/api/v1/setup/restore', {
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

  // Tasks, Multi-Views & Audit Timeline (M2)
  listTasks: (params?: ListTasksParams) =>
    apiRequest<ListTasksResponse>('/api/v1/tasks', {
      query: params as Record<string, string | number | boolean | undefined>,
    }),
  searchTasks: (params: { q: string; team_id?: string; project_id?: string; limit?: number }) =>
    apiRequest<SearchTasksResponse>('/api/v1/tasks/search', { query: params }),
  listTimelineTasks: (params?: TimelineTasksParams) =>
    apiRequest<TimelineTasksResponse>('/api/v1/tasks/timeline', {
      query: params as Record<string, string | number | boolean | undefined>,
    }),
  createTask: (data: CreateTaskRequest) =>
    apiRequest<{ task: TaskDetailDTO }>('/api/v1/tasks', { method: 'POST', body: data }),
  getTask: (id: string) =>
    apiRequest<{ task: TaskDetailDTO }>(`/api/v1/tasks/${encodeURIComponent(id)}`),
  updateTask: (id: string, data: UpdateTaskRequest) =>
    apiRequest<{ task: TaskDetailDTO }>(`/api/v1/tasks/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: data,
    }),
  addChecklistItem: (taskId: string, title: string) =>
    apiRequest<{ item: ChecklistItemDTO }>(
      `/api/v1/tasks/${encodeURIComponent(taskId)}/checklist`,
      { method: 'POST', body: { title } },
    ),
  updateChecklistItem: (
    taskId: string,
    itemId: string,
    data: { title?: string; checked?: boolean },
  ) =>
    apiRequest<{ item: ChecklistItemDTO }>(
      `/api/v1/tasks/${encodeURIComponent(taskId)}/checklist/${encodeURIComponent(itemId)}`,
      { method: 'PATCH', body: data },
    ),
  deleteChecklistItem: (taskId: string, itemId: string) =>
    apiRequest<void>(
      `/api/v1/tasks/${encodeURIComponent(taskId)}/checklist/${encodeURIComponent(itemId)}`,
      { method: 'DELETE' },
    ),
  addTaskMember: (taskId: string, accountId: string, role: 'participant' | 'observer') =>
    apiRequest<{ members: TaskMemberDTO[] }>(
      `/api/v1/tasks/${encodeURIComponent(taskId)}/members`,
      { method: 'POST', body: { account_id: accountId, role } },
    ),
  removeTaskMember: (taskId: string, accountId: string) =>
    apiRequest<void>(
      `/api/v1/tasks/${encodeURIComponent(taskId)}/members/${encodeURIComponent(accountId)}`,
      { method: 'DELETE' },
    ),
  pauseTask: (id: string) =>
    apiRequest<{ task: TaskDetailDTO }>(`/api/v1/tasks/${encodeURIComponent(id)}/pause`, {
      method: 'POST',
    }),
  resumeTask: (id: string) =>
    apiRequest<{ task: TaskDetailDTO }>(`/api/v1/tasks/${encodeURIComponent(id)}/resume`, {
      method: 'POST',
    }),
  completeTask: (id: string) =>
    apiRequest<{ task: TaskDetailDTO }>(`/api/v1/tasks/${encodeURIComponent(id)}/complete`, {
      method: 'POST',
    }),
  cancelTask: (id: string) =>
    apiRequest<{ task: TaskDetailDTO }>(`/api/v1/tasks/${encodeURIComponent(id)}/cancel`, {
      method: 'POST',
    }),
  listTaskMessages: (taskId: string, params?: { after_seq?: number; limit?: number }) =>
    apiRequest<ListTaskMessagesResponse>(
      `/api/v1/tasks/${encodeURIComponent(taskId)}/messages`,
      { query: params },
    ),

  // Inbox, Live Session, Review & Handover (M3)
  listInbox: (params?: { sort?: InboxSortParam; team_id?: string; project_id?: string }) =>
    apiRequest<ListInboxResponse>('/api/v1/inbox', { query: params }),
  sendSessionMessage: (taskId: string, data: SendSessionMessageRequest) =>
    apiRequest<{ message: SessionMessageDTO }>(
      `/api/v1/tasks/${encodeURIComponent(taskId)}/messages`,
      { method: 'POST', body: data },
    ),
  recallMessage: (messageId: string) =>
    apiRequest<{ message: SessionMessageDTO }>(
      `/api/v1/messages/${encodeURIComponent(messageId)}/recall`,
      { method: 'POST' },
    ),
  replyInboxItem: (itemId: string, data: { content: string; links?: string[] }) =>
    apiRequest<ReplyInboxItemResponse>(
      `/api/v1/inbox/items/${encodeURIComponent(itemId)}/reply`,
      { method: 'POST', body: data },
    ),
  acknowledgeInboxItem: (itemId: string) =>
    apiRequest<{ item: InboxItemDTO }>(
      `/api/v1/inbox/items/${encodeURIComponent(itemId)}/acknowledge`,
      { method: 'POST' },
    ),
  approveInboxItem: (itemId: string, comment?: string) =>
    apiRequest<{ task: TaskDetailDTO }>(
      `/api/v1/inbox/items/${encodeURIComponent(itemId)}/approve`,
      { method: 'POST', body: comment ? { comment } : {} },
    ),
  rejectInboxItem: (itemId: string, reason: string) =>
    apiRequest<{ task: TaskDetailDTO }>(
      `/api/v1/inbox/items/${encodeURIComponent(itemId)}/reject`,
      { method: 'POST', body: { reason } },
    ),
  acceptHandoverItem: (itemId: string) =>
    apiRequest<{ task: TaskDetailDTO }>(
      `/api/v1/inbox/items/${encodeURIComponent(itemId)}/accept-handover`,
      { method: 'POST' },
    ),
  rejectHandoverItem: (itemId: string, reason?: string) =>
    apiRequest<{ task: TaskDetailDTO }>(
      `/api/v1/inbox/items/${encodeURIComponent(itemId)}/reject-handover`,
      { method: 'POST', body: reason ? { reason } : {} },
    ),
  requestTaskReview: (taskId: string, data: RequestReviewRequest) =>
    apiRequest<{ task: TaskDetailDTO }>(
      `/api/v1/tasks/${encodeURIComponent(taskId)}/request-review`,
      { method: 'POST', body: data },
    ),
  approveTaskReview: (taskId: string, comment?: string) =>
    apiRequest<{ task: TaskDetailDTO }>(
      `/api/v1/tasks/${encodeURIComponent(taskId)}/review/approve`,
      { method: 'POST', body: comment ? { comment } : {} },
    ),
  rejectTaskReview: (taskId: string, reason: string) =>
    apiRequest<{ task: TaskDetailDTO }>(
      `/api/v1/tasks/${encodeURIComponent(taskId)}/review/reject`,
      { method: 'POST', body: { reason } },
    ),
  requestTaskHandover: (taskId: string, data: RequestHandoverRequest) =>
    apiRequest<{ task: TaskDetailDTO }>(
      `/api/v1/tasks/${encodeURIComponent(taskId)}/request-handover`,
      { method: 'POST', body: data },
    ),

  // Webhooks & Delivery Logs (M4)
  listWebhooks: (accountId?: string) =>
    apiRequest<ListWebhooksResponse>('/api/v1/webhooks', {
      query: accountId ? { account_id: accountId } : undefined,
    }),
  createWebhook: (data: CreateWebhookRequest) =>
    apiRequest<CreateWebhookResponse>('/api/v1/webhooks', { method: 'POST', body: data }),
  updateWebhook: (id: string, data: UpdateWebhookRequest) =>
    apiRequest<UpdateWebhookResponse>(`/api/v1/webhooks/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: data,
    }),
  deleteWebhook: (id: string) =>
    apiRequest<void>(`/api/v1/webhooks/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  testWebhook: (id: string) =>
    apiRequest<{ delivery: WebhookDeliveryDTO }>(
      `/api/v1/webhooks/${encodeURIComponent(id)}/test`,
      { method: 'POST' },
    ),
  listWebhookDeliveries: (id: string, limit = 50) =>
    apiRequest<{ deliveries: WebhookDeliveryDTO[] }>(
      `/api/v1/webhooks/${encodeURIComponent(id)}/deliveries`,
      { query: { limit } },
    ),

  // Backup & Cold Migration (M5)
  getBackupSummary: () => apiRequest<BackupSummaryResponse>('/api/v1/admin/backup/summary'),
  exportBackup: (data: ExportBackupRequest) =>
    apiDownloadFile('/api/v1/admin/backup/export', {
      method: 'POST',
      body: data,
      fallbackFilename: `flow-backup-${data.mode ?? 'full'}.json`,
    }),
};
