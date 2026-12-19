package backup

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/domain/schedule"
)

const (
	FormatIdentifier     = "flow-backup"
	CurrentFormatVersion = 1
	MaxBackupBytes       = 64 << 20 // 64 MiB
)

type Mode string

const (
	ModeFull     Mode = "full"
	ModeRedacted Mode = "redacted"
)

func (m Mode) Valid() bool {
	return m == ModeFull || m == ModeRedacted
}

var (
	ErrInvalidBackup         = errors.New("invalid backup format or data")
	ErrChecksumMismatch      = errors.New("backup checksum mismatch")
	ErrRedactedNotRestorable = errors.New("redacted backups cannot be restored")
	ErrVersionUnsupported    = errors.New("unsupported backup format version")
)

// Counts summarizes core record counts inside a backup or live instance.
type Counts struct {
	Accounts        int `json:"accounts"`
	Teams           int `json:"teams"`
	Projects        int `json:"projects"`
	Tasks           int `json:"tasks"`
	SessionMessages int `json:"session_messages"`
	InboxItems      int `json:"inbox_items"`
	Webhooks        int `json:"webhooks"`
}

// Envelope is the top-level readable UTF-8 JSON structure of a flow backup file.
type Envelope struct {
	Format         string    `json:"format"`
	FormatVersion  int       `json:"format_version"`
	AppVersion     string    `json:"app_version"`
	Mode           Mode      `json:"mode"`
	ExportedAt     time.Time `json:"exported_at"`
	ChecksumSHA256 string    `json:"checksum_sha256"`
	Counts         Counts    `json:"counts"`
	Data           Data      `json:"data"`
}

// ParsedBackup is the validated, upgraded backup returned by ParseAndValidateForRestore.
type ParsedBackup struct {
	FormatVersion int
	AppVersion    string
	ExportedAt    time.Time
	Counts        Counts
	Data          Data
}

// Data contains all portable instance tables for lossless migration.
type Data struct {
	InstanceSettings   InstanceSettingsRecord    `json:"instance_settings"`
	Accounts           []AccountRecord           `json:"accounts"`
	OAuthIdentities    []OAuthIdentityRecord     `json:"oauth_identities"`
	InviteLinks        []InviteLinkRecord        `json:"invite_links"`
	APITokens          []APITokenRecord          `json:"api_tokens"`
	Teams              []TeamRecord              `json:"teams"`
	TeamMembers        []TeamMemberRecord        `json:"team_members"`
	Projects           []ProjectRecord           `json:"projects"`
	ProjectMembers     []ProjectMemberRecord     `json:"project_members"`
	Tasks              []TaskRecord              `json:"tasks"`
	TaskChecklistItems []TaskChecklistItemRecord `json:"task_checklist_items"`
	TaskMembers        []TaskMemberRecord        `json:"task_members"`
	TaskPauseIntervals []TaskPauseIntervalRecord `json:"task_pause_intervals"`
	SessionMessages    []SessionMessageRecord    `json:"session_messages"`
	InboxItems         []InboxItemRecord         `json:"inbox_items"`
	Webhooks           []WebhookRecord           `json:"webhooks"`
}

type InstanceSettingsRecord struct {
	InitializedAt   *time.Time `json:"initialized_at"`
	DefaultTimezone string     `json:"default_timezone"`
	BackupFormatVer int        `json:"backup_format_ver"`
}

type AccountRecord struct {
	ID            uuid.UUID           `json:"id"`
	Kind          model.AccountKind   `json:"kind"`
	Username      string              `json:"username"`
	DisplayName   string              `json:"display_name"`
	Email         *string             `json:"email"`
	PasswordHash  *string             `json:"password_hash"`
	IsGlobalAdmin bool                `json:"is_global_admin"`
	AgentOwnerID  *uuid.UUID          `json:"agent_owner_id"`
	Status        model.AccountStatus `json:"status"`
	Locale        model.Locale        `json:"locale"`
	Theme         model.Theme         `json:"theme"`
	CreatedAt     time.Time           `json:"created_at"`
	DisabledAt    *time.Time          `json:"disabled_at"`
}

type OAuthIdentityRecord struct {
	ID            uuid.UUID           `json:"id"`
	AccountID     uuid.UUID           `json:"account_id"`
	Provider      model.OAuthProvider `json:"provider"`
	Subject       string              `json:"subject"`
	ProviderEmail *string             `json:"provider_email"`
	CreatedAt     time.Time           `json:"created_at"`
}

type InviteLinkRecord struct {
	ID        uuid.UUID  `json:"id"`
	TokenHash string     `json:"token_hash"`
	CreatedBy uuid.UUID  `json:"created_by"`
	Note      string     `json:"note"`
	ExpiresAt time.Time  `json:"expires_at"`
	UsedBy    *uuid.UUID `json:"used_by"`
	UsedAt    *time.Time `json:"used_at"`
	RevokedAt *time.Time `json:"revoked_at"`
	CreatedAt time.Time  `json:"created_at"`
}

type APITokenRecord struct {
	ID          uuid.UUID  `json:"id"`
	AccountID   uuid.UUID  `json:"account_id"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"token_prefix"`
	TokenHash   string     `json:"token_hash"`
	ExpiresAt   *time.Time `json:"expires_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
	RevokedAt   *time.Time `json:"revoked_at"`
	CreatedBy   uuid.UUID  `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
}

type TeamRecord struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	Timezone       string     `json:"timezone"`
	AdminAccountID uuid.UUID  `json:"admin_account_id"`
	ArchivedAt     *time.Time `json:"archived_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

type TeamMemberRecord struct {
	TeamID    uuid.UUID `json:"team_id"`
	AccountID uuid.UUID `json:"account_id"`
	JoinedAt  time.Time `json:"joined_at"`
}

type ProjectRecord struct {
	ID             uuid.UUID  `json:"id"`
	TeamID         uuid.UUID  `json:"team_id"`
	Name           string     `json:"name"`
	Description    string     `json:"description"`
	AdminAccountID uuid.UUID  `json:"admin_account_id"`
	ArchivedAt     *time.Time `json:"archived_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

