package memstore

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/backup"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/store"
)

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := t.UTC()
	return &v
}

func cloneStrPtr(s *string) *string {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}

func cloneUUIDPtr(id *uuid.UUID) *uuid.UUID {
	if id == nil {
		return nil
	}
	v := *id
	return &v
}

func cloneDatePtr(d *model.Date) *model.Date {
	if d == nil {
		return nil
	}
	v := *d
	return &v
}

func cloneStatusPtr(s *model.TaskStatus) *model.TaskStatus {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}

func cloneAnyMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (m *MemStore) GetBackupSummary(_ context.Context) (backup.Counts, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	msgCount := 0
	for _, list := range m.messages {
		msgCount += len(list)
	}
	inboxCount := 0
	for _, list := range m.inboxItems {
		inboxCount += len(list)
	}
	return backup.Counts{
		Accounts:        len(m.accounts),
		Teams:           len(m.teams),
		Projects:        len(m.projects),
		Tasks:           len(m.tasks),
		SessionMessages: msgCount,
		InboxItems:      inboxCount,
		Webhooks:        len(m.webhooks),
	}, nil
}

func (m *MemStore) ExportSnapshot(_ context.Context) (backup.Data, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	d := backup.Data{
		InstanceSettings: backup.InstanceSettingsRecord{
			InitializedAt:   cloneTimePtr(m.settings.InitializedAt),
			DefaultTimezone: m.settings.DefaultTimezone,
			BackupFormatVer: m.settings.BackupFormatVer,
		},
	}

	for _, a := range m.accounts {
		d.Accounts = append(d.Accounts, backup.AccountRecord{
			ID:            a.ID,
			Kind:          a.Kind,
			Username:      a.Username,
			DisplayName:   a.DisplayName,
			Email:         cloneStrPtr(a.Email),
			PasswordHash:  cloneStrPtr(a.PasswordHash),
			IsGlobalAdmin: a.IsGlobalAdmin,
			AgentOwnerID:  cloneUUIDPtr(a.AgentOwnerID),
			Status:        a.Status,
			Locale:        a.Locale,
			Theme:         a.Theme,
			CreatedAt:     a.CreatedAt.UTC(),
			DisabledAt:    cloneTimePtr(a.DisabledAt),
		})
	}
	for _, o := range m.oauthIdents {
		d.OAuthIdentities = append(d.OAuthIdentities, backup.OAuthIdentityRecord{
			ID:            o.ID,
			AccountID:     o.AccountID,
			Provider:      o.Provider,
			Subject:       o.Subject,
			ProviderEmail: cloneStrPtr(o.ProviderEmail),
			CreatedAt:     o.CreatedAt.UTC(),
		})
	}
	for _, inv := range m.invites {
		d.InviteLinks = append(d.InviteLinks, backup.InviteLinkRecord{
			ID:        inv.ID,
			TokenHash: inv.TokenHash,
			CreatedBy: inv.CreatedBy,
			Note:      inv.Note,
			ExpiresAt: inv.ExpiresAt.UTC(),
			UsedBy:    cloneUUIDPtr(inv.UsedBy),
			UsedAt:    cloneTimePtr(inv.UsedAt),
			RevokedAt: cloneTimePtr(inv.RevokedAt),
			CreatedAt: inv.CreatedAt.UTC(),
		})
	}
	for _, tok := range m.tokens {
		d.APITokens = append(d.APITokens, backup.APITokenRecord{
			ID:          tok.ID,
			AccountID:   tok.AccountID,
			Name:        tok.Name,
			TokenPrefix: tok.TokenPrefix,
			TokenHash:   tok.TokenHash,
			ExpiresAt:   cloneTimePtr(tok.ExpiresAt),
			LastUsedAt:  cloneTimePtr(tok.LastUsedAt),
			RevokedAt:   cloneTimePtr(tok.RevokedAt),
			CreatedBy:   tok.CreatedBy,
			CreatedAt:   tok.CreatedAt.UTC(),
		})
	}
	for _, t := range m.teams {
		d.Teams = append(d.Teams, backup.TeamRecord{
			ID:             t.ID,
			Name:           t.Name,
			Timezone:       t.Timezone,
			AdminAccountID: t.AdminAccountID,
			ArchivedAt:     cloneTimePtr(t.ArchivedAt),
			CreatedAt:      t.CreatedAt.UTC(),
		})
	}
	for tid, members := range m.teamMembers {
		for aid, joinedAt := range members {
			d.TeamMembers = append(d.TeamMembers, backup.TeamMemberRecord{
				TeamID:    tid,
				AccountID: aid,
				JoinedAt:  joinedAt.UTC(),
			})
		}
	}
	for _, p := range m.projects {
		d.Projects = append(d.Projects, backup.ProjectRecord{
			ID:             p.ID,
			TeamID:         p.TeamID,
			Name:           p.Name,
			Description:    p.Description,
			AdminAccountID: p.AdminAccountID,
			ArchivedAt:     cloneTimePtr(p.ArchivedAt),
			CreatedAt:      p.CreatedAt.UTC(),
		})
	}
	for pid, members := range m.projectMembers {
		for aid, joinedAt := range members {
			d.ProjectMembers = append(d.ProjectMembers, backup.ProjectMemberRecord{
				ProjectID: pid,
				AccountID: aid,
				JoinedAt:  joinedAt.UTC(),
			})
		}
	}
	for _, t := range m.tasks {
		cf := make([]model.CustomField, len(t.CustomFields))
		copy(cf, t.CustomFields)
		links := make([]string, len(t.LastReviewLinks))
		copy(links, t.LastReviewLinks)
		d.Tasks = append(d.Tasks, backup.TaskRecord{
			ID:                    t.ID,
			ProjectID:             t.ProjectID,
			Title:                 t.Title,
			Priority:              t.Priority,
			Status:                t.Status,
			PausedFromStatus:      cloneStatusPtr(t.PausedFromStatus),
			PlannedStartDate:      t.PlannedStartDate,
			PlannedDueDate:        t.PlannedDueDate,
			StartLocked:           t.StartLocked,
			Goal:                  t.Goal,
			AcceptanceCriteria:    t.AcceptanceCriteria,
			CustomFields:          cf,
			CreatorID:             t.CreatorID,
			OwnerID:               t.OwnerID,
			LastReviewApplicantID: cloneUUIDPtr(t.LastReviewApplicantID),
			LastReviewSummary:     t.LastReviewSummary,
			LastReviewLinks:       links,
			InitialAssignAcked:    t.InitialAssignAcked,
			CompletedAt:           cloneTimePtr(t.CompletedAt),
			CancelledAt:           cloneTimePtr(t.CancelledAt),
			CreatedAt:             t.CreatedAt.UTC(),
			UpdatedAt:             t.UpdatedAt.UTC(),
		})
	}
	for _, list := range m.checklists {
		for _, cl := range list {
			d.TaskChecklistItems = append(d.TaskChecklistItems, backup.TaskChecklistItemRecord{
				ID:        cl.ID,
				TaskID:    cl.TaskID,
				Title:     cl.Title,
				Checked:   cl.Checked,
				Position:  cl.Position,
				UpdatedBy: cl.UpdatedBy,
				UpdatedAt: cl.UpdatedAt.UTC(),
			})
		}
	}
	for _, list := range m.taskMembers {
		for _, tm := range list {
			d.TaskMembers = append(d.TaskMembers, backup.TaskMemberRecord{
				TaskID:    tm.TaskID,
				AccountID: tm.AccountID,
				Role:      tm.Role,
				JoinedAt:  tm.JoinedAt.UTC(),
			})
		}
	}
	for _, list := range m.pauseIntervals {
		for _, pi := range list {
			d.TaskPauseIntervals = append(d.TaskPauseIntervals, backup.TaskPauseIntervalRecord{
				ID:          pi.ID,
				TaskID:      pi.TaskID,
				PausedAt:    pi.PausedAt.UTC(),
				PausedDate:  pi.PausedDate,
				ResumedAt:   cloneTimePtr(pi.ResumedAt),
				ResumedDate: cloneDatePtr(pi.ResumedDate),
				PausedBy:    pi.PausedBy,
				ResumedBy:   cloneUUIDPtr(pi.ResumedBy),
			})
		}
	}
	for _, list := range m.messages {
		for _, msg := range list {
			links := make([]string, len(msg.Links))
			copy(links, msg.Links)
			mentions := make([]model.MessageMention, len(msg.Mentions))
			copy(mentions, msg.Mentions)
			d.SessionMessages = append(d.SessionMessages, backup.SessionMessageRecord{
				ID:                     msg.ID,
				TaskID:                 msg.TaskID,
				Seq:                    msg.Seq,
				Kind:                   msg.Kind,
				ReplyMode:              msg.ReplyMode,
				ParentMessageID:        cloneUUIDPtr(msg.ParentMessageID),
				Content:                msg.Content,
				Links:                  links,
				Mentions:               mentions,
				EventType:              cloneStrPtr(msg.EventType),
				EventPayload:           cloneAnyMap(msg.EventPayload),
				SenderID:               cloneUUIDPtr(msg.SenderID),
				SenderNameSnapshot:     msg.SenderNameSnapshot,
				SenderKindSnapshot:     msg.SenderKindSnapshot,
				SenderRoleSnapshot:     msg.SenderRoleSnapshot,
				ResolvedByID:           cloneUUIDPtr(msg.ResolvedByID),
				ResolvedByNameSnapshot: cloneStrPtr(msg.ResolvedByNameSnapshot),
				ResolvedAt:             cloneTimePtr(msg.ResolvedAt),
				RecalledAt:             cloneTimePtr(msg.RecalledAt),
				RecalledBy:             cloneUUIDPtr(msg.RecalledBy),
				CreatedAt:              msg.CreatedAt.UTC(),
			})
		}
	}
	for _, list := range m.inboxItems {
		for _, it := range list {
			d.InboxItems = append(d.InboxItems, backup.InboxItemRecord{
				ID:                    it.ID,
				TaskID:                it.TaskID,
				MessageID:             it.MessageID,
				RecipientID:           it.RecipientID,
				ActionType:            it.ActionType,
				RequesterID:           cloneUUIDPtr(it.RequesterID),
				RequesterNameSnapshot: it.RequesterNameSnapshot,
				Status:                it.Status,
				StatusReason:          it.StatusReason,
				SupersededByName:      cloneStrPtr(it.SupersededByName),
				CreatedAt:             it.CreatedAt.UTC(),
				ResolvedAt:            cloneTimePtr(it.ResolvedAt),
			})
		}
	}
	for _, wh := range m.webhooks {
		ev := make([]string, len(wh.Events))
		copy(ev, wh.Events)
		d.Webhooks = append(d.Webhooks, backup.WebhookRecord{
			ID:        wh.ID,
			AccountID: wh.AccountID,
			URL:       wh.URL,
			Secret:    wh.Secret,
			Events:    ev,
			Enabled:   wh.Enabled,
			CreatedBy: wh.CreatedBy,
			CreatedAt: wh.CreatedAt.UTC(),
		})
	}

	return backup.NormalizeData(d), nil
}

