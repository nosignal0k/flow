package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type AccountKind string

const (
	AccountKindHuman AccountKind = "human"
	AccountKindAgent AccountKind = "agent"
)

type AccountStatus string

const (
	AccountStatusActive   AccountStatus = "active"
	AccountStatusDisabled AccountStatus = "disabled"
)

type Locale string

const (
	LocaleZhCN Locale = "zh-CN"
	LocaleEnUS Locale = "en-US"
)

func (l Locale) Valid() bool {
	return l == LocaleZhCN || l == LocaleEnUS
}

type Theme string

const (
	ThemeLight  Theme = "light"
	ThemeDark   Theme = "dark"
	ThemeSystem Theme = "system"
)

func (t Theme) Valid() bool {
	return t == ThemeLight || t == ThemeDark || t == ThemeSystem
}

type OAuthProvider string

const (
	OAuthProviderOIDC      OAuthProvider = "oidc"
	OAuthProviderGoogle    OAuthProvider = "google"
	OAuthProviderMicrosoft OAuthProvider = "microsoft"
	OAuthProviderGitHub    OAuthProvider = "github"
)

func (p OAuthProvider) Valid() bool {
	switch p {
	case OAuthProviderOIDC, OAuthProviderGoogle, OAuthProviderMicrosoft, OAuthProviderGitHub:
		return true
	default:
		return false
	}
}

type TaskPriority string

const (
	TaskPriorityP0 TaskPriority = "P0"
	TaskPriorityP1 TaskPriority = "P1"
	TaskPriorityP2 TaskPriority = "P2"
	TaskPriorityP3 TaskPriority = "P3"
)

func (p TaskPriority) Valid() bool {
	switch p {
	case TaskPriorityP0, TaskPriorityP1, TaskPriorityP2, TaskPriorityP3:
		return true
	default:
		return false
	}
}

type TaskStatus string

const (
	TaskStatusUnstarted     TaskStatus = "unstarted"
	TaskStatusInProgress    TaskStatus = "in_progress"
	TaskStatusPendingReview TaskStatus = "pending_review"
	TaskStatusCompleted     TaskStatus = "completed"
	TaskStatusPaused        TaskStatus = "paused"
	TaskStatusCancelled     TaskStatus = "cancelled"
)

func (s TaskStatus) Valid() bool {
	switch s {
	case TaskStatusUnstarted, TaskStatusInProgress, TaskStatusPendingReview,
		TaskStatusCompleted, TaskStatusPaused, TaskStatusCancelled:
		return true
	default:
		return false
	}
}

func (s TaskStatus) IsTerminal() bool {
	return s == TaskStatusCompleted || s == TaskStatusCancelled
}

type CardRole string

const (
	CardRoleCreator     CardRole = "creator"
	CardRoleOwner       CardRole = "owner"
	CardRoleParticipant CardRole = "participant"
	CardRoleObserver    CardRole = "observer"
)

type CardColor string

const (
	CardColorRed   CardColor = "red"   // Owner (including dual Creator+Owner)
	CardColorGreen CardColor = "green" // Creator
	CardColorAmber CardColor = "amber" // Participant
	CardColorBlue  CardColor = "blue"  // Observer
	CardColorGray  CardColor = "gray"  // Admin read-only (no card role)
)

type MessageKind string

const (
	MessageKindPlain             MessageKind = "plain"
	MessageKindQuestion          MessageKind = "question"
	MessageKindReply             MessageKind = "reply"
	MessageKindArchivedLateReply MessageKind = "archived_late_reply"
	MessageKindAssignmentNotice  MessageKind = "assignment_notice"
	MessageKindReviewRequest     MessageKind = "review_request"
	MessageKindReviewReject      MessageKind = "review_reject"
	MessageKindHandoverRequest   MessageKind = "handover_request"
	MessageKindOffboardingNotice MessageKind = "offboarding_notice"
	MessageKindSystemEvent       MessageKind = "system_event"
)

type ReplyMode string

const (
	ReplyModeNone ReplyMode = "none"
	ReplyModeAll  ReplyMode = "all"
	ReplyModeAny  ReplyMode = "any"
)

type SenderKindSnapshot string

const (
	SenderKindHuman  SenderKindSnapshot = "human"
	SenderKindAgent  SenderKindSnapshot = "agent"
	SenderKindSystem SenderKindSnapshot = "system"
)

type SenderRoleSnapshot string

