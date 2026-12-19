package memstore

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/store"
)

// MemStore is a thread-safe in-memory store.Store implementation for unit and HTTP integration tests.
type MemStore struct {
	mu             sync.RWMutex
	settings       model.InstanceSettings
	accounts       map[uuid.UUID]model.Account
	oauthIdents    map[uuid.UUID]model.OAuthIdentity
	invites        map[uuid.UUID]model.InviteLink
	sessions       map[uuid.UUID]model.WebSession
	tokens         map[uuid.UUID]model.APIToken
	teams          map[uuid.UUID]model.Team
	teamMembers    map[uuid.UUID]map[uuid.UUID]time.Time // teamID -> accountID -> joinedAt
	projects       map[uuid.UUID]model.Project
	projectMembers map[uuid.UUID]map[uuid.UUID]time.Time // projectID -> accountID -> joinedAt
	auditLogs      []model.SecurityAuditLog

	// M2 task tables
	tasks          map[uuid.UUID]model.Task
	taskMembers    map[uuid.UUID][]store.TaskMemberRow     // taskID -> rows
	checklists     map[uuid.UUID][]model.TaskChecklistItem // taskID -> items
	pauseIntervals map[uuid.UUID][]model.TaskPauseInterval // taskID -> intervals
	messages       map[uuid.UUID][]model.SessionMessage    // taskID -> ordered messages
	inboxItems     map[uuid.UUID][]model.InboxItem         // taskID -> inbox items

	// M4 webhook tables
	webhooks          map[uuid.UUID]model.Webhook
	webhookDeliveries map[uuid.UUID][]model.WebhookDelivery // webhookID -> deliveries
}

// New constructs an initialized empty MemStore.
func New() *MemStore {
	return &MemStore{
		settings: model.InstanceSettings{
			ID:              1,
			DefaultTimezone: "Asia/Shanghai",
			BackupFormatVer: 1,
		},
		accounts:          make(map[uuid.UUID]model.Account),
		oauthIdents:       make(map[uuid.UUID]model.OAuthIdentity),
		invites:           make(map[uuid.UUID]model.InviteLink),
		sessions:          make(map[uuid.UUID]model.WebSession),
		tokens:            make(map[uuid.UUID]model.APIToken),
		teams:             make(map[uuid.UUID]model.Team),
		teamMembers:       make(map[uuid.UUID]map[uuid.UUID]time.Time),
		projects:          make(map[uuid.UUID]model.Project),
		projectMembers:    make(map[uuid.UUID]map[uuid.UUID]time.Time),
		tasks:             make(map[uuid.UUID]model.Task),
		taskMembers:       make(map[uuid.UUID][]store.TaskMemberRow),
		checklists:        make(map[uuid.UUID][]model.TaskChecklistItem),
		pauseIntervals:    make(map[uuid.UUID][]model.TaskPauseInterval),
		messages:          make(map[uuid.UUID][]model.SessionMessage),
		inboxItems:        make(map[uuid.UUID][]model.InboxItem),
		webhooks:          make(map[uuid.UUID]model.Webhook),
		webhookDeliveries: make(map[uuid.UUID][]model.WebhookDelivery),
	}
}

func (m *MemStore) Ping(context.Context) error { return nil }

func (m *MemStore) GetInstanceSettings(context.Context) (model.InstanceSettings, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings, nil
}

func (m *MemStore) checkAccountUniqueLocked(a model.Account) error {
	for _, existing := range m.accounts {
		if strings.EqualFold(existing.Username, a.Username) {
			return store.ErrConflict
		}
		if a.Email != nil && existing.Email != nil && strings.EqualFold(*existing.Email, *a.Email) {
			return store.ErrConflict
		}
	}
	return nil
}

func (m *MemStore) InitializeInstance(_ context.Context, admin model.Account, defaultTZ string, initializedAt time.Time) (model.Account, model.InstanceSettings, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.settings.InitializedAt != nil {
		return model.Account{}, model.InstanceSettings{}, store.ErrAlreadyInitialized
	}
	if err := m.checkAccountUniqueLocked(admin); err != nil {
		return model.Account{}, model.InstanceSettings{}, err
	}
	m.accounts[admin.ID] = admin
	t := initializedAt
	m.settings.InitializedAt = &t
	m.settings.DefaultTimezone = defaultTZ
	return admin, m.settings, nil
}