type ProjectMemberRecord struct {
	ProjectID uuid.UUID `json:"project_id"`
	AccountID uuid.UUID `json:"account_id"`
	JoinedAt  time.Time `json:"joined_at"`
}

type TaskRecord struct {
	ID                    uuid.UUID           `json:"id"`
	ProjectID             uuid.UUID           `json:"project_id"`
	Title                 string              `json:"title"`
	Priority              model.TaskPriority  `json:"priority"`
	Status                model.TaskStatus    `json:"status"`
	PausedFromStatus      *model.TaskStatus   `json:"paused_from_status"`
	PlannedStartDate      model.Date          `json:"planned_start_date"`
	PlannedDueDate        model.Date          `json:"planned_due_date"`
	StartLocked           bool                `json:"start_locked"`
	Goal                  string              `json:"goal"`
	AcceptanceCriteria    string              `json:"acceptance_criteria"`
	CustomFields          []model.CustomField `json:"custom_fields"`
	CreatorID             uuid.UUID           `json:"creator_id"`
	OwnerID               uuid.UUID           `json:"owner_id"`
	LastReviewApplicantID *uuid.UUID          `json:"last_review_applicant_id"`
	LastReviewSummary     string              `json:"last_review_summary"`
	LastReviewLinks       []string            `json:"last_review_links"`
	InitialAssignAcked    bool                `json:"initial_assign_acked"`
	CompletedAt           *time.Time          `json:"completed_at"`
	CancelledAt           *time.Time          `json:"cancelled_at"`
	CreatedAt             time.Time           `json:"created_at"`
	UpdatedAt             time.Time           `json:"updated_at"`
}

