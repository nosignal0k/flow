package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/backup"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/webhook"
)

var (
	ErrNotFound           = errors.New("record not found")
	ErrConflict           = errors.New("record already exists")
	ErrAlreadyInitialized = errors.New("instance already initialized")
	ErrInviteUsed         = errors.New("invite link already used")
	ErrInviteRevoked      = errors.New("invite link revoked")
	ErrInviteExpired      = errors.New("invite link expired")
	ErrRecallBlocked      = errors.New("message already handled and cannot be recalled")
	ErrInboxItemClosed    = errors.New("inbox item is no longer pending")
	ErrHandoverPending    = errors.New("a handover request is already pending on this task")
)

type AccountFilter struct {
	Kind       *model.AccountKind
	Status     *model.AccountStatus
	Query      string
	OnlyIDs    []uuid.UUID // When non-nil, restrict results to this ID set
	RestrictID bool        // True when OnlyIDs restriction is active (even if empty)
}

type AgentRecord struct {
	Account          model.Account
	OwnerDisplayName string
	TeamIDs          []uuid.UUID
	ProjectIDs       []uuid.UUID
}

type TaskMemberRow struct {
	TaskID    uuid.UUID
	AccountID uuid.UUID
	Role      model.CardRole
	JoinedAt  time.Time
}

type TaskBundle struct {
	Task           model.Task
	Team           model.Team
	Project        model.Project
	CreatorName    string
	OwnerName      string
	Members        []model.TaskMember
	Checklist      []model.TaskChecklistItem
	PauseIntervals []model.TaskPauseInterval
}

type TaskQueryFilter struct {
	TeamID    *uuid.UUID
	ProjectID *uuid.UUID
	Priority  *model.TaskPriority
	Status    *model.TaskStatus
	MemberID  *uuid.UUID
	SearchQ   string
}

type StateTransitionParams struct {
	Task                     model.Task
	OpenPauseInterval        *model.TaskPauseInterval
	ClosePauseResumedAt      *time.Time
	ClosePauseResumedDate    *model.Date
	ClosePauseResumedBy      *uuid.UUID
	ExpirePendingInboxReason string
	Now                      time.Time
	Messages                 []model.SessionMessage
	InboxItems               []model.InboxItem
}

type MemberUpsertOp struct {
	AccountID      uuid.UUID
	Role           model.CardRole
	RemoveObserver bool
}

type InboxItemWithMessage struct {
	Item    model.InboxItem
	Message model.SessionMessage
}

type SupersededNotice struct {
	ItemID      uuid.UUID
	RecipientID uuid.UUID
}

type ReplyInboxParams struct {
	ItemID      uuid.UUID
	RecipientID uuid.UUID
	ReplyMsg    model.SessionMessage
	LateMsg     model.SessionMessage
	AckItem     *model.InboxItem // Created for parent requester when reply wins
	Now         time.Time
}

type ReplyInboxResult struct {
	Message            model.SessionMessage
	DowngradedFromRace bool
	ResolvedByName     string
	ParentMessageID    uuid.UUID
	Superseded         []SupersededNotice
	AckRecipientID     *uuid.UUID
}

type ReviewRequestParams struct {
	Task      model.Task
	Messages  []model.SessionMessage
	InboxItem model.InboxItem
}

type ReviewResolveParams struct {
	Task                     model.Task
	InboxItemID              *uuid.UUID // Optional explicit item id; if nil, resolves any pending review item on task
	Approve                  bool
	ExpirePendingInboxReason string
	Messages                 []model.SessionMessage
	NewInboxItems            []model.InboxItem
	Now                      time.Time
}

type HandoverResolveParams struct {
	ItemID            uuid.UUID
	TaskID            uuid.UUID
	TargetID          uuid.UUID
	Accept            bool
	OldOwnerID        uuid.UUID
	OldOwnerIsCreator bool
	EventMsg          model.SessionMessage
	Now               time.Time
}

