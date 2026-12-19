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
  | 'INVALID_TRANSITION'
  | 'START_DATE_LOCKED'
  | 'START_DATE_ADVANCE_ONLY'
  | 'TASK_TERMINAL'
  | 'NOT_PROJECT_MEMBER'
  | 'TASK_PAUSED'
  | 'RECALL_BLOCKED'
  | 'INBOX_ITEM_CLOSED'
  | 'HANDOVER_PENDING'
  | 'MENTION_NOT_ALLOWED'
  | 'AGENT_MENTION_RATE_LIMITED'
  | 'WEBHOOK_URL_BLOCKED'
  | 'INVALID_CREDENTIALS'
  | 'BACKUP_INVALID'
  | 'BACKUP_CHECKSUM_MISMATCH'
  | 'BACKUP_REDACTED_NOT_RESTORABLE'
  | 'BACKUP_VERSION_UNSUPPORTED'
  | 'BACKUP_TOO_LARGE'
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

// --- Milestone 2: Tasks, Multi-Views & Audit Timeline ---

export type TaskPriority = 'P0' | 'P1' | 'P2' | 'P3';
export type TaskStatus =
  | 'unstarted'
  | 'in_progress'
  | 'pending_review'
  | 'completed'
  | 'paused'
  | 'cancelled';
export type CardRole = 'creator' | 'owner' | 'participant' | 'observer';
export type ViewerRole = CardRole | 'admin_readonly';
export type CardColor = 'red' | 'green' | 'amber' | 'blue' | 'gray';
export type TimelineColor = 'blue' | 'gray' | 'red';

export interface AllowedActionsDTO {
  edit_core: boolean;
  edit_start_date_any: boolean;
  edit_start_date_earlier: boolean;
  manage_checklist: boolean;
  edit_custom_fields: boolean;
  manage_members: boolean;
  direct_complete: boolean;
  pause: boolean;
  resume: boolean;
  cancel: boolean;
  request_review: boolean;
  review: boolean;
  request_handover: boolean;
}