type TaskChecklistItemRecord struct {
	ID        uuid.UUID `json:"id"`
	TaskID    uuid.UUID `json:"task_id"`
	Title     string    `json:"title"`
	Checked   bool      `json:"checked"`
	Position  int       `json:"position"`
	UpdatedBy uuid.UUID `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

type TaskMemberRecord struct {
	TaskID    uuid.UUID      `json:"task_id"`
	AccountID uuid.UUID      `json:"account_id"`
	Role      model.CardRole `json:"role"`
	JoinedAt  time.Time      `json:"joined_at"`
}

type TaskPauseIntervalRecord struct {
	ID          uuid.UUID   `json:"id"`
	TaskID      uuid.UUID   `json:"task_id"`
	PausedAt    time.Time   `json:"paused_at"`
	PausedDate  model.Date  `json:"paused_date"`
	ResumedAt   *time.Time  `json:"resumed_at"`
	ResumedDate *model.Date `json:"resumed_date"`
	PausedBy    uuid.UUID   `json:"paused_by"`
	ResumedBy   *uuid.UUID  `json:"resumed_by"`
}

type SessionMessageRecord struct {
	ID                     uuid.UUID                `json:"id"`
	TaskID                 uuid.UUID                `json:"task_id"`
	Seq                    int64                    `json:"seq"`
	Kind                   model.MessageKind        `json:"kind"`
	ReplyMode              model.ReplyMode          `json:"reply_mode"`
	ParentMessageID        *uuid.UUID               `json:"parent_message_id"`
	Content                string                   `json:"content"`
	Links                  []string                 `json:"links"`
	Mentions               []model.MessageMention   `json:"mentions"`
	EventType              *string                  `json:"event_type"`
	EventPayload           map[string]any           `json:"event_payload"`
	SenderID               *uuid.UUID               `json:"sender_id"`
	SenderNameSnapshot     string                   `json:"sender_name_snapshot"`
	SenderKindSnapshot     model.SenderKindSnapshot `json:"sender_kind_snapshot"`
	SenderRoleSnapshot     model.SenderRoleSnapshot `json:"sender_role_snapshot"`
	ResolvedByID           *uuid.UUID               `json:"resolved_by_id"`
	ResolvedByNameSnapshot *string                  `json:"resolved_by_name_snapshot"`
	ResolvedAt             *time.Time               `json:"resolved_at"`
	RecalledAt             *time.Time               `json:"recalled_at"`
	RecalledBy             *uuid.UUID               `json:"recalled_by"`
	CreatedAt              time.Time                `json:"created_at"`
}

type InboxItemRecord struct {
	ID                    uuid.UUID             `json:"id"`
	TaskID                uuid.UUID             `json:"task_id"`
	MessageID             uuid.UUID             `json:"message_id"`
	RecipientID           uuid.UUID             `json:"recipient_id"`
	ActionType            model.InboxActionType `json:"action_type"`
	RequesterID           *uuid.UUID            `json:"requester_id"`
	RequesterNameSnapshot string                `json:"requester_name_snapshot"`
	Status                model.InboxItemStatus `json:"status"`
	StatusReason          string                `json:"status_reason"`
	SupersededByName      *string               `json:"superseded_by_name"`
	CreatedAt             time.Time             `json:"created_at"`
	ResolvedAt            *time.Time            `json:"resolved_at"`
}

type WebhookRecord struct {
	ID        uuid.UUID `json:"id"`
	AccountID uuid.UUID `json:"account_id"`
	URL       string    `json:"url"`
	Secret    string    `json:"secret"`
	Events    []string  `json:"events"`
	Enabled   bool      `json:"enabled"`
	CreatedBy uuid.UUID `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// ComputeCounts derives Counts from Data.
func ComputeCounts(d Data) Counts {
	return Counts{
		Accounts:        len(d.Accounts),
		Teams:           len(d.Teams),
		Projects:        len(d.Projects),
		Tasks:           len(d.Tasks),
		SessionMessages: len(d.SessionMessages),
		InboxItems:      len(d.InboxItems),
		Webhooks:        len(d.Webhooks),
	}
}

// NormalizeData sorts every table deterministically (ensuring FK-safe parent-before-child ordering)
// and replaces nil slices with empty slices so exported JSON is always clean and stable.
func NormalizeData(d Data) Data {
	if d.Accounts == nil {
		d.Accounts = []AccountRecord{}
	}
	if d.OAuthIdentities == nil {
		d.OAuthIdentities = []OAuthIdentityRecord{}
	}
	if d.InviteLinks == nil {
		d.InviteLinks = []InviteLinkRecord{}
	}
	if d.APITokens == nil {
		d.APITokens = []APITokenRecord{}
	}
	if d.Teams == nil {
		d.Teams = []TeamRecord{}
	}
	if d.TeamMembers == nil {
		d.TeamMembers = []TeamMemberRecord{}
	}
	if d.Projects == nil {
		d.Projects = []ProjectRecord{}
	}
	if d.ProjectMembers == nil {
		d.ProjectMembers = []ProjectMemberRecord{}
	}
	if d.Tasks == nil {
		d.Tasks = []TaskRecord{}
	}
	for i := range d.Tasks {
		if d.Tasks[i].CustomFields == nil {
			d.Tasks[i].CustomFields = []model.CustomField{}
		}
		if d.Tasks[i].LastReviewLinks == nil {
			d.Tasks[i].LastReviewLinks = []string{}
		}
	}
	if d.TaskChecklistItems == nil {
		d.TaskChecklistItems = []TaskChecklistItemRecord{}
	}
	if d.TaskMembers == nil {
		d.TaskMembers = []TaskMemberRecord{}
	}
	if d.TaskPauseIntervals == nil {
		d.TaskPauseIntervals = []TaskPauseIntervalRecord{}
	}
	if d.SessionMessages == nil {
		d.SessionMessages = []SessionMessageRecord{}
	}
	for i := range d.SessionMessages {
		if d.SessionMessages[i].Links == nil {
			d.SessionMessages[i].Links = []string{}
		}
		if d.SessionMessages[i].Mentions == nil {
			d.SessionMessages[i].Mentions = []model.MessageMention{}
		}
	}
	if d.InboxItems == nil {
		d.InboxItems = []InboxItemRecord{}
	}
	if d.Webhooks == nil {
		d.Webhooks = []WebhookRecord{}
	}
	for i := range d.Webhooks {
		if d.Webhooks[i].Events == nil {
			d.Webhooks[i].Events = []string{}
		}
	}

	// Humans before Agents so agent_owner_id FK is always satisfied in single pass.
	sort.Slice(d.Accounts, func(i, j int) bool {
		hi := d.Accounts[i].Kind == model.AccountKindHuman
		hj := d.Accounts[j].Kind == model.AccountKindHuman
		if hi != hj {
			return hi
		}
		if !d.Accounts[i].CreatedAt.Equal(d.Accounts[j].CreatedAt) {
			return d.Accounts[i].CreatedAt.Before(d.Accounts[j].CreatedAt)
		}
		return d.Accounts[i].ID.String() < d.Accounts[j].ID.String()
	})
	sort.Slice(d.OAuthIdentities, func(i, j int) bool {
		if !d.OAuthIdentities[i].CreatedAt.Equal(d.OAuthIdentities[j].CreatedAt) {
			return d.OAuthIdentities[i].CreatedAt.Before(d.OAuthIdentities[j].CreatedAt)
		}
		return d.OAuthIdentities[i].ID.String() < d.OAuthIdentities[j].ID.String()
	})
	sort.Slice(d.InviteLinks, func(i, j int) bool {
		if !d.InviteLinks[i].CreatedAt.Equal(d.InviteLinks[j].CreatedAt) {
			return d.InviteLinks[i].CreatedAt.Before(d.InviteLinks[j].CreatedAt)
		}
		return d.InviteLinks[i].ID.String() < d.InviteLinks[j].ID.String()
	})
	sort.Slice(d.APITokens, func(i, j int) bool {
		if !d.APITokens[i].CreatedAt.Equal(d.APITokens[j].CreatedAt) {
			return d.APITokens[i].CreatedAt.Before(d.APITokens[j].CreatedAt)
		}
		return d.APITokens[i].ID.String() < d.APITokens[j].ID.String()
	})
	sort.Slice(d.Teams, func(i, j int) bool {
		if !d.Teams[i].CreatedAt.Equal(d.Teams[j].CreatedAt) {
			return d.Teams[i].CreatedAt.Before(d.Teams[j].CreatedAt)
		}
		return d.Teams[i].ID.String() < d.Teams[j].ID.String()
	})
	sort.Slice(d.TeamMembers, func(i, j int) bool {
		if d.TeamMembers[i].TeamID != d.TeamMembers[j].TeamID {
			return d.TeamMembers[i].TeamID.String() < d.TeamMembers[j].TeamID.String()
		}
		return d.TeamMembers[i].AccountID.String() < d.TeamMembers[j].AccountID.String()
	})
	sort.Slice(d.Projects, func(i, j int) bool {
		if !d.Projects[i].CreatedAt.Equal(d.Projects[j].CreatedAt) {
			return d.Projects[i].CreatedAt.Before(d.Projects[j].CreatedAt)
		}
		return d.Projects[i].ID.String() < d.Projects[j].ID.String()
	})
	sort.Slice(d.ProjectMembers, func(i, j int) bool {
		if d.ProjectMembers[i].ProjectID != d.ProjectMembers[j].ProjectID {
			return d.ProjectMembers[i].ProjectID.String() < d.ProjectMembers[j].ProjectID.String()
		}
		return d.ProjectMembers[i].AccountID.String() < d.ProjectMembers[j].AccountID.String()
	})
	sort.Slice(d.Tasks, func(i, j int) bool {
		if !d.Tasks[i].CreatedAt.Equal(d.Tasks[j].CreatedAt) {
			return d.Tasks[i].CreatedAt.Before(d.Tasks[j].CreatedAt)
		}
		return d.Tasks[i].ID.String() < d.Tasks[j].ID.String()
	})
	sort.Slice(d.TaskChecklistItems, func(i, j int) bool {
		if d.TaskChecklistItems[i].TaskID != d.TaskChecklistItems[j].TaskID {
			return d.TaskChecklistItems[i].TaskID.String() < d.TaskChecklistItems[j].TaskID.String()
		}
		if d.TaskChecklistItems[i].Position != d.TaskChecklistItems[j].Position {
			return d.TaskChecklistItems[i].Position < d.TaskChecklistItems[j].Position
		}
		return d.TaskChecklistItems[i].ID.String() < d.TaskChecklistItems[j].ID.String()
	})
	sort.Slice(d.TaskMembers, func(i, j int) bool {
		if d.TaskMembers[i].TaskID != d.TaskMembers[j].TaskID {
			return d.TaskMembers[i].TaskID.String() < d.TaskMembers[j].TaskID.String()
		}
		if d.TaskMembers[i].AccountID != d.TaskMembers[j].AccountID {
			return d.TaskMembers[i].AccountID.String() < d.TaskMembers[j].AccountID.String()
		}
		return d.TaskMembers[i].Role < d.TaskMembers[j].Role
	})
	sort.Slice(d.TaskPauseIntervals, func(i, j int) bool {
		if d.TaskPauseIntervals[i].TaskID != d.TaskPauseIntervals[j].TaskID {
			return d.TaskPauseIntervals[i].TaskID.String() < d.TaskPauseIntervals[j].TaskID.String()
		}
		if !d.TaskPauseIntervals[i].PausedAt.Equal(d.TaskPauseIntervals[j].PausedAt) {
			return d.TaskPauseIntervals[i].PausedAt.Before(d.TaskPauseIntervals[j].PausedAt)
		}
		return d.TaskPauseIntervals[i].ID.String() < d.TaskPauseIntervals[j].ID.String()
	})
	// Sorted by task_id ASC, seq ASC so parent_message_id rows precede replies.
	sort.Slice(d.SessionMessages, func(i, j int) bool {
		if d.SessionMessages[i].TaskID != d.SessionMessages[j].TaskID {
			return d.SessionMessages[i].TaskID.String() < d.SessionMessages[j].TaskID.String()
		}
		if d.SessionMessages[i].Seq != d.SessionMessages[j].Seq {
			return d.SessionMessages[i].Seq < d.SessionMessages[j].Seq
		}
		return d.SessionMessages[i].ID.String() < d.SessionMessages[j].ID.String()
	})
	sort.Slice(d.InboxItems, func(i, j int) bool {
		if !d.InboxItems[i].CreatedAt.Equal(d.InboxItems[j].CreatedAt) {
			return d.InboxItems[i].CreatedAt.Before(d.InboxItems[j].CreatedAt)
		}
		return d.InboxItems[i].ID.String() < d.InboxItems[j].ID.String()
	})
	sort.Slice(d.Webhooks, func(i, j int) bool {
		if !d.Webhooks[i].CreatedAt.Equal(d.Webhooks[j].CreatedAt) {
			return d.Webhooks[i].CreatedAt.Before(d.Webhooks[j].CreatedAt)
		}
		return d.Webhooks[i].ID.String() < d.Webhooks[j].ID.String()
	})
	return d
}

// RedactData scrubs sensitive credentials/hashes/secrets for safe human-readable archival.
func RedactData(d Data) Data {
	const redacted = "[REDACTED]"
	accounts := make([]AccountRecord, len(d.Accounts))
	copy(accounts, d.Accounts)
	for i := range accounts {
		accounts[i].PasswordHash = nil
	}
	d.Accounts = accounts

	oauths := make([]OAuthIdentityRecord, len(d.OAuthIdentities))
	copy(oauths, d.OAuthIdentities)
	for i := range oauths {
		oauths[i].Subject = redacted
	}
	d.OAuthIdentities = oauths

	invites := make([]InviteLinkRecord, len(d.InviteLinks))
	copy(invites, d.InviteLinks)
	for i := range invites {
		invites[i].TokenHash = redacted
	}
	d.InviteLinks = invites

	tokens := make([]APITokenRecord, len(d.APITokens))
	copy(tokens, d.APITokens)
	for i := range tokens {
		tokens[i].TokenHash = redacted
	}
	d.APITokens = tokens

	webhooks := make([]WebhookRecord, len(d.Webhooks))
	copy(webhooks, d.Webhooks)
	for i := range webhooks {
		webhooks[i].Secret = redacted
	}
	d.Webhooks = webhooks
	return d
}

func marshalJSONNoEscape(v any, indent bool) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// CanonicalChecksumSHA256 computes a deterministic SHA-256 hex digest over any JSON value
// (keys recursively sorted, whitespace stripped, HTML unescaped).
func CanonicalChecksumSHA256(rawJSON []byte) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(rawJSON))
	dec.UseNumber()
	var generic any
	if err := dec.Decode(&generic); err != nil {
		return "", fmt.Errorf("%w: invalid data JSON: %v", ErrInvalidBackup, err)
	}
	canonical, err := marshalJSONNoEscape(generic, false)
	if err != nil {
		return "", fmt.Errorf("%w: canonicalize data JSON: %v", ErrInvalidBackup, err)
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

// BuildBackup constructs and formats an indented readable UTF-8 JSON backup envelope with checksum.
func BuildBackup(data Data, mode Mode, appVersion string, exportedAt time.Time) (Envelope, []byte, error) {
	if !mode.Valid() {
		return Envelope{}, nil, fmt.Errorf("%w: mode must be full or redacted", ErrInvalidBackup)
	}
	normalized := NormalizeData(data)
	normalized.InstanceSettings.BackupFormatVer = CurrentFormatVersion
	if mode == ModeRedacted {
		normalized = RedactData(normalized)
	}

	rawData, err := marshalJSONNoEscape(normalized, false)
	if err != nil {
		return Envelope{}, nil, err
	}
	checksum, err := CanonicalChecksumSHA256(rawData)
	if err != nil {
		return Envelope{}, nil, err
	}

	env := Envelope{
		Format:         FormatIdentifier,
		FormatVersion:  CurrentFormatVersion,
		AppVersion:     appVersion,
		Mode:           mode,
		ExportedAt:     exportedAt.UTC(),
		ChecksumSHA256: checksum,
		Counts:         ComputeCounts(normalized),
		Data:           normalized,
	}
	pretty, err := marshalJSONNoEscape(env, true)
	if err != nil {
		return Envelope{}, nil, err
	}
	pretty = append(pretty, '\n')
	return env, pretty, nil
}

// UpgradeToCurrent applies deterministic pure schema migrations from older format versions up to CurrentFormatVersion.
func UpgradeToCurrent(fromVersion int, rawData json.RawMessage) (int, json.RawMessage, error) {
	if fromVersion < 1 || fromVersion > CurrentFormatVersion {
		return 0, nil, fmt.Errorf("%w: format_version %d (supported: 1..%d)", ErrVersionUnsupported, fromVersion, CurrentFormatVersion)
	}
	ver := fromVersion
	cur := rawData
	// Deterministic upgrade chain: future versions plug in v1->v2, v2->v3, ... here.
	for ver < CurrentFormatVersion {
		switch ver {
		default:
			return 0, nil, fmt.Errorf("%w: no upgrade path from v%d", ErrVersionUnsupported, ver)
		}
	}
	return ver, cur, nil
}

// ParseAndValidateForRestore parses a raw backup JSON document, enforces mode=full, version range,
// canonical SHA-256 checksum, deterministic upgrade chain, and full referential integrity.
func ParseAndValidateForRestore(raw []byte) (ParsedBackup, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return ParsedBackup{}, fmt.Errorf("%w: empty backup payload", ErrInvalidBackup)
	}

	var env struct {
		Format         string          `json:"format"`
		FormatVersion  int             `json:"format_version"`
		AppVersion     string          `json:"app_version"`
		Mode           Mode            `json:"mode"`
		ExportedAt     time.Time       `json:"exported_at"`
		ChecksumSHA256 string          `json:"checksum_sha256"`
		Data           json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return ParsedBackup{}, fmt.Errorf("%w: malformed JSON: %v", ErrInvalidBackup, err)
	}
	if env.Format != FormatIdentifier {
		return ParsedBackup{}, fmt.Errorf("%w: expected format %q, got %q", ErrInvalidBackup, FormatIdentifier, env.Format)
	}
	if env.Mode == ModeRedacted {
		return ParsedBackup{}, ErrRedactedNotRestorable
	}
	if env.Mode != ModeFull {
		return ParsedBackup{}, fmt.Errorf("%w: invalid backup mode %q", ErrInvalidBackup, env.Mode)
	}
	if env.FormatVersion < 1 || env.FormatVersion > CurrentFormatVersion {
		return ParsedBackup{}, fmt.Errorf("%w: format_version %d is not supported (max %d)", ErrVersionUnsupported, env.FormatVersion, CurrentFormatVersion)
	}
	if len(bytes.TrimSpace(env.Data)) == 0 || string(bytes.TrimSpace(env.Data)) == "null" {
		return ParsedBackup{}, fmt.Errorf("%w: missing backup data section", ErrInvalidBackup)
	}

	// Verify canonical SHA-256 checksum BEFORE upgrading or restoring
	expectedHash := strings.ToLower(strings.TrimSpace(env.ChecksumSHA256))
	if len(expectedHash) != 64 {
		return ParsedBackup{}, fmt.Errorf("%w: invalid checksum_sha256 format", ErrChecksumMismatch)
	}
	actualHash, err := CanonicalChecksumSHA256(env.Data)
	if err != nil {
		return ParsedBackup{}, err
	}
	if subtle.ConstantTimeCompare([]byte(expectedHash), []byte(actualHash)) != 1 {
		return ParsedBackup{}, ErrChecksumMismatch
	}

	upgradedVer, upgradedRaw, err := UpgradeToCurrent(env.FormatVersion, env.Data)
	if err != nil {
		return ParsedBackup{}, err
	}

	var data Data
	if err := json.Unmarshal(upgradedRaw, &data); err != nil {
		return ParsedBackup{}, fmt.Errorf("%w: decode backup data: %v", ErrInvalidBackup, err)
	}
	data = NormalizeData(data)
	data.InstanceSettings.BackupFormatVer = upgradedVer

	if err := ValidateData(data); err != nil {
		return ParsedBackup{}, err
	}

	return ParsedBackup{
		FormatVersion: upgradedVer,
		AppVersion:    env.AppVersion,
		ExportedAt:    env.ExportedAt.UTC(),
		Counts:        ComputeCounts(data),
		Data:          data,
	}, nil
}

