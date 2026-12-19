package policy

import (
	"errors"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
)

var (
	ErrAccountDisabled       = errors.New("account is disabled")
	ErrForbidden             = errors.New("forbidden")
	ErrNotFound              = errors.New("not found")
	ErrAdminHandoverRequired = errors.New("active admin must be replaced before removal or disabling")
	ErrNotTeamMember         = errors.New("account must be a team member before joining a project")
	ErrStartDateLocked       = errors.New("planned start date is locked after task has started")
	ErrStartDateAdvanceOnly  = errors.New("owner and participants may only move planned start date earlier")
	ErrSelfDisableForbidden  = errors.New("cannot disable your own account")
)

// CardRoleSet captures the card-level roles held by an account on a single task.
// Creator and Owner may be held simultaneously (self-assigned).
type CardRoleSet struct {
	Creator     bool
	Owner       bool
	Participant bool
	Observer    bool
}

func (r CardRoleSet) HasAny() bool {
	return r.Creator || r.Owner || r.Participant || r.Observer
}

// RolesFromList converts a slice of model.CardRole into a CardRoleSet.
func RolesFromList(roles []model.CardRole) CardRoleSet {
	var set CardRoleSet
	for _, r := range roles {
		switch r {
		case model.CardRoleCreator:
			set.Creator = true
		case model.CardRoleOwner:
			set.Owner = true
		case model.CardRoleParticipant:
			set.Participant = true
		case model.CardRoleObserver:
			set.Observer = true
		}
	}
	return set
}

// SenderRoleSnapshot computes the immutable role snapshot recorded on a session message.
func (r CardRoleSet) SenderRoleSnapshot() model.SenderRoleSnapshot {
	if r.Creator && r.Owner {
		return model.SenderRoleCreatorOwner
	}
	if r.Owner {
		return model.SenderRoleOwner
	}
	if r.Creator {
		return model.SenderRoleCreator
	}
	if r.Participant {
		return model.SenderRoleParticipant
	}
	if r.Observer {
		return model.SenderRoleObserver
	}
	return model.SenderRoleSystem
}

// AccessLevel describes an actor's effective visibility on a task card.
type AccessLevel string

const (
	AccessNone          AccessLevel = "none"           // Card invisible -> HTTP 404
	AccessAdminReadOnly AccessLevel = "admin_readonly" // Grey card read-only (Global/Team/Project Admin without card role)
	AccessMember        AccessLevel = "member"         // Has explicit card role(s)
)

// EffectiveCardAccess summarizes how an actor sees a card in Kanban & detail views.
type EffectiveCardAccess struct {
	Level     AccessLevel
	Roles     CardRoleSet
	Color     model.CardColor
	DualBadge bool // True when actor holds both Creator and Owner (Red card + dual text label)
}

// CardAction enumerates every task-layer action from PRD Section 2.4.
type CardAction string

const (
	ActionViewCard                    CardAction = "view_card"
	ActionEditTitlePriorityDDL        CardAction = "edit_title_priority_ddl"
	ActionEditGoalAndCriteria         CardAction = "edit_goal_and_criteria"
	ActionEditPlannedStartDate        CardAction = "edit_planned_start_date"
	ActionManageChecklist             CardAction = "manage_checklist"
	ActionEditCustomFields            CardAction = "edit_custom_fields"
	ActionSendPlainMessage            CardAction = "send_plain_message"
	ActionMentionExistingMember       CardAction = "mention_existing_member"
	ActionInviteProjectMemberToCard   CardAction = "invite_project_member_to_card"
	ActionRemoveParticipantOrObserver CardAction = "remove_participant_or_observer"
	ActionRequestOwnerHandover        CardAction = "request_owner_handover"
	ActionRequestReview               CardAction = "request_review"
	ActionApproveOrRejectReview       CardAction = "approve_or_reject_review"
	ActionDirectComplete              CardAction = "direct_complete"
	ActionPauseResumeCancel           CardAction = "pause_resume_cancel"
	ActionRecallOwnMessage            CardAction = "recall_own_message"
)

// CardContext carries all inputs needed to evaluate card visibility and action permissions.
// Note: Human and Agent accounts follow the exact same rules for card permissions.
type CardContext struct {
	Actor               model.Account
	IsTeamAdmin         bool
	IsProjectAdmin      bool
	Roles               CardRoleSet
	TaskStatus          model.TaskStatus
	StartLocked         bool
	CurrentPlannedStart model.Date
	NewPlannedStart     *model.Date // Required for ActionEditPlannedStartDate
}

// PolicyEngine enforces all organization-level and card-level authorization rules.
type PolicyEngine struct{}

// New creates a stateless PolicyEngine instance.
func New() *PolicyEngine {
	return &PolicyEngine{}
}

// --- Organization-Level Rules ---

// CanManageInvites: Global Admin ONLY.
func (p *PolicyEngine) CanManageInvites(actor model.Account) error {
	if !actor.IsActive() {
		return ErrAccountDisabled
	}
	if !actor.IsGlobalAdmin {
		return ErrForbidden
	}
	return nil
}