export interface TaskSummaryDTO {
  id: string;
  team_id: string;
  team_name: string;
  team_timezone: string;
  project_id: string;
  project_name: string;
  title: string;
  priority: TaskPriority;
  status: TaskStatus;
  paused_from_status?: TaskStatus | null;
  planned_start_date: string;
  planned_due_date: string;
  start_locked: boolean;
  team_today: string;
  days_remaining: number;
  overdue_days: number;
  creator_id: string;
  creator_name: string;
  owner_id: string;
  owner_name: string;
  viewer_role: ViewerRole;
  viewer_roles: CardRole[];
  card_color: CardColor;
  dual_badge: boolean;
  completed_at?: string | null;
  cancelled_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface TaskMemberDTO {
  account_id: string;
  username: string;
  display_name: string;
  kind: AccountKind;
  status: AccountStatus;
  roles: CardRole[];
  joined_at: string;
}

export interface ChecklistItemDTO {
  id: string;
  task_id: string;
  title: string;
  checked: boolean;
  position: number;
  updated_by: string;
  updated_at: string;
}

export interface CustomFieldDTO {
  key: string;
  value: string;
}

export interface PauseIntervalDTO {
  id: string;
  paused_at: string;
  paused_date: string;
  resumed_at?: string | null;
  resumed_date?: string | null;
}

export interface TaskDetailDTO extends TaskSummaryDTO {
  goal: string;
  acceptance_criteria: string;
  custom_fields: CustomFieldDTO[];
  checklist: ChecklistItemDTO[];
  members: TaskMemberDTO[];
  pause_intervals: PauseIntervalDTO[];
  allowed_actions: AllowedActionsDTO;
}

export interface KanbanColumnDTO {
  items: TaskSummaryDTO[];
  total: number;
  has_more: boolean;
}

export interface ListTasksResponse {
  columns: {
    unstarted: KanbanColumnDTO;
    in_progress: KanbanColumnDTO;
    pending_review: KanbanColumnDTO;
    paused: KanbanColumnDTO;
    completed: KanbanColumnDTO;
    cancelled: KanbanColumnDTO;
  };
}

export interface SearchTasksResponse {
  items: TaskSummaryDTO[];
  total: number;
}

export interface TimelineSegmentDTO {
  start: string;
  end: string;
  color: TimelineColor;
}

export interface TimelineTaskDTO {
  task: TaskSummaryDTO;
  start_date: string;
  end_date: string;
  original_due_date: string;
  is_overdue: boolean;
  overdue_days: number;
  segments: TimelineSegmentDTO[];
  pause_intervals: PauseIntervalDTO[];
}

export interface TimelineTasksResponse {
  items: TimelineTaskDTO[];
}

export interface SessionMessageMentionDTO {
  account_id: string;
  name_snapshot: string;
}

export type SessionSenderKind = 'human' | 'agent' | 'system';
export type SessionSenderRole =
  | 'creator'
  | 'owner'
  | 'creator_owner'
  | 'participant'
  | 'observer'
  | 'system';

export interface SessionMessageDTO {
  id: string;
  task_id: string;
  seq: number;
  kind: string;
  reply_mode: 'none' | 'all' | 'any';
  parent_message_id?: string | null;
  content: string;
  links: string[];
  mentions: SessionMessageMentionDTO[];
  event_type?: string | null;
  event_payload?: Record<string, unknown> | null;
  sender_id?: string | null;
  sender_name_snapshot: string;
  sender_kind_snapshot: SessionSenderKind;
  sender_role_snapshot: SessionSenderRole;
  resolved_by_id?: string | null;
  resolved_by_name?: string | null;
  resolved_at?: string | null;
  recalled_at?: string | null;
  recallable_by_sender?: boolean;
  created_at: string;
}

// --- Milestone 3: Inbox, Live Session, Review, Handover & SSE ---

export type InboxActionType = 'reply' | 'acknowledge' | 'review' | 'accept_handover';
export type InboxItemStatus = 'pending' | 'completed' | 'superseded' | 'recalled' | 'expired';
export type InboxSortParam = 'ddl' | 'priority';

export interface InboxItemDTO {
  id: string;
  task_id: string;
  message_id: string;
  recipient_id: string;
  action_type: InboxActionType;
  requester_id?: string | null;
  requester_name_snapshot: string;
  status: InboxItemStatus;
  status_reason: string;
  superseded_by_name?: string | null;
  created_at: string;
  resolved_at?: string | null;
  message: SessionMessageDTO;
}

export interface InboxSessionDTO {
  task: TaskSummaryDTO;
  pending_count: number;
  earliest_pending_at: string;
  waiting_on: string[];
  items: InboxItemDTO[];
}

export interface ListInboxResponse {
  sessions: InboxSessionDTO[];
  total_pending: number;
}

export interface ListTaskMessagesResponse {
  messages: SessionMessageDTO[];
  my_pending_items?: InboxItemDTO[];
}

export interface SendSessionMessageRequest {
  content: string;
  links?: string[];
  mention_ids?: string[];
  reply_mode?: 'all' | 'any';
}

export interface ReplyInboxItemResponse {
  message: SessionMessageDTO;
  downgraded_from_race: boolean;
  resolved_by_name: string | null;
}

export interface RequestReviewRequest {
  delivery_summary: string;
  links?: string[];
}

export interface RequestHandoverRequest {
  target_account_id: string;
  note?: string;
}

// --- Milestone 4: Webhooks & Delivery Logs ---

export type WebhookDeliveryStatus = 'pending' | 'delivered' | 'failed';

export interface WebhookDTO {
  id: string;
  account_id: string;
  account_username: string;
  account_display_name: string;
  account_kind: AccountKind;
  url: string;
  secret_masked: string;
  events: string[];
  enabled: boolean;
  created_by: string;
  created_at: string;
}

export interface WebhookDeliveryDTO {
  id: string;
  webhook_id: string;
  event_type: string;
  payload: Record<string, unknown>;
  status: WebhookDeliveryStatus;
  attempt_count: number;
  next_retry_at: string;
  last_http_status?: number | null;
  last_error?: string | null;
  delivered_at?: string | null;
  created_at: string;
}

export interface ListWebhooksResponse {
  webhooks: WebhookDTO[];
  supported_events: string[];
}

export interface CreateWebhookRequest {
  account_id?: string;
  url: string;
  events: string[];
  enabled?: boolean;
}

export interface CreateWebhookResponse {
  webhook: WebhookDTO;
  secret: string;
}

export interface UpdateWebhookRequest {
  url?: string;
  events?: string[];
  enabled?: boolean;
  rotate_secret?: boolean;
}

export interface UpdateWebhookResponse {
  webhook: WebhookDTO;
  secret?: string | null;
}

// --- Milestone 5: Readable UTF-8 JSON Backup & Restore ---

export type BackupMode = 'full' | 'redacted';

export interface BackupCountsDTO {
  accounts: number;
  teams: number;
  projects: number;
  tasks: number;
  session_messages: number;
  inbox_items: number;
  webhooks: number;
}

export interface BackupSummaryResponse {
  format: 'flow-backup';
  format_version: number;
  app_version: string;
  counts: BackupCountsDTO;
}

export interface ExportBackupRequest {
  mode?: BackupMode;
  current_password?: string;
}

export interface RestoreSetupResponse {
  restored: true;
  format_version: number;
  exported_at: string;
  counts: BackupCountsDTO;
}

export interface ListTasksParams {
  team_id?: string;
  project_id?: string;
  my_role?: ViewerRole;
  due?: 'overdue' | 'today' | 'this_week' | 'future';
  priority?: TaskPriority;
  member_id?: string;
  status?: TaskStatus;
  completed_limit?: number;
  completed_offset?: number;
  cancelled_limit?: number;
  cancelled_offset?: number;
}

export interface TimelineTasksParams {
  team_id?: string;
  project_id?: string;
  my_role?: ViewerRole;
  due?: 'overdue' | 'today' | 'this_week' | 'future';
  priority?: TaskPriority;
  member_id?: string;
  from?: string;
  to?: string;
}

export interface CreateTaskRequest {
  project_id: string;
  title: string;
  priority?: TaskPriority;
  owner_id?: string;
  participant_ids?: string[];
  observer_ids?: string[];
  planned_start_date?: string;
  planned_due_date: string;
  goal: string;
  acceptance_criteria?: string;
  checklist?: string[];
  custom_fields?: CustomFieldDTO[];
}

export interface UpdateTaskRequest {
  title?: string;
  priority?: TaskPriority;
  planned_start_date?: string;
  planned_due_date?: string;
  goal?: string;
  acceptance_criteria?: string;
  custom_fields?: CustomFieldDTO[];
}