// Store defines the persistence contract implemented by pgstore (PostgreSQL 16) and memstore (tests).
type Store interface {
	Ping(ctx context.Context) error

	// Setup / instance settings
	GetInstanceSettings(ctx context.Context) (model.InstanceSettings, error)
	InitializeInstance(ctx context.Context, admin model.Account, defaultTZ string, initializedAt time.Time) (model.Account, model.InstanceSettings, error)

	// Accounts
	GetAccountByID(ctx context.Context, id uuid.UUID) (model.Account, error)
	GetAccountByIdentifier(ctx context.Context, identifier string) (model.Account, error)
	ListAccounts(ctx context.Context, filter AccountFilter) ([]model.Account, error)
	UpdateAccountProfile(ctx context.Context, id uuid.UUID, displayName *string, locale *model.Locale, theme *model.Theme) (model.Account, error)
	UpdateAccountPassword(ctx context.Context, id uuid.UUID, passwordHash string, keepSessionID *uuid.UUID, now time.Time) error
	SetAccountStatus(ctx context.Context, id uuid.UUID, status model.AccountStatus, now time.Time) (model.Account, error)
	AccountHoldsActiveAdminRole(ctx context.Context, accountID uuid.UUID) (bool, error)
	ListAdminScope(ctx context.Context, accountID uuid.UUID) (teamIDs []uuid.UUID, projectIDs []uuid.UUID, err error)
	ListVisibleAccountIDsForMember(ctx context.Context, accountID uuid.UUID) ([]uuid.UUID, error)
	IsAnyTeamAdmin(ctx context.Context, accountID uuid.UUID) (bool, error)

	// Web Sessions
	CreateWebSession(ctx context.Context, sess model.WebSession) error
	GetActiveWebSessionByHash(ctx context.Context, tokenHash string, now time.Time) (model.WebSession, model.Account, error)
	RevokeWebSession(ctx context.Context, sessionID uuid.UUID, now time.Time) error
	RevokeAllWebSessionsForAccount(ctx context.Context, accountID uuid.UUID, now time.Time) error

	// API Tokens (personal & agent)
	CreateAPIToken(ctx context.Context, tok model.APIToken) error
	GetActiveAPITokenByHash(ctx context.Context, tokenHash string, now time.Time) (model.APIToken, model.Account, error)
	ListAPITokensByAccount(ctx context.Context, accountID uuid.UUID) ([]model.APIToken, error)
	RevokeAPIToken(ctx context.Context, tokenID, accountID uuid.UUID, now time.Time) error

	// OAuth Identities
	GetOAuthIdentityByProviderSubject(ctx context.Context, provider model.OAuthProvider, subject string) (model.OAuthIdentity, model.Account, error)
	ListOAuthIdentitiesByAccount(ctx context.Context, accountID uuid.UUID) ([]model.OAuthIdentity, error)
	CreateOAuthIdentity(ctx context.Context, ident model.OAuthIdentity) error
	DeleteOAuthIdentity(ctx context.Context, id, accountID uuid.UUID) error

	// Invites
	CreateInviteLink(ctx context.Context, inv model.InviteLink) error
	ListInviteLinks(ctx context.Context) ([]model.InviteLink, error)
	GetInviteLinkByHash(ctx context.Context, tokenHash string) (model.InviteLink, error)
	RevokeInviteLink(ctx context.Context, id uuid.UUID, now time.Time) error
	ConsumeInviteAndCreateAccount(ctx context.Context, tokenHash string, acc model.Account, oauthIdent *model.OAuthIdentity, now time.Time) (model.Account, model.InviteLink, error)

	// Agents
	CreateAgent(ctx context.Context, agent model.Account, teamIDs []uuid.UUID, projectIDs []uuid.UUID) (AgentRecord, error)
	GetAgentRecord(ctx context.Context, agentID uuid.UUID) (AgentRecord, error)
	ListAgents(ctx context.Context, ownerFilter *uuid.UUID, viewerID uuid.UUID, isGlobalAdmin bool) ([]AgentRecord, error)
	DisableAgentGlobally(ctx context.Context, agentID uuid.UUID, now time.Time) (AgentRecord, error)
	EnableAgentGlobally(ctx context.Context, agentID uuid.UUID) (AgentRecord, error)

	// Teams
	CreateTeam(ctx context.Context, team model.Team) (model.Team, error)
	GetTeam(ctx context.Context, teamID uuid.UUID) (model.Team, error)
	ListTeamsForAccount(ctx context.Context, accountID uuid.UUID, isGlobalAdmin bool) ([]model.Team, error)
	UpdateTeam(ctx context.Context, teamID uuid.UUID, name *string, timezone *string, adminAccountID *uuid.UUID) (model.Team, error)
	IsTeamMember(ctx context.Context, teamID, accountID uuid.UUID) (bool, error)
	IsProjectAdminInTeam(ctx context.Context, teamID, accountID uuid.UUID) (bool, error)
	ListTeamMembers(ctx context.Context, teamID uuid.UUID) ([]model.TeamMember, error)
	AddTeamMember(ctx context.Context, teamID, accountID uuid.UUID, now time.Time) (model.TeamMember, error)
	RemoveTeamMember(ctx context.Context, teamID, accountID uuid.UUID, now time.Time) error

	// Projects
	CreateProject(ctx context.Context, proj model.Project) (model.Project, error)
	GetProject(ctx context.Context, projectID uuid.UUID) (model.Project, error)
	ListProjectsByTeam(ctx context.Context, teamID uuid.UUID, accountID uuid.UUID, isGlobalOrTeamAdmin bool) ([]model.Project, error)
	ListAccessibleProjects(ctx context.Context, accountID uuid.UUID, isGlobalAdmin bool, teamIDFilter *uuid.UUID) ([]model.Project, error)
	UpdateProject(ctx context.Context, projectID uuid.UUID, name *string, description *string, adminAccountID *uuid.UUID) (model.Project, error)
	IsProjectMember(ctx context.Context, projectID, accountID uuid.UUID) (bool, error)
	ListProjectMembers(ctx context.Context, projectID uuid.UUID) ([]model.ProjectMember, error)
	AddProjectMember(ctx context.Context, projectID, accountID uuid.UUID, now time.Time) (model.ProjectMember, error)
	RemoveProjectMember(ctx context.Context, projectID, accountID uuid.UUID, now time.Time) error

	// Security Audit Logs
	WriteAuditLog(ctx context.Context, entry model.SecurityAuditLog) error
	ListAuditLogs(ctx context.Context, limit, offset int) ([]model.SecurityAuditLog, error)

	// Tasks, Checklist, Card Members, Pause Intervals, Session Audit Timeline (M2)
	CreateTask(ctx context.Context, task model.Task, members []TaskMemberRow, checklist []model.TaskChecklistItem, initialMessages []model.SessionMessage, initialInbox []model.InboxItem) (model.Task, error)
	GetTaskBundle(ctx context.Context, taskID uuid.UUID) (TaskBundle, error)
	ListAccessibleTasks(ctx context.Context, viewerID uuid.UUID, isGlobalAdmin bool, filter TaskQueryFilter) ([]TaskBundle, error)
	UpdateTaskFields(ctx context.Context, task model.Task, events []model.SessionMessage) (model.Task, error)
	AddChecklistItem(ctx context.Context, item model.TaskChecklistItem, event model.SessionMessage) (model.TaskChecklistItem, error)
	GetChecklistItem(ctx context.Context, taskID, itemID uuid.UUID) (model.TaskChecklistItem, error)
	UpdateChecklistItem(ctx context.Context, taskID, itemID uuid.UUID, title *string, checked *bool, updatedBy uuid.UUID, now time.Time, events []model.SessionMessage) (model.TaskChecklistItem, error)
	DeleteChecklistItem(ctx context.Context, taskID, itemID uuid.UUID, now time.Time, event model.SessionMessage) error
	UpsertTaskMember(ctx context.Context, taskID, accountID uuid.UUID, role model.CardRole, removeObserver bool, now time.Time, event model.SessionMessage) error
	RemoveTaskMember(ctx context.Context, taskID, accountID uuid.UUID, now time.Time, event model.SessionMessage) error
	TransitionTaskState(ctx context.Context, params StateTransitionParams) (model.Task, error)
	AutoStartDueTasks(ctx context.Context, now time.Time) (int, error)
	ListTaskMessages(ctx context.Context, taskID uuid.UUID, afterSeq int64, limit int) ([]model.SessionMessage, error)
	ListTaskInboxItems(ctx context.Context, taskID uuid.UUID) ([]model.InboxItem, error)

	// Session Chat, Recall, Inbox, Review, Handover & SSE Support (M3)
	ListActiveGlobalAdminIDs(ctx context.Context) ([]uuid.UUID, error)
	CreateSessionMessageAndInbox(ctx context.Context, taskID uuid.UUID, roleUpserts []MemberUpsertOp, eventsBefore []model.SessionMessage, msg model.SessionMessage, inbox []model.InboxItem, now time.Time) (model.SessionMessage, error)
	GetSessionMessage(ctx context.Context, messageID uuid.UUID) (model.SessionMessage, error)
	RecallSessionMessage(ctx context.Context, messageID, actorID uuid.UUID, now time.Time) (model.SessionMessage, []uuid.UUID, error)
	ListMessageHandledFlags(ctx context.Context, taskID uuid.UUID) (map[uuid.UUID]bool, error)
	GetInboxItem(ctx context.Context, itemID uuid.UUID) (model.InboxItem, error)
	ListPendingInboxForAccount(ctx context.Context, recipientID uuid.UUID) ([]InboxItemWithMessage, error)
	ListPendingInboxForTaskRecipient(ctx context.Context, taskID, recipientID uuid.UUID) ([]InboxItemWithMessage, error)
	ReplyInboxItem(ctx context.Context, params ReplyInboxParams) (ReplyInboxResult, error)
	AcknowledgeInboxItem(ctx context.Context, itemID, recipientID uuid.UUID, now time.Time) (model.InboxItem, error)
	RequestReviewTx(ctx context.Context, params ReviewRequestParams) (model.SessionMessage, error)
	ResolveReviewTx(ctx context.Context, params ReviewResolveParams) (model.Task, []model.SessionMessage, error)
	HasPendingHandover(ctx context.Context, taskID uuid.UUID) (bool, error)
	CreateHandoverRequestTx(ctx context.Context, taskID uuid.UUID, msg model.SessionMessage, item model.InboxItem, now time.Time) (model.SessionMessage, error)
	ResolveHandoverTx(ctx context.Context, params HandoverResolveParams) (model.Task, model.SessionMessage, error)

	// Webhooks & Transactional Outbox (M4)
	webhook.OutboxStore
	CreateWebhook(ctx context.Context, wh model.Webhook) (model.Webhook, error)
	GetWebhook(ctx context.Context, id uuid.UUID) (model.Webhook, error)
	ListWebhooks(ctx context.Context, accountIDs []uuid.UUID, allAccounts bool) ([]model.Webhook, error)
	UpdateWebhook(ctx context.Context, id uuid.UUID, url *string, events []string, enabled *bool, newSecret *string) (model.Webhook, error)
	DeleteWebhook(ctx context.Context, id uuid.UUID) error
	EnqueueWebhookDeliveries(ctx context.Context, accountIDs []uuid.UUID, eventType string, payload []byte, now time.Time) (int, error)
	EnqueueSingleWebhookDelivery(ctx context.Context, webhookID uuid.UUID, eventType string, payload []byte, now time.Time) (model.WebhookDelivery, error)
	ListWebhookDeliveries(ctx context.Context, webhookID uuid.UUID, limit int) ([]model.WebhookDelivery, error)

	// Readable UTF-8 JSON Backup & Atomic Restore (M5)
	GetBackupSummary(ctx context.Context) (backup.Counts, error)
	ExportSnapshot(ctx context.Context) (backup.Data, error)
	RestoreSnapshot(ctx context.Context, data backup.Data, force bool) error
}