func (m *MemStore) GetAccountByID(_ context.Context, id uuid.UUID) (model.Account, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.accounts[id]
	if !ok {
		return model.Account{}, store.ErrNotFound
	}
	return a, nil
}

func (m *MemStore) GetAccountByIdentifier(_ context.Context, identifier string) (model.Account, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, a := range m.accounts {
		if strings.EqualFold(a.Username, identifier) {
			return a, nil
		}
		if a.Email != nil && strings.EqualFold(*a.Email, identifier) {
			return a, nil
		}
	}
	return model.Account{}, store.ErrNotFound
}

func (m *MemStore) ListAccounts(_ context.Context, filter store.AccountFilter) ([]model.Account, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var allowSet map[uuid.UUID]bool
	if filter.RestrictID {
		allowSet = make(map[uuid.UUID]bool, len(filter.OnlyIDs))
		for _, id := range filter.OnlyIDs {
			allowSet[id] = true
		}
	}
	q := strings.ToLower(strings.TrimSpace(filter.Query))
	out := make([]model.Account, 0)
	for _, a := range m.accounts {
		if filter.RestrictID && !allowSet[a.ID] {
			continue
		}
		if filter.Kind != nil && a.Kind != *filter.Kind {
			continue
		}
		if filter.Status != nil && a.Status != *filter.Status {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(a.Username), q) && !strings.Contains(strings.ToLower(a.DisplayName), q) {
			continue
		}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (m *MemStore) UpdateAccountProfile(_ context.Context, id uuid.UUID, displayName *string, locale *model.Locale, theme *model.Theme) (model.Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accounts[id]
	if !ok {
		return model.Account{}, store.ErrNotFound
	}
	if displayName != nil {
		a.DisplayName = *displayName
	}
	if locale != nil {
		a.Locale = *locale
	}
	if theme != nil {
		a.Theme = *theme
	}
	m.accounts[id] = a
	return a, nil
}

func (m *MemStore) UpdateAccountPassword(_ context.Context, id uuid.UUID, passwordHash string, keepSessionID *uuid.UUID, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accounts[id]
	if !ok {
		return store.ErrNotFound
	}
	h := passwordHash
	a.PasswordHash = &h
	m.accounts[id] = a
	for sid, sess := range m.sessions {
		if sess.AccountID == id && sess.RevokedAt == nil {
			if keepSessionID != nil && sid == *keepSessionID {
				continue
			}
			t := now
			sess.RevokedAt = &t
			m.sessions[sid] = sess
		}
	}
	return nil
}

func (m *MemStore) SetAccountStatus(_ context.Context, id uuid.UUID, status model.AccountStatus, now time.Time) (model.Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.accounts[id]
	if !ok {
		return model.Account{}, store.ErrNotFound
	}
	a.Status = status
	if status == model.AccountStatusDisabled {
		t := now
		a.DisabledAt = &t
		for sid, sess := range m.sessions {
			if sess.AccountID == id && sess.RevokedAt == nil {
				sess.RevokedAt = &t
				m.sessions[sid] = sess
			}
		}
		for tid, tok := range m.tokens {
			if tok.AccountID == id && tok.RevokedAt == nil {
				tok.RevokedAt = &t
				m.tokens[tid] = tok
			}
		}
		m.offboardAccountFromProjectsLocked(id, nil, now)
	} else {
		a.DisabledAt = nil
	}
	m.accounts[id] = a
	return a, nil
}

func (m *MemStore) AccountHoldsActiveAdminRole(_ context.Context, accountID uuid.UUID) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, t := range m.teams {
		if t.AdminAccountID == accountID && t.ArchivedAt == nil {
			return true, nil
		}
	}
	for _, p := range m.projects {
		if p.AdminAccountID == accountID && p.ArchivedAt == nil {
			return true, nil
		}
	}
	return false, nil
}

func (m *MemStore) ListAdminScope(_ context.Context, accountID uuid.UUID) ([]uuid.UUID, []uuid.UUID, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	teamIDs := make([]uuid.UUID, 0)
	for _, t := range m.teams {
		if t.AdminAccountID == accountID && t.ArchivedAt == nil {
			teamIDs = append(teamIDs, t.ID)
		}
	}
	projIDs := make([]uuid.UUID, 0)
	for _, p := range m.projects {
		if p.AdminAccountID == accountID && p.ArchivedAt == nil {
			projIDs = append(projIDs, p.ID)
		}
	}
	return teamIDs, projIDs, nil
}

func (m *MemStore) ListVisibleAccountIDsForMember(_ context.Context, accountID uuid.UUID) ([]uuid.UUID, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	seen := map[uuid.UUID]bool{accountID: true}
	for _, a := range m.accounts {
		if a.AgentOwnerID != nil && *a.AgentOwnerID == accountID {
			seen[a.ID] = true
		}
	}
	for _, members := range m.teamMembers {
		if _, ok := members[accountID]; ok {
			for mid := range members {
				seen[mid] = true
			}
		}
	}
	out := make([]uuid.UUID, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	return out, nil
}

func (m *MemStore) IsAnyTeamAdmin(_ context.Context, accountID uuid.UUID) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, t := range m.teams {
		if t.AdminAccountID == accountID && t.ArchivedAt == nil {
			return true, nil
		}
	}
	return false, nil
}

func (m *MemStore) CreateWebSession(_ context.Context, sess model.WebSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sessions[sess.ID] = sess
	return nil
}

func (m *MemStore) GetActiveWebSessionByHash(_ context.Context, tokenHash string, now time.Time) (model.WebSession, model.Account, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, s := range m.sessions {
		if s.TokenHash == tokenHash && s.RevokedAt == nil && s.ExpiresAt.After(now) {
			acc, ok := m.accounts[s.AccountID]
			if ok && acc.Status == model.AccountStatusActive {
				return s, acc, nil
			}
		}
	}
	return model.WebSession{}, model.Account{}, store.ErrNotFound
}

func (m *MemStore) RevokeWebSession(_ context.Context, sessionID uuid.UUID, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[sessionID]; ok && s.RevokedAt == nil {
		t := now
		s.RevokedAt = &t
		m.sessions[sessionID] = s
	}
	return nil
}

func (m *MemStore) RevokeAllWebSessionsForAccount(_ context.Context, accountID uuid.UUID, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := now
	for sid, s := range m.sessions {
		if s.AccountID == accountID && s.RevokedAt == nil {
			s.RevokedAt = &t
			m.sessions[sid] = s
		}
	}
	return nil
}

func (m *MemStore) CreateAPIToken(_ context.Context, tok model.APIToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.tokens {
		if existing.TokenHash == tok.TokenHash {
			return store.ErrConflict
		}
	}
	m.tokens[tok.ID] = tok
	return nil
}

func (m *MemStore) GetActiveAPITokenByHash(_ context.Context, tokenHash string, now time.Time) (model.APIToken, model.Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for tid, tok := range m.tokens {
		if tok.TokenHash == tokenHash && tok.RevokedAt == nil && (tok.ExpiresAt == nil || tok.ExpiresAt.After(now)) {
			acc, ok := m.accounts[tok.AccountID]
			if ok && acc.Status == model.AccountStatusActive {
				t := now
				tok.LastUsedAt = &t
				m.tokens[tid] = tok
				return tok, acc, nil
			}
		}
	}
	return model.APIToken{}, model.Account{}, store.ErrNotFound
}

func (m *MemStore) ListAPITokensByAccount(_ context.Context, accountID uuid.UUID) ([]model.APIToken, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.APIToken, 0)
	for _, tok := range m.tokens {
		if tok.AccountID == accountID {
			out = append(out, tok)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *MemStore) RevokeAPIToken(_ context.Context, tokenID, accountID uuid.UUID, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	tok, ok := m.tokens[tokenID]
	if !ok || tok.AccountID != accountID || tok.RevokedAt != nil {
		return store.ErrNotFound
	}
	t := now
	tok.RevokedAt = &t
	m.tokens[tokenID] = tok
	return nil
}

func (m *MemStore) GetOAuthIdentityByProviderSubject(_ context.Context, provider model.OAuthProvider, subject string) (model.OAuthIdentity, model.Account, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, ident := range m.oauthIdents {
		if ident.Provider == provider && ident.Subject == subject {
			acc, ok := m.accounts[ident.AccountID]
			if !ok {
				return model.OAuthIdentity{}, model.Account{}, store.ErrNotFound
			}
			return ident, acc, nil
		}
	}
	return model.OAuthIdentity{}, model.Account{}, store.ErrNotFound
}

func (m *MemStore) ListOAuthIdentitiesByAccount(_ context.Context, accountID uuid.UUID) ([]model.OAuthIdentity, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.OAuthIdentity, 0)
	for _, ident := range m.oauthIdents {
		if ident.AccountID == accountID {
			out = append(out, ident)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (m *MemStore) CreateOAuthIdentity(_ context.Context, ident model.OAuthIdentity) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, existing := range m.oauthIdents {
		if existing.Provider == ident.Provider && existing.Subject == ident.Subject {
			return store.ErrConflict
		}
	}
	m.oauthIdents[ident.ID] = ident
	return nil
}

func (m *MemStore) DeleteOAuthIdentity(_ context.Context, id, accountID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ident, ok := m.oauthIdents[id]
	if !ok || ident.AccountID != accountID {
		return store.ErrNotFound
	}
	delete(m.oauthIdents, id)
	return nil
}

func (m *MemStore) CreateInviteLink(_ context.Context, inv model.InviteLink) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if creator, ok := m.accounts[inv.CreatedBy]; ok {
		inv.CreatedByName = creator.DisplayName
	}
	m.invites[inv.ID] = inv
	return nil
}

func (m *MemStore) ListInviteLinks(_ context.Context) ([]model.InviteLink, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.InviteLink, 0, len(m.invites))
	for _, inv := range m.invites {
		if c, ok := m.accounts[inv.CreatedBy]; ok {
			inv.CreatedByName = c.DisplayName
		}
		if inv.UsedBy != nil {
			if u, ok := m.accounts[*inv.UsedBy]; ok {
				name := u.DisplayName
				inv.UsedByName = &name
			}
		}
		out = append(out, inv)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (m *MemStore) GetInviteLinkByHash(_ context.Context, tokenHash string) (model.InviteLink, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, inv := range m.invites {
		if inv.TokenHash == tokenHash {
			return inv, nil
		}
	}
	return model.InviteLink{}, store.ErrNotFound
}

func (m *MemStore) RevokeInviteLink(_ context.Context, id uuid.UUID, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	inv, ok := m.invites[id]
	if !ok || inv.RevokedAt != nil || inv.UsedAt != nil {
		return store.ErrNotFound
	}
	t := now
	inv.RevokedAt = &t
	m.invites[id] = inv
	return nil
}

func (m *MemStore) ConsumeInviteAndCreateAccount(_ context.Context, tokenHash string, acc model.Account, oauthIdent *model.OAuthIdentity, now time.Time) (model.Account, model.InviteLink, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var targetID uuid.UUID
	var found bool
	var inv model.InviteLink
	for id, i := range m.invites {
		if i.TokenHash == tokenHash {
			targetID = id
			inv = i
			found = true
			break
		}
	}
	if !found {
		return model.Account{}, model.InviteLink{}, store.ErrNotFound
	}
	if inv.RevokedAt != nil {
		return model.Account{}, model.InviteLink{}, store.ErrInviteRevoked
	}
	if inv.UsedAt != nil {
		return model.Account{}, model.InviteLink{}, store.ErrInviteUsed
	}
	if !now.Before(inv.ExpiresAt) {
		return model.Account{}, model.InviteLink{}, store.ErrInviteExpired
	}
	if err := m.checkAccountUniqueLocked(acc); err != nil {
		return model.Account{}, model.InviteLink{}, err
	}
	if oauthIdent != nil {
		for _, existing := range m.oauthIdents {
			if existing.Provider == oauthIdent.Provider && existing.Subject == oauthIdent.Subject {
				return model.Account{}, model.InviteLink{}, store.ErrConflict
			}
		}
	}

	m.accounts[acc.ID] = acc
	if oauthIdent != nil {
		oi := *oauthIdent
		oi.AccountID = acc.ID
		m.oauthIdents[oi.ID] = oi
	}
	t := now
	uid := acc.ID
	inv.UsedBy = &uid
	inv.UsedAt = &t
	m.invites[targetID] = inv
	return acc, inv, nil
}

func (m *MemStore) buildAgentRecordLocked(a model.Account) store.AgentRecord {
	rec := store.AgentRecord{
		Account:    a,
		TeamIDs:    make([]uuid.UUID, 0),
		ProjectIDs: make([]uuid.UUID, 0),
	}
	if a.AgentOwnerID != nil {
		if o, ok := m.accounts[*a.AgentOwnerID]; ok {
			rec.OwnerDisplayName = o.DisplayName
		}
	}
	for tid, members := range m.teamMembers {
		if _, ok := members[a.ID]; ok {
			rec.TeamIDs = append(rec.TeamIDs, tid)
		}
	}
	for pid, members := range m.projectMembers {
		if _, ok := members[a.ID]; ok {
			rec.ProjectIDs = append(rec.ProjectIDs, pid)
		}
	}
	return rec
}

func (m *MemStore) CreateAgent(_ context.Context, agent model.Account, teamIDs []uuid.UUID, projectIDs []uuid.UUID) (store.AgentRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.checkAccountUniqueLocked(agent); err != nil {
		return store.AgentRecord{}, err
	}
	m.accounts[agent.ID] = agent
	for _, tid := range teamIDs {
		if m.teamMembers[tid] == nil {
			m.teamMembers[tid] = make(map[uuid.UUID]time.Time)
		}
		m.teamMembers[tid][agent.ID] = agent.CreatedAt
	}
	for _, pid := range projectIDs {
		if m.projectMembers[pid] == nil {
			m.projectMembers[pid] = make(map[uuid.UUID]time.Time)
		}
		m.projectMembers[pid][agent.ID] = agent.CreatedAt
	}
	return m.buildAgentRecordLocked(agent), nil
}

func (m *MemStore) GetAgentRecord(_ context.Context, agentID uuid.UUID) (store.AgentRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.accounts[agentID]
	if !ok || a.Kind != model.AccountKindAgent {
		return store.AgentRecord{}, store.ErrNotFound
	}
	return m.buildAgentRecordLocked(a), nil
}

func (m *MemStore) ListAgents(_ context.Context, ownerFilter *uuid.UUID, viewerID uuid.UUID, isGlobalAdmin bool) ([]store.AgentRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]store.AgentRecord, 0)
	for _, a := range m.accounts {
		if a.Kind != model.AccountKindAgent {
			continue
		}
		if ownerFilter != nil {
			if a.AgentOwnerID == nil || *a.AgentOwnerID != *ownerFilter {
				continue
			}
		} else if !isGlobalAdmin {
			owned := a.AgentOwnerID != nil && *a.AgentOwnerID == viewerID
			sharedTeam := false
			for _, members := range m.teamMembers {
				if _, ok1 := members[viewerID]; ok1 {
					if _, ok2 := members[a.ID]; ok2 {
						sharedTeam = true
						break
					}
				}
			}
			if !owned && !sharedTeam {
				continue
			}
		}
		out = append(out, m.buildAgentRecordLocked(a))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Account.CreatedAt.After(out[j].Account.CreatedAt) })
	return out, nil
}