const (
	SenderRoleCreator      SenderRoleSnapshot = "creator"
	SenderRoleOwner        SenderRoleSnapshot = "owner"
	SenderRoleCreatorOwner SenderRoleSnapshot = "creator_owner"
	SenderRoleParticipant  SenderRoleSnapshot = "participant"
	SenderRoleObserver     SenderRoleSnapshot = "observer"
	SenderRoleSystem       SenderRoleSnapshot = "system"
)

type InboxActionType string

const (
	InboxActionReply          InboxActionType = "reply"
	InboxActionAcknowledge    InboxActionType = "acknowledge"
	InboxActionReview         InboxActionType = "review"
	InboxActionAcceptHandover InboxActionType = "accept_handover"
)

type InboxItemStatus string

const (
	InboxStatusPending    InboxItemStatus = "pending"
	InboxStatusCompleted  InboxItemStatus = "completed"
	InboxStatusSuperseded InboxItemStatus = "superseded"
	InboxStatusRecalled   InboxItemStatus = "recalled"
	InboxStatusExpired    InboxItemStatus = "expired"
)

type InstanceSettings struct {
	ID              int16
	InitializedAt   *time.Time
	DefaultTimezone string
	BackupFormatVer int
}

type Account struct {
	ID            uuid.UUID
	Kind          AccountKind
	Username      string
	DisplayName   string
	Email         *string
	PasswordHash  *string
	IsGlobalAdmin bool
	AgentOwnerID  *uuid.UUID
	Status        AccountStatus
	Locale        Locale
	Theme         Theme
	CreatedAt     time.Time
	DisabledAt    *time.Time
}

func (a Account) IsActive() bool {
	return a.Status == AccountStatusActive
}

func (a Account) HasPassword() bool {
	return a.PasswordHash != nil && *a.PasswordHash != ""
}

type OAuthIdentity struct {
	ID            uuid.UUID
	AccountID     uuid.UUID
	Provider      OAuthProvider
	Subject       string
	ProviderEmail *string
	CreatedAt     time.Time
}

type InviteLink struct {
	ID            uuid.UUID
	TokenHash     string
	CreatedBy     uuid.UUID
	CreatedByName string
	Note          string
	ExpiresAt     time.Time
	UsedBy        *uuid.UUID
	UsedByName    *string
	UsedAt        *time.Time
	RevokedAt     *time.Time
	CreatedAt     time.Time
}

type InviteStatus string

const (
	InviteStatusActive  InviteStatus = "active"
	InviteStatusUsed    InviteStatus = "used"
	InviteStatusExpired InviteStatus = "expired"
	InviteStatusRevoked InviteStatus = "revoked"
)

func (i InviteLink) StatusAt(now time.Time) InviteStatus {
	if i.RevokedAt != nil {
		return InviteStatusRevoked
	}
	if i.UsedAt != nil {
		return InviteStatusUsed
	}
	if !now.Before(i.ExpiresAt) {
		return InviteStatusExpired
	}
	return InviteStatusActive
}

type WebSession struct {
	ID        uuid.UUID
	AccountID uuid.UUID
	TokenHash string
	UserAgent string
	ExpiresAt time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
}

type APIToken struct {
	ID          uuid.UUID
	AccountID   uuid.UUID
	Name        string
	TokenPrefix string
	TokenHash   string
	ExpiresAt   *time.Time
	LastUsedAt  *time.Time
	RevokedAt   *time.Time
	CreatedBy   uuid.UUID
	CreatedAt   time.Time
}

type Team struct {
	ID               uuid.UUID
	Name             string
	Timezone         string
	AdminAccountID   uuid.UUID
	AdminDisplayName string
	MemberCount      int
	ProjectCount     int
	ArchivedAt       *time.Time
	CreatedAt        time.Time
}

type TeamMember struct {
	TeamID       uuid.UUID
	AccountID    uuid.UUID
	Username     string
	DisplayName  string
	Kind         AccountKind
	Status       AccountStatus
	AgentOwnerID *uuid.UUID
	IsTeamAdmin  bool
	JoinedAt     time.Time
}

type Project struct {
	ID               uuid.UUID
	TeamID           uuid.UUID
	TeamName         string
	Name             string
	Description      string
	AdminAccountID   uuid.UUID
	AdminDisplayName string
	MemberCount      int
	ArchivedAt       *time.Time
	CreatedAt        time.Time
}

type ProjectMember struct {
	ProjectID      uuid.UUID
	AccountID      uuid.UUID
	Username       string
	DisplayName    string
	Kind           AccountKind
	Status         AccountStatus
	AgentOwnerID   *uuid.UUID
	IsProjectAdmin bool
	JoinedAt       time.Time
}

