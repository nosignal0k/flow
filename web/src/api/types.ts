export type AccountKind = 'human' | 'agent';
export type AccountStatus = 'active' | 'disabled';
export type LocaleCode = 'zh-CN' | 'en-US';
export type ThemePreference = 'light' | 'dark' | 'system';
export type OAuthProviderId = 'oidc' | 'google' | 'microsoft' | 'github';
export type InviteStatus = 'active' | 'used' | 'expired' | 'revoked';

export type ApiErrorCode =
  | 'UNAUTHORIZED'
  | 'FORBIDDEN'
  | 'NOT_FOUND'
  | 'CONFLICT'
  | 'VALIDATION_ERROR'
  | 'RATE_LIMITED'
  | 'INSTANCE_ALREADY_INITIALIZED'
  | 'INSTANCE_NOT_INITIALIZED'
  | 'INVITE_INVALID'
  | 'INVITE_EXPIRED'
  | 'INVITE_USED'
  | 'INVITE_REVOKED'
  | 'ADMIN_HANDOVER_REQUIRED'
  | 'NOT_TEAM_MEMBER'
  | 'OAUTH_NOT_LINKED'
  | 'OAUTH_CONFLICT'
  | 'LAST_AUTH_METHOD'
  | 'NOT_IMPLEMENTED'
  | 'INTERNAL_ERROR';

export interface ApiFieldError {
  message: string;
  location?: string;
  value?: unknown;
}

export interface ApiProblemDetail {
  title: string;
  status: number;
  detail: string;
  code?: ApiErrorCode | string;
  errors?: ApiFieldError[];
}

export interface AccountDTO {
  id: string;
  kind: AccountKind;
  username: string;
  display_name: string;
  email?: string | null;
  is_global_admin: boolean;
  agent_owner_id?: string | null;
  status: AccountStatus;
  locale: LocaleCode;
  theme: ThemePreference;
  has_password: boolean;
  created_at: string;
  disabled_at?: string | null;
}

export interface OAuthProviderDTO {
  id: OAuthProviderId;
  display_name: string;
}

export interface OAuthIdentityDTO {
  id: string;
  provider: OAuthProviderId;
  provider_email?: string | null;
  created_at: string;
}

export interface InviteLinkDTO {
  id: string;
  note: string;
  status: InviteStatus;
  created_by: string;
  created_by_name: string;
  expires_at: string;
  used_by?: string | null;
  used_by_name?: string | null;
  used_at?: string | null;
  revoked_at?: string | null;
  created_at: string;
}

export interface APITokenDTO {
  id: string;
  account_id: string;
  name: string;
  token_prefix: string;
  expires_at?: string | null;
  last_used_at?: string | null;
  revoked_at?: string | null;
  created_by: string;
  created_at: string;
}

export interface AgentDTO {
  id: string;
  kind: 'agent';
  username: string;
  display_name: string;
  is_global_admin: false;
  agent_owner_id: string;
  owner_display_name: string;
  status: AccountStatus;
  locale: LocaleCode;
  theme: ThemePreference;
  created_at: string;
  disabled_at?: string | null;
  team_ids: string[];
  project_ids: string[];
}

export interface TeamDTO {
  id: string;
  name: string;
  timezone: string;
  admin_account_id: string;
  admin_display_name: string;
  member_count: number;
  project_count: number;
  archived_at?: string | null;
  created_at: string;
}

export interface TeamMemberDTO {
  account_id: string;
  username: string;
  display_name: string;
  kind: AccountKind;
  status: AccountStatus;
  agent_owner_id?: string | null;
  is_team_admin: boolean;
  joined_at: string;
}

export interface ProjectDTO {
  id: string;
  team_id: string;
  team_name: string;
  name: string;
  description: string;
  admin_account_id: string;
  admin_display_name: string;
  member_count: number;
  archived_at?: string | null;
  created_at: string;
}

export interface ProjectMemberDTO {
  account_id: string;
  username: string;
  display_name: string;
  kind: AccountKind;
  status: AccountStatus;
  agent_owner_id?: string | null;
  is_project_admin: boolean;
  joined_at: string;
}

export interface AuditLogDTO {
  id: string;
  actor_id?: string | null;
  event_type: string;
  target_type: string;
  target_id?: string | null;
  ip_address: string;
  user_agent: string;
  detail_json: Record<string, unknown>;
  created_at: string;
}

export interface HealthResponse {
  status: 'ok';
  database: 'ok' | 'unavailable';
  version: string;
}

export interface SetupStatusResponse {
  initialized: boolean;
  default_timezone: string;
  oauth_providers: OAuthProviderDTO[];
}

export interface SetupInitRequest {
  username: string;
  display_name: string;
  email?: string;
  password: string;
  default_timezone?: string;
  locale?: LocaleCode;
}

export interface SetupInitResponse {
  account: AccountDTO;
  initialized_at: string;
}

export interface LoginRequest {
  identifier: string;
  password: string;
}

export interface AuthMeResponse {
  account: AccountDTO;
  oauth_identities: OAuthIdentityDTO[];
  admin_team_ids: string[];
  admin_project_ids: string[];
}

export interface UpdateMeRequest {
  display_name?: string;
  locale?: LocaleCode;
  theme?: ThemePreference;
}

export interface ChangePasswordRequest {
  current_password?: string;
  new_password: string;
}

export interface CreateInviteRequest {
  note?: string;
  expires_in_hours?: number;
}

export interface CreateInviteResponse {
  invite: InviteLinkDTO;
  token: string;
  invite_url: string;
}

export interface ValidateInviteResponse {
  valid: true;
  note: string;
  expires_at: string;
  oauth_providers: OAuthProviderDTO[];
}

export interface RegisterByInviteRequest {
  token: string;
  username: string;
  display_name: string;
  email?: string;
  password: string;
  locale?: LocaleCode;
}

export interface CreateAPITokenRequest {
  name: string;
  expires_in_days?: number;
}

export interface CreateAPITokenResponse {
  api_token: APITokenDTO;
  token: string;
}

export interface CreateAgentRequest {
  username: string;
  display_name: string;
  team_ids?: string[];
  project_ids?: string[];
}

export interface CreateTeamRequest {
  name: string;
  timezone?: string;
  admin_account_id?: string;
}

export interface UpdateTeamRequest {
  name?: string;
  timezone?: string;
  admin_account_id?: string;
}

export interface CreateProjectRequest {
  name: string;
  description?: string;
  admin_account_id?: string;
}

export interface UpdateProjectRequest {
  name?: string;
  description?: string;
  admin_account_id?: string;
}