// CanCreateTeam: Global Admin ONLY.
func (p *PolicyEngine) CanCreateTeam(actor model.Account) error {
	if !actor.IsActive() {
		return ErrAccountDisabled
	}
	if !actor.IsGlobalAdmin {
		return ErrForbidden
	}
	return nil
}

// CanAssignTeamAdmin: Global Admin ONLY.
func (p *PolicyEngine) CanAssignTeamAdmin(actor model.Account) error {
	if !actor.IsActive() {
		return ErrAccountDisabled
	}
	if !actor.IsGlobalAdmin {
		return ErrForbidden
	}
	return nil
}

// CanManageTeam: Global Admin (union of all Team Admins) OR the team's Admin.
func (p *PolicyEngine) CanManageTeam(actor model.Account, team model.Team) error {
	if !actor.IsActive() {
		return ErrAccountDisabled
	}
	if actor.IsGlobalAdmin || team.AdminAccountID == actor.ID {
		return nil
	}
	return ErrForbidden
}

// CanViewTeam: Global Admin, Team Admin, or Team Member.
func (p *PolicyEngine) CanViewTeam(actor model.Account, team model.Team, isTeamMember bool) error {
	if !actor.IsActive() {
		return ErrAccountDisabled
	}
	if actor.IsGlobalAdmin || team.AdminAccountID == actor.ID || isTeamMember {
		return nil
	}
	return ErrNotFound
}

// CanRemoveTeamMember enforces team management permission plus handover constraints.
func (p *PolicyEngine) CanRemoveTeamMember(actor model.Account, team model.Team, targetID uuid.UUID, targetIsProjectAdminInTeam bool) error {
	if err := p.CanManageTeam(actor, team); err != nil {
		return err
	}
	if team.AdminAccountID == targetID || targetIsProjectAdminInTeam {
		return ErrAdminHandoverRequired
	}
	return nil
}

// CanCreateProject: Global Admin OR Team Admin.
func (p *PolicyEngine) CanCreateProject(actor model.Account, team model.Team) error {
	return p.CanManageTeam(actor, team)
}

// CanAssignProjectAdmin: Global Admin OR Team Admin (Project Admin cannot reassign themselves).
func (p *PolicyEngine) CanAssignProjectAdmin(actor model.Account, team model.Team) error {
	return p.CanManageTeam(actor, team)
}

// CanManageProject: Global Admin, Team Admin of project's team, OR Project Admin.
func (p *PolicyEngine) CanManageProject(actor model.Account, team model.Team, project model.Project) error {
	if !actor.IsActive() {
		return ErrAccountDisabled
	}
	if actor.IsGlobalAdmin || team.AdminAccountID == actor.ID || project.AdminAccountID == actor.ID {
		return nil
	}
	return ErrForbidden
}

// CanViewProject: Global Admin, Team Admin, Project Admin, or Project Member.
func (p *PolicyEngine) CanViewProject(actor model.Account, team model.Team, project model.Project, isProjectMember bool) error {
	if !actor.IsActive() {
		return ErrAccountDisabled
	}
	if actor.IsGlobalAdmin || team.AdminAccountID == actor.ID || project.AdminAccountID == actor.ID || isProjectMember {
		return nil
	}
	return ErrNotFound
}

// CanAddProjectMember enforces project management permission AND strict team membership precondition.
func (p *PolicyEngine) CanAddProjectMember(actor model.Account, team model.Team, project model.Project, targetIsTeamMember bool) error {
	if err := p.CanManageProject(actor, team, project); err != nil {
		return err
	}
	if !targetIsTeamMember {
		return ErrNotTeamMember
	}
	return nil
}

// CanRemoveProjectMember enforces project management permission plus Project Admin handover constraint.
func (p *PolicyEngine) CanRemoveProjectMember(actor model.Account, team model.Team, project model.Project, targetID uuid.UUID) error {
	if err := p.CanManageProject(actor, team, project); err != nil {
		return err
	}
	if project.AdminAccountID == targetID {
		return ErrAdminHandoverRequired
	}
	return nil
}

// CanCreateAgent: any active human account can create their own Agent.
func (p *PolicyEngine) CanCreateAgent(actor model.Account) error {
	if !actor.IsActive() {
		return ErrAccountDisabled
	}
	if actor.Kind != model.AccountKindHuman {
		return ErrForbidden
	}
	return nil
}

// CanManageAgent: Global Admin OR the Agent's owner (Team Admin cannot manage or globally disable another user's Agent).
func (p *PolicyEngine) CanManageAgent(actor model.Account, agent model.Account) error {
	if !actor.IsActive() {
		return ErrAccountDisabled
	}
	if agent.Kind != model.AccountKindAgent {
		return ErrForbidden
	}
	if actor.IsGlobalAdmin {
		return nil
	}
	if agent.AgentOwnerID != nil && *agent.AgentOwnerID == actor.ID {
		return nil
	}
	return ErrForbidden
}

// CanGloballyDisableAgent: ONLY Global Admin and the Agent's owner.
// Team Admin can only remove the Agent from their own team via CanRemoveTeamMember.
func (p *PolicyEngine) CanGloballyDisableAgent(actor model.Account, agent model.Account) error {
	return p.CanManageAgent(actor, agent)
}