func (m *MemStore) DisableAgentGlobally(ctx context.Context, agentID uuid.UUID, now time.Time) (store.AgentRecord, error) {
	if _, err := m.SetAccountStatus(ctx, agentID, model.AccountStatusDisabled, now); err != nil {
		return store.AgentRecord{}, err
	}
	return m.GetAgentRecord(ctx, agentID)
}

func (m *MemStore) EnableAgentGlobally(ctx context.Context, agentID uuid.UUID) (store.AgentRecord, error) {
	if _, err := m.SetAccountStatus(ctx, agentID, model.AccountStatusActive, time.Now().UTC()); err != nil {
		return store.AgentRecord{}, err
	}
	return m.GetAgentRecord(ctx, agentID)
}

func (m *MemStore) enrichTeamLocked(t model.Team) model.Team {
	if a, ok := m.accounts[t.AdminAccountID]; ok {
		t.AdminDisplayName = a.DisplayName
	}
	t.MemberCount = len(m.teamMembers[t.ID])
	pc := 0
	for _, p := range m.projects {
		if p.TeamID == t.ID && p.ArchivedAt == nil {
			pc++
		}
	}
	t.ProjectCount = pc
	return t
}

func (m *MemStore) CreateTeam(_ context.Context, team model.Team) (model.Team, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.teams[team.ID] = team
	m.teamMembers[team.ID] = map[uuid.UUID]time.Time{team.AdminAccountID: team.CreatedAt}
	return m.enrichTeamLocked(team), nil
}