func (m *MemStore) RestoreSnapshot(_ context.Context, data backup.Data, force bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.settings.InitializedAt != nil && !force {
		return store.ErrAlreadyInitialized
	}

	d := backup.NormalizeData(data)

	accounts := make(map[uuid.UUID]model.Account, len(d.Accounts))
	for _, a := range d.Accounts {
		accounts[a.ID] = model.Account{
			ID:            a.ID,
			Kind:          a.Kind,
			Username:      a.Username,
			DisplayName:   a.DisplayName,
			Email:         cloneStrPtr(a.Email),
			PasswordHash:  cloneStrPtr(a.PasswordHash),
			IsGlobalAdmin: a.IsGlobalAdmin,
			AgentOwnerID:  cloneUUIDPtr(a.AgentOwnerID),
			Status:        a.Status,
			Locale:        a.Locale,
			Theme:         a.Theme,
			CreatedAt:     a.CreatedAt.UTC(),
			DisabledAt:    cloneTimePtr(a.DisabledAt),
		}
	}

	oauthIdents := make(map[uuid.UUID]model.OAuthIdentity, len(d.OAuthIdentities))
	for _, o := range d.OAuthIdentities {
		oauthIdents[o.ID] = model.OAuthIdentity{
			ID:            o.ID,
			AccountID:     o.AccountID,
			Provider:      o.Provider,
			Subject:       o.Subject,
			ProviderEmail: cloneStrPtr(o.ProviderEmail),
			CreatedAt:     o.CreatedAt.UTC(),
		}
	}

	invites := make(map[uuid.UUID]model.InviteLink, len(d.InviteLinks))
	for _, inv := range d.InviteLinks {
		invites[inv.ID] = model.InviteLink{
			ID:        inv.ID,
			TokenHash: inv.TokenHash,
			CreatedBy: inv.CreatedBy,
			Note:      inv.Note,
			ExpiresAt: inv.ExpiresAt.UTC(),
			UsedBy:    cloneUUIDPtr(inv.UsedBy),
			UsedAt:    cloneTimePtr(inv.UsedAt),
			RevokedAt: cloneTimePtr(inv.RevokedAt),
			CreatedAt: inv.CreatedAt.UTC(),
		}
	}

	tokens := make(map[uuid.UUID]model.APIToken, len(d.APITokens))
	for _, tok := range d.APITokens {
		tokens[tok.ID] = model.APIToken{
			ID:          tok.ID,
			AccountID:   tok.AccountID,
			Name:        tok.Name,
			TokenPrefix: tok.TokenPrefix,
			TokenHash:   tok.TokenHash,
			ExpiresAt:   cloneTimePtr(tok.ExpiresAt),
			LastUsedAt:  cloneTimePtr(tok.LastUsedAt),
			RevokedAt:   cloneTimePtr(tok.RevokedAt),
			CreatedBy:   tok.CreatedBy,
			CreatedAt:   tok.CreatedAt.UTC(),
		}
	}

	teams := make(map[uuid.UUID]model.Team, len(d.Teams))
	for _, t := range d.Teams {
		teams[t.ID] = model.Team{
			ID:             t.ID,
			Name:           t.Name,
			Timezone:       t.Timezone,
			AdminAccountID: t.AdminAccountID,
			ArchivedAt:     cloneTimePtr(t.ArchivedAt),
			CreatedAt:      t.CreatedAt.UTC(),
		}
	}

	teamMembers := make(map[uuid.UUID]map[uuid.UUID]time.Time)
	for _, tm := range d.TeamMembers {
		if teamMembers[tm.TeamID] == nil {
			teamMembers[tm.TeamID] = make(map[uuid.UUID]time.Time)
		}
		teamMembers[tm.TeamID][tm.AccountID] = tm.JoinedAt.UTC()
	}

	projects := make(map[uuid.UUID]model.Project, len(d.Projects))
	for _, p := range d.Projects {
		projects[p.ID] = model.Project{
			ID:             p.ID,
			TeamID:         p.TeamID,
			Name:           p.Name,
			Description:    p.Description,
			AdminAccountID: p.AdminAccountID,
			ArchivedAt:     cloneTimePtr(p.ArchivedAt),
			CreatedAt:      p.CreatedAt.UTC(),
		}
	}

	projectMembers := make(map[uuid.UUID]map[uuid.UUID]time.Time)
	for _, pm := range d.ProjectMembers {
		if projectMembers[pm.ProjectID] == nil {
			projectMembers[pm.ProjectID] = make(map[uuid.UUID]time.Time)
		}
		projectMembers[pm.ProjectID][pm.AccountID] = pm.JoinedAt.UTC()
	}

	tasks := make(map[uuid.UUID]model.Task, len(d.Tasks))
	for _, t := range d.Tasks {
		cf := make([]model.CustomField, len(t.CustomFields))
		copy(cf, t.CustomFields)
		links := make([]string, len(t.LastReviewLinks))
		copy(links, t.LastReviewLinks)
		tasks[t.ID] = model.Task{
			ID:                    t.ID,
			ProjectID:             t.ProjectID,
			Title:                 t.Title,
			Priority:              t.Priority,
			Status:                t.Status,
			PausedFromStatus:      cloneStatusPtr(t.PausedFromStatus),
			PlannedStartDate:      t.PlannedStartDate,
			PlannedDueDate:        t.PlannedDueDate,
			StartLocked:           t.StartLocked,
			Goal:                  t.Goal,
			AcceptanceCriteria:    t.AcceptanceCriteria,
			CustomFields:          cf,
			CreatorID:             t.CreatorID,
			OwnerID:               t.OwnerID,
			LastReviewApplicantID: cloneUUIDPtr(t.LastReviewApplicantID),
			LastReviewSummary:     t.LastReviewSummary,
			LastReviewLinks:       links,
			InitialAssignAcked:    t.InitialAssignAcked,
			CompletedAt:           cloneTimePtr(t.CompletedAt),
			CancelledAt:           cloneTimePtr(t.CancelledAt),
			CreatedAt:             t.CreatedAt.UTC(),
			UpdatedAt:             t.UpdatedAt.UTC(),
		}
	}

	checklists := make(map[uuid.UUID][]model.TaskChecklistItem)
	for _, cl := range d.TaskChecklistItems {
		checklists[cl.TaskID] = append(checklists[cl.TaskID], model.TaskChecklistItem{
			ID:        cl.ID,
			TaskID:    cl.TaskID,
			Title:     cl.Title,
			Checked:   cl.Checked,
			Position:  cl.Position,
			UpdatedBy: cl.UpdatedBy,
			UpdatedAt: cl.UpdatedAt.UTC(),
		})
	}

	taskMembers := make(map[uuid.UUID][]store.TaskMemberRow)
	for _, tm := range d.TaskMembers {
		taskMembers[tm.TaskID] = append(taskMembers[tm.TaskID], store.TaskMemberRow{
			TaskID:    tm.TaskID,
			AccountID: tm.AccountID,
			Role:      tm.Role,
			JoinedAt:  tm.JoinedAt.UTC(),
		})
	}

	pauseIntervals := make(map[uuid.UUID][]model.TaskPauseInterval)
	for _, pi := range d.TaskPauseIntervals {
		pauseIntervals[pi.TaskID] = append(pauseIntervals[pi.TaskID], model.TaskPauseInterval{
			ID:          pi.ID,
			TaskID:      pi.TaskID,
			PausedAt:    pi.PausedAt.UTC(),
			PausedDate:  pi.PausedDate,
			ResumedAt:   cloneTimePtr(pi.ResumedAt),
			ResumedDate: cloneDatePtr(pi.ResumedDate),
			PausedBy:    pi.PausedBy,
			ResumedBy:   cloneUUIDPtr(pi.ResumedBy),
		})
	}

	messages := make(map[uuid.UUID][]model.SessionMessage)
	for _, msg := range d.SessionMessages {
		links := make([]string, len(msg.Links))
		copy(links, msg.Links)
		mentions := make([]model.MessageMention, len(msg.Mentions))
		copy(mentions, msg.Mentions)
		messages[msg.TaskID] = append(messages[msg.TaskID], model.SessionMessage{
			ID:                     msg.ID,
			TaskID:                 msg.TaskID,
			Seq:                    msg.Seq,
			Kind:                   msg.Kind,
			ReplyMode:              msg.ReplyMode,
			ParentMessageID:        cloneUUIDPtr(msg.ParentMessageID),
			Content:                msg.Content,
			Links:                  links,
			Mentions:               mentions,
			EventType:              cloneStrPtr(msg.EventType),
			EventPayload:           cloneAnyMap(msg.EventPayload),
			SenderID:               cloneUUIDPtr(msg.SenderID),
			SenderNameSnapshot:     msg.SenderNameSnapshot,
			SenderKindSnapshot:     msg.SenderKindSnapshot,
			SenderRoleSnapshot:     msg.SenderRoleSnapshot,
			ResolvedByID:           cloneUUIDPtr(msg.ResolvedByID),
			ResolvedByNameSnapshot: cloneStrPtr(msg.ResolvedByNameSnapshot),
			ResolvedAt:             cloneTimePtr(msg.ResolvedAt),
			RecalledAt:             cloneTimePtr(msg.RecalledAt),
			RecalledBy:             cloneUUIDPtr(msg.RecalledBy),
			CreatedAt:              msg.CreatedAt.UTC(),
		})
	}

	inboxItems := make(map[uuid.UUID][]model.InboxItem)
	for _, it := range d.InboxItems {
		inboxItems[it.TaskID] = append(inboxItems[it.TaskID], model.InboxItem{
			ID:                    it.ID,
			TaskID:                it.TaskID,
			MessageID:             it.MessageID,
			RecipientID:           it.RecipientID,
			ActionType:            it.ActionType,
			RequesterID:           cloneUUIDPtr(it.RequesterID),
			RequesterNameSnapshot: it.RequesterNameSnapshot,
			Status:                it.Status,
			StatusReason:          it.StatusReason,
			SupersededByName:      cloneStrPtr(it.SupersededByName),
			CreatedAt:             it.CreatedAt.UTC(),
			ResolvedAt:            cloneTimePtr(it.ResolvedAt),
		})
	}

	webhooks := make(map[uuid.UUID]model.Webhook, len(d.Webhooks))
	for _, wh := range d.Webhooks {
		ev := make([]string, len(wh.Events))
		copy(ev, wh.Events)
		webhooks[wh.ID] = model.Webhook{
			ID:        wh.ID,
			AccountID: wh.AccountID,
			URL:       wh.URL,
			Secret:    wh.Secret,
			Events:    ev,
			Enabled:   wh.Enabled,
			CreatedBy: wh.CreatedBy,
			CreatedAt: wh.CreatedAt.UTC(),
		}
	}

	// Atomic pointer swap of all in-memory tables
	m.settings = model.InstanceSettings{
		ID:              1,
		InitializedAt:   cloneTimePtr(d.InstanceSettings.InitializedAt),
		DefaultTimezone: d.InstanceSettings.DefaultTimezone,
		BackupFormatVer: d.InstanceSettings.BackupFormatVer,
	}
	m.accounts = accounts
	m.oauthIdents = oauthIdents
	m.invites = invites
	m.sessions = make(map[uuid.UUID]model.WebSession)
	m.tokens = tokens
	m.teams = teams
	m.teamMembers = teamMembers
	m.projects = projects
	m.projectMembers = projectMembers
	m.tasks = tasks
	m.checklists = checklists
	m.taskMembers = taskMembers
	m.pauseIntervals = pauseIntervals
	m.messages = messages
	m.inboxItems = inboxItems
	m.webhooks = webhooks
	m.webhookDeliveries = make(map[uuid.UUID][]model.WebhookDelivery)
	return nil
}