// ValidateData verifies all domain invariants and foreign-key referential integrity before atomic restore.
func ValidateData(d Data) error {
	if d.InstanceSettings.InitializedAt == nil || d.InstanceSettings.InitializedAt.IsZero() {
		return fmt.Errorf("%w: instance_settings.initialized_at is required", ErrInvalidBackup)
	}
	if err := schedule.ValidateTimezone(d.InstanceSettings.DefaultTimezone); err != nil {
		return fmt.Errorf("%w: invalid instance default_timezone: %v", ErrInvalidBackup, err)
	}

	// 1. Accounts
	accountKinds := make(map[uuid.UUID]model.AccountKind, len(d.Accounts))
	seenUsernames := make(map[string]struct{}, len(d.Accounts))
	seenEmails := make(map[string]struct{}, len(d.Accounts))
	activeGlobalAdmins := 0
	for _, a := range d.Accounts {
		if a.ID == uuid.Nil {
			return fmt.Errorf("%w: account has nil id", ErrInvalidBackup)
		}
		if _, dup := accountKinds[a.ID]; dup {
			return fmt.Errorf("%w: duplicate account id %s", ErrInvalidBackup, a.ID)
		}
		if a.Kind != model.AccountKindHuman && a.Kind != model.AccountKindAgent {
			return fmt.Errorf("%w: invalid account kind %q", ErrInvalidBackup, a.Kind)
		}
		if a.Status != model.AccountStatusActive && a.Status != model.AccountStatusDisabled {
			return fmt.Errorf("%w: invalid account status %q", ErrInvalidBackup, a.Status)
		}
		if !a.Locale.Valid() {
			return fmt.Errorf("%w: invalid account locale %q", ErrInvalidBackup, a.Locale)
		}
		if !a.Theme.Valid() {
			return fmt.Errorf("%w: invalid account theme %q", ErrInvalidBackup, a.Theme)
		}
		uKey := strings.ToLower(strings.TrimSpace(a.Username))
		if uKey == "" {
			return fmt.Errorf("%w: account %s has empty username", ErrInvalidBackup, a.ID)
		}
		if _, dup := seenUsernames[uKey]; dup {
			return fmt.Errorf("%w: duplicate account username %q", ErrInvalidBackup, a.Username)
		}
		seenUsernames[uKey] = struct{}{}
		if a.Email != nil && strings.TrimSpace(*a.Email) != "" {
			eKey := strings.ToLower(strings.TrimSpace(*a.Email))
			if _, dup := seenEmails[eKey]; dup {
				return fmt.Errorf("%w: duplicate account email %q", ErrInvalidBackup, *a.Email)
			}
			seenEmails[eKey] = struct{}{}
		}
		if a.Kind == model.AccountKindHuman {
			if a.AgentOwnerID != nil {
				return fmt.Errorf("%w: human account %s cannot have agent_owner_id", ErrInvalidBackup, a.ID)
			}
			if a.IsGlobalAdmin && a.Status == model.AccountStatusActive {
				activeGlobalAdmins++
			}
		} else {
			if a.AgentOwnerID == nil || a.IsGlobalAdmin {
				return fmt.Errorf("%w: agent account %s must have agent_owner_id and cannot be global admin", ErrInvalidBackup, a.ID)
			}
		}
		accountKinds[a.ID] = a.Kind
	}
	if activeGlobalAdmins == 0 {
		return fmt.Errorf("%w: backup must contain at least one active global admin human account", ErrInvalidBackup)
	}
	for _, a := range d.Accounts {
		if a.AgentOwnerID != nil {
			ownerKind, ok := accountKinds[*a.AgentOwnerID]
			if !ok || ownerKind != model.AccountKindHuman {
				return fmt.Errorf("%w: agent %s references missing or non-human owner %s", ErrInvalidBackup, a.ID, *a.AgentOwnerID)
			}
		}
	}

	hasAccount := func(id uuid.UUID) bool {
		_, ok := accountKinds[id]
		return ok
	}

	// 2. OAuth identities
	seenOAuthIDs := make(map[uuid.UUID]struct{}, len(d.OAuthIdentities))
	seenOAuthSub := make(map[string]struct{}, len(d.OAuthIdentities))
	for _, o := range d.OAuthIdentities {
		if o.ID == uuid.Nil || !o.Provider.Valid() || strings.TrimSpace(o.Subject) == "" {
			return fmt.Errorf("%w: invalid oauth identity record", ErrInvalidBackup)
		}
		if _, dup := seenOAuthIDs[o.ID]; dup {
			return fmt.Errorf("%w: duplicate oauth identity id %s", ErrInvalidBackup, o.ID)
		}
		seenOAuthIDs[o.ID] = struct{}{}
		if !hasAccount(o.AccountID) {
			return fmt.Errorf("%w: oauth identity %s references missing account %s", ErrInvalidBackup, o.ID, o.AccountID)
		}
		key := string(o.Provider) + ":" + o.Subject
		if _, dup := seenOAuthSub[key]; dup {
			return fmt.Errorf("%w: duplicate oauth identity (%s, %s)", ErrInvalidBackup, o.Provider, o.Subject)
		}
		seenOAuthSub[key] = struct{}{}
	}

	// 3. Invite links
	seenInvIDs := make(map[uuid.UUID]struct{}, len(d.InviteLinks))
	seenInvHash := make(map[string]struct{}, len(d.InviteLinks))
	for _, inv := range d.InviteLinks {
		if inv.ID == uuid.Nil || strings.TrimSpace(inv.TokenHash) == "" {
			return fmt.Errorf("%w: invalid invite_link record", ErrInvalidBackup)
		}
		if _, dup := seenInvIDs[inv.ID]; dup {
			return fmt.Errorf("%w: duplicate invite_link id %s", ErrInvalidBackup, inv.ID)
		}
		seenInvIDs[inv.ID] = struct{}{}
		if _, dup := seenInvHash[inv.TokenHash]; dup {
			return fmt.Errorf("%w: duplicate invite_link token_hash", ErrInvalidBackup)
		}
		seenInvHash[inv.TokenHash] = struct{}{}
		if !hasAccount(inv.CreatedBy) || (inv.UsedBy != nil && !hasAccount(*inv.UsedBy)) {
			return fmt.Errorf("%w: invite_link %s references missing account", ErrInvalidBackup, inv.ID)
		}
	}

	// 4. API tokens
	seenTokIDs := make(map[uuid.UUID]struct{}, len(d.APITokens))
	seenTokHash := make(map[string]struct{}, len(d.APITokens))
	for _, tok := range d.APITokens {
		if tok.ID == uuid.Nil || strings.TrimSpace(tok.TokenHash) == "" {
			return fmt.Errorf("%w: invalid api_token record", ErrInvalidBackup)
		}
		if _, dup := seenTokIDs[tok.ID]; dup {
			return fmt.Errorf("%w: duplicate api_token id %s", ErrInvalidBackup, tok.ID)
		}
		seenTokIDs[tok.ID] = struct{}{}
		if _, dup := seenTokHash[tok.TokenHash]; dup {
			return fmt.Errorf("%w: duplicate api_token token_hash", ErrInvalidBackup)
		}
		seenTokHash[tok.TokenHash] = struct{}{}
		if !hasAccount(tok.AccountID) || !hasAccount(tok.CreatedBy) {
			return fmt.Errorf("%w: api_token %s references missing account", ErrInvalidBackup, tok.ID)
		}
	}

	// 5. Teams & TeamMembers
	teamIDs := make(map[uuid.UUID]struct{}, len(d.Teams))
	for _, t := range d.Teams {
		if t.ID == uuid.Nil || strings.TrimSpace(t.Name) == "" {
			return fmt.Errorf("%w: invalid team record", ErrInvalidBackup)
		}
		if _, dup := teamIDs[t.ID]; dup {
			return fmt.Errorf("%w: duplicate team id %s", ErrInvalidBackup, t.ID)
		}
		if err := schedule.ValidateTimezone(t.Timezone); err != nil {
			return fmt.Errorf("%w: team %s invalid timezone: %v", ErrInvalidBackup, t.ID, err)
		}
		if !hasAccount(t.AdminAccountID) {
			return fmt.Errorf("%w: team %s references missing admin %s", ErrInvalidBackup, t.ID, t.AdminAccountID)
		}
		teamIDs[t.ID] = struct{}{}
	}
	seenTM := make(map[string]struct{}, len(d.TeamMembers))
	for _, tm := range d.TeamMembers {
		if _, ok := teamIDs[tm.TeamID]; !ok || !hasAccount(tm.AccountID) {
			return fmt.Errorf("%w: team_member references missing team or account", ErrInvalidBackup)
		}
		k := tm.TeamID.String() + ":" + tm.AccountID.String()
		if _, dup := seenTM[k]; dup {
			return fmt.Errorf("%w: duplicate team_member %s", ErrInvalidBackup, k)
		}
		seenTM[k] = struct{}{}
	}

	// 6. Projects & ProjectMembers
	projectIDs := make(map[uuid.UUID]struct{}, len(d.Projects))
	for _, p := range d.Projects {
		if p.ID == uuid.Nil || strings.TrimSpace(p.Name) == "" {
			return fmt.Errorf("%w: invalid project record", ErrInvalidBackup)
		}
		if _, dup := projectIDs[p.ID]; dup {
			return fmt.Errorf("%w: duplicate project id %s", ErrInvalidBackup, p.ID)
		}
		if _, ok := teamIDs[p.TeamID]; !ok {
			return fmt.Errorf("%w: project %s references missing team %s", ErrInvalidBackup, p.ID, p.TeamID)
		}
		if !hasAccount(p.AdminAccountID) {
			return fmt.Errorf("%w: project %s references missing admin %s", ErrInvalidBackup, p.ID, p.AdminAccountID)
		}
		projectIDs[p.ID] = struct{}{}
	}
	seenPM := make(map[string]struct{}, len(d.ProjectMembers))
	for _, pm := range d.ProjectMembers {
		if _, ok := projectIDs[pm.ProjectID]; !ok || !hasAccount(pm.AccountID) {
			return fmt.Errorf("%w: project_member references missing project or account", ErrInvalidBackup)
		}
		k := pm.ProjectID.String() + ":" + pm.AccountID.String()
		if _, dup := seenPM[k]; dup {
			return fmt.Errorf("%w: duplicate project_member %s", ErrInvalidBackup, k)
		}
		seenPM[k] = struct{}{}
	}

	// 7. Tasks
	taskIDs := make(map[uuid.UUID]struct{}, len(d.Tasks))
	for _, t := range d.Tasks {
		if t.ID == uuid.Nil || strings.TrimSpace(t.Title) == "" {
			return fmt.Errorf("%w: invalid task record", ErrInvalidBackup)
		}
		if _, dup := taskIDs[t.ID]; dup {
			return fmt.Errorf("%w: duplicate task id %s", ErrInvalidBackup, t.ID)
		}
		if _, ok := projectIDs[t.ProjectID]; !ok {
			return fmt.Errorf("%w: task %s references missing project %s", ErrInvalidBackup, t.ID, t.ProjectID)
		}
		if !t.Priority.Valid() || !t.Status.Valid() {
			return fmt.Errorf("%w: task %s has invalid priority or status", ErrInvalidBackup, t.ID)
		}
		if t.PausedFromStatus != nil {
			switch *t.PausedFromStatus {
			case model.TaskStatusUnstarted, model.TaskStatusInProgress, model.TaskStatusPendingReview:
			default:
				return fmt.Errorf("%w: task %s has invalid paused_from_status %q", ErrInvalidBackup, t.ID, *t.PausedFromStatus)
			}
		}
		if t.PlannedStartDate.IsZero() || t.PlannedDueDate.IsZero() || t.PlannedDueDate.Before(t.PlannedStartDate) {
			return fmt.Errorf("%w: task %s has invalid planned dates", ErrInvalidBackup, t.ID)
		}
		if !hasAccount(t.CreatorID) || !hasAccount(t.OwnerID) || (t.LastReviewApplicantID != nil && !hasAccount(*t.LastReviewApplicantID)) {
			return fmt.Errorf("%w: task %s references missing account", ErrInvalidBackup, t.ID)
		}
		taskIDs[t.ID] = struct{}{}
	}

	// 8. Checklist items, Task members, Pause intervals
	seenCL := make(map[uuid.UUID]struct{}, len(d.TaskChecklistItems))
	for _, cl := range d.TaskChecklistItems {
		if cl.ID == uuid.Nil {
			return fmt.Errorf("%w: checklist item has nil id", ErrInvalidBackup)
		}
		if _, dup := seenCL[cl.ID]; dup {
			return fmt.Errorf("%w: duplicate checklist item id %s", ErrInvalidBackup, cl.ID)
		}
		seenCL[cl.ID] = struct{}{}
		if _, ok := taskIDs[cl.TaskID]; !ok || !hasAccount(cl.UpdatedBy) {
			return fmt.Errorf("%w: checklist item %s references missing task or account", ErrInvalidBackup, cl.ID)
		}
	}

	seenTaskMem := make(map[string]struct{}, len(d.TaskMembers))
	for _, tm := range d.TaskMembers {
		if _, ok := taskIDs[tm.TaskID]; !ok || !hasAccount(tm.AccountID) {
			return fmt.Errorf("%w: task_member references missing task or account", ErrInvalidBackup)
		}
		switch tm.Role {
		case model.CardRoleCreator, model.CardRoleOwner, model.CardRoleParticipant, model.CardRoleObserver:
		default:
			return fmt.Errorf("%w: invalid task_member role %q", ErrInvalidBackup, tm.Role)
		}
		k := tm.TaskID.String() + ":" + tm.AccountID.String() + ":" + string(tm.Role)
		if _, dup := seenTaskMem[k]; dup {
			return fmt.Errorf("%w: duplicate task_member %s", ErrInvalidBackup, k)
		}
		seenTaskMem[k] = struct{}{}
	}

	seenPI := make(map[uuid.UUID]struct{}, len(d.TaskPauseIntervals))
	for _, pi := range d.TaskPauseIntervals {
		if pi.ID == uuid.Nil {
			return fmt.Errorf("%w: pause interval has nil id", ErrInvalidBackup)
		}
		if _, dup := seenPI[pi.ID]; dup {
			return fmt.Errorf("%w: duplicate pause interval id %s", ErrInvalidBackup, pi.ID)
		}
		seenPI[pi.ID] = struct{}{}
		if _, ok := taskIDs[pi.TaskID]; !ok || !hasAccount(pi.PausedBy) || (pi.ResumedBy != nil && !hasAccount(*pi.ResumedBy)) {
			return fmt.Errorf("%w: pause interval %s references missing task or account", ErrInvalidBackup, pi.ID)
		}
	}

	// 9. Session messages
	msgTaskMap := make(map[uuid.UUID]uuid.UUID, len(d.SessionMessages))
	seenTaskSeq := make(map[string]struct{}, len(d.SessionMessages))
	for _, m := range d.SessionMessages {
		if m.ID == uuid.Nil {
			return fmt.Errorf("%w: session_message has nil id", ErrInvalidBackup)
		}
		if _, dup := msgTaskMap[m.ID]; dup {
			return fmt.Errorf("%w: duplicate session_message id %s", ErrInvalidBackup, m.ID)
		}
		if _, ok := taskIDs[m.TaskID]; !ok {
			return fmt.Errorf("%w: session_message %s references missing task %s", ErrInvalidBackup, m.ID, m.TaskID)
		}
		seqKey := fmt.Sprintf("%s:%d", m.TaskID.String(), m.Seq)
		if _, dup := seenTaskSeq[seqKey]; dup {
			return fmt.Errorf("%w: duplicate session_message (task_id, seq) %s", ErrInvalidBackup, seqKey)
		}
		seenTaskSeq[seqKey] = struct{}{}
		if (m.SenderID != nil && !hasAccount(*m.SenderID)) ||
			(m.ResolvedByID != nil && !hasAccount(*m.ResolvedByID)) ||
			(m.RecalledBy != nil && !hasAccount(*m.RecalledBy)) {
			return fmt.Errorf("%w: session_message %s references missing account", ErrInvalidBackup, m.ID)
		}
		msgTaskMap[m.ID] = m.TaskID
	}
	for _, m := range d.SessionMessages {
		if m.ParentMessageID != nil {
			parentTask, ok := msgTaskMap[*m.ParentMessageID]
			if !ok || parentTask != m.TaskID {
				return fmt.Errorf("%w: session_message %s references invalid parent_message_id %s", ErrInvalidBackup, m.ID, *m.ParentMessageID)
			}
		}
	}

	// 10. Inbox items
	seenInboxIDs := make(map[uuid.UUID]struct{}, len(d.InboxItems))
	seenInboxMsgRecip := make(map[string]struct{}, len(d.InboxItems))
	for _, it := range d.InboxItems {
		if it.ID == uuid.Nil {
			return fmt.Errorf("%w: inbox_item has nil id", ErrInvalidBackup)
		}
		if _, dup := seenInboxIDs[it.ID]; dup {
			return fmt.Errorf("%w: duplicate inbox_item id %s", ErrInvalidBackup, it.ID)
		}
		seenInboxIDs[it.ID] = struct{}{}
		if _, ok := taskIDs[it.TaskID]; !ok {
			return fmt.Errorf("%w: inbox_item %s references missing task %s", ErrInvalidBackup, it.ID, it.TaskID)
		}
		if msgTask, ok := msgTaskMap[it.MessageID]; !ok || msgTask != it.TaskID {
			return fmt.Errorf("%w: inbox_item %s references missing or mismatched message %s", ErrInvalidBackup, it.ID, it.MessageID)
		}
		if !hasAccount(it.RecipientID) || (it.RequesterID != nil && !hasAccount(*it.RequesterID)) {
			return fmt.Errorf("%w: inbox_item %s references missing account", ErrInvalidBackup, it.ID)
		}
		mrKey := it.MessageID.String() + ":" + it.RecipientID.String()
		if _, dup := seenInboxMsgRecip[mrKey]; dup {
			return fmt.Errorf("%w: duplicate inbox_item (message_id, recipient_id) %s", ErrInvalidBackup, mrKey)
		}
		seenInboxMsgRecip[mrKey] = struct{}{}
	}

	// 11. Webhooks
	seenWhIDs := make(map[uuid.UUID]struct{}, len(d.Webhooks))
	for _, wh := range d.Webhooks {
		if wh.ID == uuid.Nil || strings.TrimSpace(wh.URL) == "" || strings.TrimSpace(wh.Secret) == "" {
			return fmt.Errorf("%w: invalid webhook record", ErrInvalidBackup)
		}
		if _, dup := seenWhIDs[wh.ID]; dup {
			return fmt.Errorf("%w: duplicate webhook id %s", ErrInvalidBackup, wh.ID)
		}
		seenWhIDs[wh.ID] = struct{}{}
		if !hasAccount(wh.AccountID) || !hasAccount(wh.CreatedBy) {
			return fmt.Errorf("%w: webhook %s references missing account", ErrInvalidBackup, wh.ID)
		}
	}

	return nil
}