func (m *MemStore) GetTeam(_ context.Context, teamID uuid.UUID) (model.Team, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t, ok := m.teams[teamID]
	if !ok {
		return model.Team{}, store.ErrNotFound
	}
	return m.enrichTeamLocked(t), nil
}

func (m *MemStore) ListTeamsForAccount(_ context.Context, accountID uuid.UUID, isGlobalAdmin bool) ([]model.Team, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.Team, 0)
	for _, t := range m.teams {
		if isGlobalAdmin || t.AdminAccountID == accountID {
			out = append(out, m.enrichTeamLocked(t))
			continue
		}
		if _, ok := m.teamMembers[t.ID][accountID]; ok {
			out = append(out, m.enrichTeamLocked(t))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (m *MemStore) UpdateTeam(_ context.Context, teamID uuid.UUID, name *string, timezone *string, adminAccountID *uuid.UUID) (model.Team, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.teams[teamID]
	if !ok {
		return model.Team{}, store.ErrNotFound
	}
	if name != nil {
		t.Name = *name
	}
	if timezone != nil {
		t.Timezone = *timezone
	}
	if adminAccountID != nil {
		t.AdminAccountID = *adminAccountID
		if m.teamMembers[teamID] == nil {
			m.teamMembers[teamID] = make(map[uuid.UUID]time.Time)
		}
		if _, exists := m.teamMembers[teamID][*adminAccountID]; !exists {
			m.teamMembers[teamID][*adminAccountID] = time.Now().UTC()
		}
	}
	m.teams[teamID] = t
	return m.enrichTeamLocked(t), nil
}

func (m *MemStore) IsTeamMember(_ context.Context, teamID, accountID uuid.UUID) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.teamMembers[teamID][accountID]
	return ok, nil
}

func (m *MemStore) IsProjectAdminInTeam(_ context.Context, teamID, accountID uuid.UUID) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, p := range m.projects {
		if p.TeamID == teamID && p.AdminAccountID == accountID && p.ArchivedAt == nil {
			return true, nil
		}
	}
	return false, nil
}