type CustomField struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type Task struct {
	ID                    uuid.UUID
	ProjectID             uuid.UUID
	Title                 string
	Priority              TaskPriority
	Status                TaskStatus
	PausedFromStatus      *TaskStatus
	PlannedStartDate      Date
	PlannedDueDate        Date
	StartLocked           bool
	Goal                  string
	AcceptanceCriteria    string
	CustomFields          []CustomField
	CreatorID             uuid.UUID
	OwnerID               uuid.UUID
	LastReviewApplicantID *uuid.UUID
	LastReviewSummary     string
	LastReviewLinks       []string
	InitialAssignAcked    bool
	CompletedAt           *time.Time
	CancelledAt           *time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

type TaskPauseInterval struct {
	ID          uuid.UUID
	TaskID      uuid.UUID
	PausedAt    time.Time
	PausedDate  Date
	ResumedAt   *time.Time
	ResumedDate *Date
	PausedBy    uuid.UUID
	ResumedBy   *uuid.UUID
}

type TaskChecklistItem struct {
	ID        uuid.UUID
	TaskID    uuid.UUID
	Title     string
	Checked   bool
	Position  int
	UpdatedBy uuid.UUID
	UpdatedAt time.Time
}

type TaskMember struct {
	TaskID      uuid.UUID
	AccountID   uuid.UUID
	Username    string
	DisplayName string
	Kind        AccountKind
	Status      AccountStatus
	Roles       []CardRole
	JoinedAt    time.Time
}

type MessageMention struct {
	AccountID    uuid.UUID `json:"account_id"`
	NameSnapshot string    `json:"name_snapshot"`
}

type SessionMessage struct {
	ID                     uuid.UUID
	TaskID                 uuid.UUID
	Seq                    int64
	Kind                   MessageKind
	ReplyMode              ReplyMode
	ParentMessageID        *uuid.UUID
	Content                string
	Links                  []string
	Mentions               []MessageMention
	EventType              *string
	EventPayload           map[string]any
	SenderID               *uuid.UUID
	SenderNameSnapshot     string
	SenderKindSnapshot     SenderKindSnapshot
	SenderRoleSnapshot     SenderRoleSnapshot
	ResolvedByID           *uuid.UUID
	ResolvedByNameSnapshot *string
	ResolvedAt             *time.Time
	RecalledAt             *time.Time
	RecalledBy             *uuid.UUID
	CreatedAt              time.Time
}

type InboxItem struct {
	ID                    uuid.UUID
	TaskID                uuid.UUID
	MessageID             uuid.UUID
	RecipientID           uuid.UUID
	ActionType            InboxActionType
	RequesterID           *uuid.UUID
	RequesterNameSnapshot string
	Status                InboxItemStatus
	StatusReason          string
	SupersededByName      *string
	CreatedAt             time.Time
	ResolvedAt            *time.Time
}

type SecurityAuditLog struct {
	ID         uuid.UUID
	ActorID    *uuid.UUID
	EventType  string
	TargetType string
	TargetID   string
	IPAddress  string
	UserAgent  string
	DetailJSON json.RawMessage
	CreatedAt  time.Time
}

type WebhookDeliveryStatus string

const (
	WebhookDeliveryPending   WebhookDeliveryStatus = "pending"
	WebhookDeliveryDelivered WebhookDeliveryStatus = "delivered"
	WebhookDeliveryFailed    WebhookDeliveryStatus = "failed"
)

// SupportedWebhookEvents lists all subscribable domain events for M4 webhooks.
var SupportedWebhookEvents = []string{
	"inbox.item_created",
	"session.message_created",
	"session.message_recalled",
	"task.created",
	"task.status_changed",
	"task.member_changed",
	"task.review_requested",
	"task.review_rejected",
	"task.handover_requested",
	"task.offboarding_succession",
}

func IsSupportedWebhookEvent(ev string) bool {
	for _, s := range SupportedWebhookEvents {
		if s == ev {
			return true
		}
	}
	return false
}

type Webhook struct {
	ID                 uuid.UUID
	AccountID          uuid.UUID
	AccountUsername    string
	AccountDisplayName string
	AccountKind        AccountKind
	URL                string
	Secret             string
	Events             []string
	Enabled            bool
	CreatedBy          uuid.UUID
	CreatedAt          time.Time
}

type WebhookDelivery struct {
	ID             uuid.UUID
	WebhookID      uuid.UUID
	EventType      string
	Payload        json.RawMessage
	Status         WebhookDeliveryStatus
	AttemptCount   int
	NextRetryAt    time.Time
	LastHTTPStatus *int
	LastError      *string
	DeliveredAt    *time.Time
	CreatedAt      time.Time
}
