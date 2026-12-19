package httpapi

import (
	"encoding/json"
	"time"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/store"
)

type AccountDTO struct {
	ID            string  `json:"id"`
	Kind          string  `json:"kind"`
	Username      string  `json:"username"`
	DisplayName   string  `json:"display_name"`
	Email         *string `json:"email,omitempty"`
	IsGlobalAdmin bool    `json:"is_global_admin"`
	AgentOwnerID  *string `json:"agent_owner_id"`
	Status        string  `json:"status"`
	Locale        string  `json:"locale"`
	Theme         string  `json:"theme"`
	HasPassword   bool    `json:"has_password"`
	CreatedAt     string  `json:"created_at"`
	DisabledAt    *string `json:"disabled_at"`
}

func toAccountDTO(a model.Account) AccountDTO {
	var ownerID *string
	if a.AgentOwnerID != nil {
		s := a.AgentOwnerID.String()
		ownerID = &s
	}
	var disabledAt *string
	if a.DisabledAt != nil {
		s := a.DisabledAt.UTC().Format(time.RFC3339)
		disabledAt = &s
	}
	return AccountDTO{
		ID:            a.ID.String(),
		Kind:          string(a.Kind),
		Username:      a.Username,
		DisplayName:   a.DisplayName,
		Email:         a.Email,
		IsGlobalAdmin: a.IsGlobalAdmin,
		AgentOwnerID:  ownerID,
		Status:        string(a.Status),
		Locale:        string(a.Locale),
		Theme:         string(a.Theme),
		HasPassword:   a.HasPassword(),
		CreatedAt:     a.CreatedAt.UTC().Format(time.RFC3339),
		DisabledAt:    disabledAt,
	}
}

type OAuthProviderDTO struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
}

func toOAuthProviderDTOs(in []auth.OAuthProviderInfo) []OAuthProviderDTO {
	out := make([]OAuthProviderDTO, 0, len(in))
	for _, p := range in {
		out = append(out, OAuthProviderDTO{
			ID:          string(p.ID),
			DisplayName: p.DisplayName,
		})
	}
	return out
}

type OAuthIdentityDTO struct {
	ID            string  `json:"id"`
	Provider      string  `json:"provider"`
	ProviderEmail *string `json:"provider_email"`
	CreatedAt     string  `json:"created_at"`
}