func (m *MemStore) ListTeamMembers(_ context.Context, teamID uuid.UUID) ([]model.TeamMember, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	t, ok := m.teams[teamID]
	if !ok {
		return nil, store.ErrNotFound
	}
	out := make([]model.TeamMember, 0)
	for aid, joinedAt := range m.teamMembers[teamID] {
		a, ok := m.accounts[aid]
		if !ok {
			continue
		}
		out = append(out, model.TeamMember{
			TeamID:       teamID,
			AccountID:    aid,
			Username:     a.Username,
			DisplayName:  a.DisplayName,
			Kind:         a.Kind,
			Status:       a.Status,
			AgentOwnerID: a.AgentOwnerID,
			IsTeamAdmin:  t.AdminAccountID == aid,
			JoinedAt:     joinedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsTeamAdmin != out[j].IsTeamAdmin {
			return out[i].IsTeamAdmin
		}
		return out[i].JoinedAt.Before(out[j].JoinedAt)
	})
	return out, nil
}

func (m *MemStore) AddTeamMember(_ context.Context, teamID, accountID uuid.UUID, now time.Time) (model.TeamMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.teams[teamID]
	if !ok {
		return model.TeamMember{}, store.ErrNotFound
	}
	a, ok := m.accounts[accountID]
	if !ok {
		return model.TeamMember{}, store.ErrNotFound
	}
	if m.teamMembers[teamID] == nil {
		m.teamMembers[teamID] = make(map[uuid.UUID]time.Time)
	}
	if _, exists := m.teamMembers[teamID][accountID]; exists {
		return model.TeamMember{}, store.ErrConflict
	}
	m.teamMembers[teamID][accountID] = now
	return model.TeamMember{
		TeamID:       teamID,
		AccountID:    accountID,
		Username:     a.Username,
		DisplayName:  a.DisplayName,
		Kind:         a.Kind,
		Status:       a.Status,
		AgentOwnerID: a.AgentOwnerID,
		IsTeamAdmin:  t.AdminAccountID == accountID,
		JoinedAt:     now,
	}, nil
}

func (m *MemStore) RemoveTeamMember(_ context.Context, teamID, accountID uuid.UUID, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.teamMembers[teamID][accountID]; !exists {
		return store.ErrNotFound
	}
	projSet := make(map[uuid.UUID]bool)
	for pid, p := range m.projects {
		if p.TeamID == teamID {
			projSet[pid] = true
			delete(m.projectMembers[pid], accountID)
		}
	}
	m.offboardAccountFromProjectsLocked(accountID, projSet, now)
	delete(m.teamMembers[teamID], accountID)
	return nil
}

func (m *MemStore) enrichProjectLocked(p model.Project) model.Project {
	if t, ok := m.teams[p.TeamID]; ok {
		p.TeamName = t.Name
	}
	if a, ok := m.accounts[p.AdminAccountID]; ok {
		p.AdminDisplayName = a.DisplayName
	}
	p.MemberCount = len(m.projectMembers[p.ID])
	return p
}

func (m *MemStore) CreateProject(_ context.Context, proj model.Project) (model.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.teams[proj.TeamID]; !ok {
		return model.Project{}, store.ErrNotFound
	}
	m.projects[proj.ID] = proj
	m.projectMembers[proj.ID] = map[uuid.UUID]time.Time{proj.AdminAccountID: proj.CreatedAt}
	return m.enrichProjectLocked(proj), nil
}

func (m *MemStore) GetProject(_ context.Context, projectID uuid.UUID) (model.Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.projects[projectID]
	if !ok {
		return model.Project{}, store.ErrNotFound
	}
	return m.enrichProjectLocked(p), nil
}

func (m *MemStore) ListProjectsByTeam(_ context.Context, teamID uuid.UUID, accountID uuid.UUID, isGlobalOrTeamAdmin bool) ([]model.Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.Project, 0)
	for _, p := range m.projects {
		if p.TeamID != teamID {
			continue
		}
		if isGlobalOrTeamAdmin || p.AdminAccountID == accountID {
			out = append(out, m.enrichProjectLocked(p))
			continue
		}
		if _, ok := m.projectMembers[p.ID][accountID]; ok {
			out = append(out, m.enrichProjectLocked(p))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (m *MemStore) ListAccessibleProjects(_ context.Context, accountID uuid.UUID, isGlobalAdmin bool, teamIDFilter *uuid.UUID) ([]model.Project, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.Project, 0)
	for _, p := range m.projects {
		if teamIDFilter != nil && p.TeamID != *teamIDFilter {
			continue
		}
		t := m.teams[p.TeamID]
		if isGlobalAdmin || t.AdminAccountID == accountID || p.AdminAccountID == accountID {
			out = append(out, m.enrichProjectLocked(p))
			continue
		}
		if _, ok := m.projectMembers[p.ID][accountID]; ok {
			out = append(out, m.enrichProjectLocked(p))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (m *MemStore) UpdateProject(_ context.Context, projectID uuid.UUID, name *string, description *string, adminAccountID *uuid.UUID) (model.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.projects[projectID]
	if !ok {
		return model.Project{}, store.ErrNotFound
	}
	if name != nil {
		p.Name = *name
	}
	if description != nil {
		p.Description = *description
	}
	if adminAccountID != nil {
		p.AdminAccountID = *adminAccountID
		if m.projectMembers[projectID] == nil {
			m.projectMembers[projectID] = make(map[uuid.UUID]time.Time)
		}
		if _, exists := m.projectMembers[projectID][*adminAccountID]; !exists {
			m.projectMembers[projectID][*adminAccountID] = time.Now().UTC()
		}
	}
	m.projects[projectID] = p
	return m.enrichProjectLocked(p), nil
}

func (m *MemStore) IsProjectMember(_ context.Context, projectID, accountID uuid.UUID) (bool, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.projectMembers[projectID][accountID]
	return ok, nil
}

func (m *MemStore) ListProjectMembers(_ context.Context, projectID uuid.UUID) ([]model.ProjectMember, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.projects[projectID]
	if !ok {
		return nil, store.ErrNotFound
	}
	out := make([]model.ProjectMember, 0)
	for aid, joinedAt := range m.projectMembers[projectID] {
		a, ok := m.accounts[aid]
		if !ok {
			continue
		}
		out = append(out, model.ProjectMember{
			ProjectID:      projectID,
			AccountID:      aid,
			Username:       a.Username,
			DisplayName:    a.DisplayName,
			Kind:           a.Kind,
			Status:         a.Status,
			AgentOwnerID:   a.AgentOwnerID,
			IsProjectAdmin: p.AdminAccountID == aid,
			JoinedAt:       joinedAt,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsProjectAdmin != out[j].IsProjectAdmin {
			return out[i].IsProjectAdmin
		}
		return out[i].JoinedAt.Before(out[j].JoinedAt)
	})
	return out, nil
}

func (m *MemStore) AddProjectMember(_ context.Context, projectID, accountID uuid.UUID, now time.Time) (model.ProjectMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.projects[projectID]
	if !ok {
		return model.ProjectMember{}, store.ErrNotFound
	}
	a, ok := m.accounts[accountID]
	if !ok {
		return model.ProjectMember{}, store.ErrNotFound
	}
	if m.projectMembers[projectID] == nil {
		m.projectMembers[projectID] = make(map[uuid.UUID]time.Time)
	}
	if _, exists := m.projectMembers[projectID][accountID]; exists {
		return model.ProjectMember{}, store.ErrConflict
	}
	m.projectMembers[projectID][accountID] = now
	return model.ProjectMember{
		ProjectID:      projectID,
		AccountID:      accountID,
		Username:       a.Username,
		DisplayName:    a.DisplayName,
		Kind:           a.Kind,
		Status:         a.Status,
		AgentOwnerID:   a.AgentOwnerID,
		IsProjectAdmin: p.AdminAccountID == accountID,
		JoinedAt:       now,
	}, nil
}

func (m *MemStore) RemoveProjectMember(_ context.Context, projectID, accountID uuid.UUID, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.projectMembers[projectID][accountID]; !exists {
		return store.ErrNotFound
	}
	m.offboardAccountFromProjectsLocked(accountID, map[uuid.UUID]bool{projectID: true}, now)
	delete(m.projectMembers[projectID], accountID)
	return nil
}

func (m *MemStore) WriteAuditLog(_ context.Context, entry model.SecurityAuditLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.auditLogs = append(m.auditLogs, entry)
	return nil
}

func (m *MemStore) ListAuditLogs(_ context.Context, limit, offset int) ([]model.SecurityAuditLog, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	// Newest first
	n := len(m.auditLogs)
	out := make([]model.SecurityAuditLog, 0)
	for i := n - 1 - offset; i >= 0 && len(out) < limit; i-- {
		out = append(out, m.auditLogs[i])
	}
	return out, nil
}