// CanChangeAccountStatus: Global Admin only; cannot disable self; cannot disable active Team/Project Admin.
func (p *PolicyEngine) CanChangeAccountStatus(actor model.Account, target model.Account, newStatus model.AccountStatus, targetHoldsActiveAdminRole bool) error {
	if !actor.IsActive() {
		return ErrAccountDisabled
	}
	if !actor.IsGlobalAdmin {
		return ErrForbidden
	}
	if newStatus == model.AccountStatusDisabled {
		if actor.ID == target.ID {
			return ErrSelfDisableForbidden
		}
		if targetHoldsActiveAdminRole {
			return ErrAdminHandoverRequired
		}
	}
	return nil
}

// CanManageBackup: Global Admin ONLY.
func (p *PolicyEngine) CanManageBackup(actor model.Account) error {
	if !actor.IsActive() {
		return ErrAccountDisabled
	}
	if !actor.IsGlobalAdmin {
		return ErrForbidden
	}
	return nil
}

// CanCreateTask: any active member of the project (human or agent identically).
// Admins who are not in project_members have read-only scope and must join the project to create tasks.
func (p *PolicyEngine) CanCreateTask(actor model.Account, isProjectMember bool) error {
	if !actor.IsActive() {
		return ErrAccountDisabled
	}
	if !isProjectMember {
		return ErrForbidden
	}
	return nil
}

// --- Card-Level Rules ---

// EvaluateCardAccess computes an actor's effective access level and Kanban color.
// Human and Agent accounts are evaluated identically with zero kind branching.
func (p *PolicyEngine) EvaluateCardAccess(ctx CardContext) EffectiveCardAccess {
	if !ctx.Actor.IsActive() {
		return EffectiveCardAccess{Level: AccessNone}
	}
	if ctx.Roles.HasAny() {
		access := EffectiveCardAccess{
			Level: AccessMember,
			Roles: ctx.Roles,
		}
		switch {
		case ctx.Roles.Owner:
			access.Color = model.CardColorRed
			access.DualBadge = ctx.Roles.Creator
		case ctx.Roles.Creator:
			access.Color = model.CardColorGreen
		case ctx.Roles.Participant:
			access.Color = model.CardColorAmber
		case ctx.Roles.Observer:
			access.Color = model.CardColorBlue
		}
		return access
	}
	if ctx.Actor.IsGlobalAdmin || ctx.IsTeamAdmin || ctx.IsProjectAdmin {
		return EffectiveCardAccess{
			Level: AccessAdminReadOnly,
			Color: model.CardColorGray,
		}
	}
	return EffectiveCardAccess{Level: AccessNone}
}

// AuthorizeCardAction checks whether the actor may perform the requested action on the card.
// Strictly implements PRD Section 2.4 with Human == Agent parity and grey-card admin read-only enforcement.
func (p *PolicyEngine) AuthorizeCardAction(ctx CardContext, action CardAction) error {
	if !ctx.Actor.IsActive() {
		return ErrAccountDisabled
	}

	access := p.EvaluateCardAccess(ctx)
	if access.Level == AccessNone {
		return ErrNotFound
	}

	if action == ActionViewCard {
		return nil
	}

	// Global/Team/Project Admin without an explicit card role is STRICTLY read-only (grey card).
	if access.Level == AccessAdminReadOnly {
		return ErrForbidden
	}

	r := access.Roles
	switch action {
	case ActionEditTitlePriorityDDL,
		ActionEditGoalAndCriteria,
		ActionApproveOrRejectReview,
		ActionDirectComplete,
		ActionPauseResumeCancel:
		if r.Creator {
			return nil
		}
		return ErrForbidden

	case ActionEditPlannedStartDate:
		if !r.Creator && !r.Owner && !r.Participant {
			return ErrForbidden
		}
		if ctx.StartLocked || ctx.TaskStatus != model.TaskStatusUnstarted {
			return ErrStartDateLocked
		}
		if r.Creator {
			return nil
		}
		if ctx.NewPlannedStart == nil || !ctx.NewPlannedStart.Before(ctx.CurrentPlannedStart) {
			return ErrStartDateAdvanceOnly
		}
		return nil

	case ActionManageChecklist,
		ActionEditCustomFields,
		ActionSendPlainMessage,
		ActionMentionExistingMember,
		ActionRecallOwnMessage:
		if r.Creator || r.Owner || r.Participant {
			return nil
		}
		return ErrForbidden

	case ActionInviteProjectMemberToCard,
		ActionRemoveParticipantOrObserver:
		if r.Creator || r.Owner {
			return nil
		}
		return ErrForbidden

	case ActionRequestOwnerHandover:
		if r.Owner {
			return nil
		}
		return ErrForbidden

	case ActionRequestReview:
		// PRD 2.4: Owner or Participant may request review; Creator (including self-assigned Creator+Owner)
		// completes directly instead of requesting review from themselves.
		if (r.Owner || r.Participant) && !r.Creator {
			return nil
		}
		return ErrForbidden

	default:
		return ErrForbidden
	}
}