func toOAuthIdentityDTO(o model.OAuthIdentity) OAuthIdentityDTO {
	return OAuthIdentityDTO{
		ID:            o.ID.String(),
		Provider:      string(o.Provider),
		ProviderEmail: o.ProviderEmail,
		CreatedAt:     o.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type InviteLinkDTO struct {
	ID            string  `json:"id"`
	Note          string  `json:"note"`
	Status        string  `json:"status"`
	CreatedBy     string  `json:"created_by"`
	CreatedByName string  `json:"created_by_name"`
	ExpiresAt     string  `json:"expires_at"`
	UsedBy        *string `json:"used_by"`
	UsedByName    *string `json:"used_by_name"`
	UsedAt        *string `json:"used_at"`
	RevokedAt     *string `json:"revoked_at"`
	CreatedAt     string  `json:"created_at"`
}

func toInviteLinkDTO(inv model.InviteLink, now time.Time) InviteLinkDTO {
	var usedBy, usedAt, revokedAt *string
	if inv.UsedBy != nil {
		s := inv.UsedBy.String()
		usedBy = &s
	}
	if inv.UsedAt != nil {
		s := inv.UsedAt.UTC().Format(time.RFC3339)
		usedAt = &s
	}
	if inv.RevokedAt != nil {
		s := inv.RevokedAt.UTC().Format(time.RFC3339)
		revokedAt = &s
	}
	return InviteLinkDTO{
		ID:            inv.ID.String(),
		Note:          inv.Note,
		Status:        string(inv.StatusAt(now)),
		CreatedBy:     inv.CreatedBy.String(),
		CreatedByName: inv.CreatedByName,
		ExpiresAt:     inv.ExpiresAt.UTC().Format(time.RFC3339),
		UsedBy:        usedBy,
		UsedByName:    inv.UsedByName,
		UsedAt:        usedAt,
		RevokedAt:     revokedAt,
		CreatedAt:     inv.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type APITokenDTO struct {
	ID          string  `json:"id"`
	AccountID   string  `json:"account_id"`
	Name        string  `json:"name"`
	TokenPrefix string  `json:"token_prefix"`
	ExpiresAt   *string `json:"expires_at"`
	LastUsedAt  *string `json:"last_used_at"`
	RevokedAt   *string `json:"revoked_at"`
	CreatedBy   string  `json:"created_by"`
	CreatedAt   string  `json:"created_at"`
}

func toAPITokenDTO(t model.APIToken) APITokenDTO {
	var exp, last, rev *string
	if t.ExpiresAt != nil {
		s := t.ExpiresAt.UTC().Format(time.RFC3339)
		exp = &s
	}
	if t.LastUsedAt != nil {
		s := t.LastUsedAt.UTC().Format(time.RFC3339)
		last = &s
	}
	if t.RevokedAt != nil {
		s := t.RevokedAt.UTC().Format(time.RFC3339)
		rev = &s
	}
	return APITokenDTO{
		ID:          t.ID.String(),
		AccountID:   t.AccountID.String(),
		Name:        t.Name,
		TokenPrefix: t.TokenPrefix,
		ExpiresAt:   exp,
		LastUsedAt:  last,
		RevokedAt:   rev,
		CreatedBy:   t.CreatedBy.String(),
		CreatedAt:   t.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type AgentDTO struct {
	ID               string   `json:"id"`
	Kind             string   `json:"kind"`
	Username         string   `json:"username"`
	DisplayName      string   `json:"display_name"`
	IsGlobalAdmin    bool     `json:"is_global_admin"`
	AgentOwnerID     string   `json:"agent_owner_id"`
	OwnerDisplayName string   `json:"owner_display_name"`
	Status           string   `json:"status"`
	Locale           string   `json:"locale"`
	Theme            string   `json:"theme"`
	CreatedAt        string   `json:"created_at"`
	DisabledAt       *string  `json:"disabled_at"`
	TeamIDs          []string `json:"team_ids"`
	ProjectIDs       []string `json:"project_ids"`
}

func toAgentDTO(r store.AgentRecord) AgentDTO {
	ownerID := ""
	if r.Account.AgentOwnerID != nil {
		ownerID = r.Account.AgentOwnerID.String()
	}
	var disabledAt *string
	if r.Account.DisabledAt != nil {
		s := r.Account.DisabledAt.UTC().Format(time.RFC3339)
		disabledAt = &s
	}
	tIDs := make([]string, 0, len(r.TeamIDs))
	for _, id := range r.TeamIDs {
		tIDs = append(tIDs, id.String())
	}
	pIDs := make([]string, 0, len(r.ProjectIDs))
	for _, id := range r.ProjectIDs {
		pIDs = append(pIDs, id.String())
	}
	return AgentDTO{
		ID:               r.Account.ID.String(),
		Kind:             string(r.Account.Kind),
		Username:         r.Account.Username,
		DisplayName:      r.Account.DisplayName,
		IsGlobalAdmin:    false,
		AgentOwnerID:     ownerID,
		OwnerDisplayName: r.OwnerDisplayName,
		Status:           string(r.Account.Status),
		Locale:           string(r.Account.Locale),
		Theme:            string(r.Account.Theme),
		CreatedAt:        r.Account.CreatedAt.UTC().Format(time.RFC3339),
		DisabledAt:       disabledAt,
		TeamIDs:          tIDs,
		ProjectIDs:       pIDs,
	}
}

type TeamDTO struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	Timezone         string  `json:"timezone"`
	AdminAccountID   string  `json:"admin_account_id"`
	AdminDisplayName string  `json:"admin_display_name"`
	MemberCount      int     `json:"member_count"`
	ProjectCount     int     `json:"project_count"`
	ArchivedAt       *string `json:"archived_at"`
	CreatedAt        string  `json:"created_at"`
}

func toTeamDTO(t model.Team) TeamDTO {
	var arch *string
	if t.ArchivedAt != nil {
		s := t.ArchivedAt.UTC().Format(time.RFC3339)
		arch = &s
	}
	return TeamDTO{
		ID:               t.ID.String(),
		Name:             t.Name,
		Timezone:         t.Timezone,
		AdminAccountID:   t.AdminAccountID.String(),
		AdminDisplayName: t.AdminDisplayName,
		MemberCount:      t.MemberCount,
		ProjectCount:     t.ProjectCount,
		ArchivedAt:       arch,
		CreatedAt:        t.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type TeamMemberDTO struct {
	AccountID    string  `json:"account_id"`
	Username     string  `json:"username"`
	DisplayName  string  `json:"display_name"`
	Kind         string  `json:"kind"`
	Status       string  `json:"status"`
	AgentOwnerID *string `json:"agent_owner_id"`
	IsTeamAdmin  bool    `json:"is_team_admin"`
	JoinedAt     string  `json:"joined_at"`
}

func toTeamMemberDTO(m model.TeamMember) TeamMemberDTO {
	var owner *string
	if m.AgentOwnerID != nil {
		s := m.AgentOwnerID.String()
		owner = &s
	}
	return TeamMemberDTO{
		AccountID:    m.AccountID.String(),
		Username:     m.Username,
		DisplayName:  m.DisplayName,
		Kind:         string(m.Kind),
		Status:       string(m.Status),
		AgentOwnerID: owner,
		IsTeamAdmin:  m.IsTeamAdmin,
		JoinedAt:     m.JoinedAt.UTC().Format(time.RFC3339),
	}
}

type ProjectDTO struct {
	ID               string  `json:"id"`
	TeamID           string  `json:"team_id"`
	TeamName         string  `json:"team_name"`
	Name             string  `json:"name"`
	Description      string  `json:"description"`
	AdminAccountID   string  `json:"admin_account_id"`
	AdminDisplayName string  `json:"admin_display_name"`
	MemberCount      int     `json:"member_count"`
	ArchivedAt       *string `json:"archived_at"`
	CreatedAt        string  `json:"created_at"`
}

func toProjectDTO(p model.Project) ProjectDTO {
	var arch *string
	if p.ArchivedAt != nil {
		s := p.ArchivedAt.UTC().Format(time.RFC3339)
		arch = &s
	}
	return ProjectDTO{
		ID:               p.ID.String(),
		TeamID:           p.TeamID.String(),
		TeamName:         p.TeamName,
		Name:             p.Name,
		Description:      p.Description,
		AdminAccountID:   p.AdminAccountID.String(),
		AdminDisplayName: p.AdminDisplayName,
		MemberCount:      p.MemberCount,
		ArchivedAt:       arch,
		CreatedAt:        p.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type ProjectMemberDTO struct {
	AccountID      string  `json:"account_id"`
	Username       string  `json:"username"`
	DisplayName    string  `json:"display_name"`
	Kind           string  `json:"kind"`
	Status         string  `json:"status"`
	AgentOwnerID   *string `json:"agent_owner_id"`
	IsProjectAdmin bool    `json:"is_project_admin"`
	JoinedAt       string  `json:"joined_at"`
}

func toProjectMemberDTO(m model.ProjectMember) ProjectMemberDTO {
	var owner *string
	if m.AgentOwnerID != nil {
		s := m.AgentOwnerID.String()
		owner = &s
	}
	return ProjectMemberDTO{
		AccountID:      m.AccountID.String(),
		Username:       m.Username,
		DisplayName:    m.DisplayName,
		Kind:           string(m.Kind),
		Status:         string(m.Status),
		AgentOwnerID:   owner,
		IsProjectAdmin: m.IsProjectAdmin,
		JoinedAt:       m.JoinedAt.UTC().Format(time.RFC3339),
	}
}

type AuditLogDTO struct {
	ID         string          `json:"id"`
	ActorID    *string         `json:"actor_id"`
	EventType  string          `json:"event_type"`
	TargetType string          `json:"target_type"`
	TargetID   string          `json:"target_id"`
	IPAddress  string          `json:"ip_address"`
	UserAgent  string          `json:"user_agent"`
	DetailJSON json.RawMessage `json:"detail_json"`
	CreatedAt  string          `json:"created_at"`
}

func toAuditLogDTO(l model.SecurityAuditLog) AuditLogDTO {
	var actorID *string
	if l.ActorID != nil {
		s := l.ActorID.String()
		actorID = &s
	}
	detail := l.DetailJSON
	if len(detail) == 0 {
		detail = json.RawMessage(`{}`)
	}
	return AuditLogDTO{
		ID:         l.ID.String(),
		ActorID:    actorID,
		EventType:  l.EventType,
		TargetType: l.TargetType,
		TargetID:   l.TargetID,
		IPAddress:  l.IPAddress,
		UserAgent:  l.UserAgent,
		DetailJSON: detail,
		CreatedAt:  l.CreatedAt.UTC().Format(time.RFC3339),
	}
}
