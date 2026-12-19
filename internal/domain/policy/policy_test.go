package policy

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
)

func makeHuman(isGlobalAdmin bool) model.Account {
	return model.Account{
		ID:            model.NewID(),
		Kind:          model.AccountKindHuman,
		Status:        model.AccountStatusActive,
		IsGlobalAdmin: isGlobalAdmin,
	}
}

func makeAgent(ownerID uuid.UUID) model.Account {
	return model.Account{
		ID:           model.NewID(),
		Kind:         model.AccountKindAgent,
		Status:       model.AccountStatusActive,
		AgentOwnerID: &ownerID,
	}
}

func TestOrganizationPolicies(t *testing.T) {
	eng := New()

	globalAdmin := makeHuman(true)
	teamAdmin := makeHuman(false)
	projectAdmin := makeHuman(false)
	member := makeHuman(false)
	otherUser := makeHuman(false)
	disabledAdmin := makeHuman(true)
	disabledAdmin.Status = model.AccountStatusDisabled

	memberAgent := makeAgent(member.ID)

	team := model.Team{ID: model.NewID(), AdminAccountID: teamAdmin.ID}
	project := model.Project{ID: model.NewID(), TeamID: team.ID, AdminAccountID: projectAdmin.ID}

	// Global Admin duties: invites, create team, assign team admin, backup
	if err := eng.CanManageInvites(globalAdmin); err != nil {
		t.Fatalf("globalAdmin should manage invites: %v", err)
	}
	if err := eng.CanManageInvites(teamAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("teamAdmin must not manage invites, got %v", err)
	}
	if err := eng.CanManageInvites(disabledAdmin); !errors.Is(err, ErrAccountDisabled) {
		t.Fatalf("disabled globalAdmin must fail with ErrAccountDisabled, got %v", err)
	}
	if err := eng.CanCreateTeam(globalAdmin); err != nil {
		t.Fatalf("globalAdmin should create team: %v", err)
	}
	if err := eng.CanCreateTeam(teamAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("teamAdmin must not create team: %v", err)
	}
	if err := eng.CanAssignTeamAdmin(teamAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("teamAdmin must not assign team admin: %v", err)
	}
	if err := eng.CanManageBackup(globalAdmin); err != nil {
		t.Fatalf("globalAdmin should manage backup: %v", err)
	}
	if err := eng.CanManageBackup(teamAdmin); !errors.Is(err, ErrForbidden) {
		t.Fatalf("teamAdmin must not manage backup: %v", err)
	}

	// Global Admin == union of all Team Admins
	if err := eng.CanManageTeam(globalAdmin, team); err != nil {
		t.Fatalf("globalAdmin must be able to manage any team: %v", err)
	}
	if err := eng.CanManageTeam(teamAdmin, team); err != nil {
		t.Fatalf("teamAdmin must manage own team: %v", err)
	}
	if err := eng.CanManageTeam(projectAdmin, team); !errors.Is(err, ErrForbidden) {
		t.Fatalf("projectAdmin must not manage team: %v", err)
	}
	if err := eng.CanCreateProject(globalAdmin, team); err != nil {
		t.Fatalf("globalAdmin should create project: %v", err)
	}
	if err := eng.CanAssignProjectAdmin(projectAdmin, team); !errors.Is(err, ErrForbidden) {
		t.Fatalf("projectAdmin must not reassign project admin: %v", err)
	}
	if err := eng.CanAssignProjectAdmin(teamAdmin, team); err != nil {
		t.Fatalf("teamAdmin should assign project admin: %v", err)
	}

	// Project member must be team member first
	if err := eng.CanAddProjectMember(projectAdmin, team, project, false); !errors.Is(err, ErrNotTeamMember) {
		t.Fatalf("expected ErrNotTeamMember, got %v", err)
	}
	if err := eng.CanAddProjectMember(projectAdmin, team, project, true); err != nil {
		t.Fatalf("projectAdmin should add team member to project: %v", err)
	}
	if err := eng.CanAddProjectMember(globalAdmin, team, project, true); err != nil {
		t.Fatalf("globalAdmin should add team member to project: %v", err)
	}
	if err := eng.CanAddProjectMember(member, team, project, true); !errors.Is(err, ErrForbidden) {
		t.Fatalf("regular member must not add project member: %v", err)
	}

	// Admin handover guard on removal
	if err := eng.CanRemoveTeamMember(globalAdmin, team, teamAdmin.ID, false); !errors.Is(err, ErrAdminHandoverRequired) {
		t.Fatalf("cannot remove active team admin, got %v", err)
	}
	if err := eng.CanRemoveTeamMember(teamAdmin, team, projectAdmin.ID, true); !errors.Is(err, ErrAdminHandoverRequired) {
		t.Fatalf("cannot remove active project admin from team, got %v", err)
	}
	if err := eng.CanRemoveTeamMember(teamAdmin, team, memberAgent.ID, false); err != nil {
		t.Fatalf("teamAdmin should be able to remove an agent from their team: %v", err)
	}
	if err := eng.CanRemoveProjectMember(teamAdmin, team, project, projectAdmin.ID); !errors.Is(err, ErrAdminHandoverRequired) {
		t.Fatalf("cannot remove active project admin from project, got %v", err)
	}

	// Agent global disable: ONLY Global Admin and Agent owner; NOT Team Admin!
	if err := eng.CanGloballyDisableAgent(globalAdmin, memberAgent); err != nil {
		t.Fatalf("globalAdmin should globally disable agent: %v", err)
	}
	if err := eng.CanGloballyDisableAgent(member, memberAgent); err != nil {
		t.Fatalf("agent owner should globally disable own agent: %v", err)
	}
	if err := eng.CanGloballyDisableAgent(teamAdmin, memberAgent); !errors.Is(err, ErrForbidden) {
		t.Fatalf("teamAdmin must NOT globally disable another member's agent, got %v", err)
	}
	if err := eng.CanGloballyDisableAgent(otherUser, memberAgent); !errors.Is(err, ErrForbidden) {
		t.Fatalf("unrelated user must NOT globally disable agent, got %v", err)
	}

	// Only humans can create agents
	if err := eng.CanCreateAgent(member); err != nil {
		t.Fatalf("human member should create agent: %v", err)
	}
	if err := eng.CanCreateAgent(memberAgent); !errors.Is(err, ErrForbidden) {
		t.Fatalf("agent must not create agent: %v", err)
	}

	// Account disable rules
	if err := eng.CanChangeAccountStatus(globalAdmin, globalAdmin, model.AccountStatusDisabled, false); !errors.Is(err, ErrSelfDisableForbidden) {
		t.Fatalf("globalAdmin cannot disable self, got %v", err)
	}
	if err := eng.CanChangeAccountStatus(globalAdmin, teamAdmin, model.AccountStatusDisabled, true); !errors.Is(err, ErrAdminHandoverRequired) {
		t.Fatalf("cannot disable active team admin, got %v", err)
	}
	if err := eng.CanChangeAccountStatus(teamAdmin, member, model.AccountStatusDisabled, false); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-global-admin cannot disable human account, got %v", err)
	}
}

func TestCardPermissionMatrixHumanAndAgentParity(t *testing.T) {
	eng := New()
	ownerUser := makeHuman(false)

	// Test every role profile for BOTH human and agent accounts to prove Human == Agent parity!
	baseStart := model.MustParseDate("2026-12-25")
	earlierStart := model.MustParseDate("2026-12-22")
	laterStart := model.MustParseDate("2026-12-27")

	type roleCase struct {
		name           string
		isGlobalAdmin  bool
		isTeamAdmin    bool
		isProjectAdmin bool
		roles          CardRoleSet
		wantLevel      AccessLevel
		wantColor      model.CardColor
		wantDualBadge  bool
		allowed        map[CardAction]bool
	}

	cases := []roleCase{
		{
			name:      "outsider",
			wantLevel: AccessNone,
			allowed:   map[CardAction]bool{},
		},
		{
			name:          "global_admin_no_card_role_grey_readonly",
			isGlobalAdmin: true,
			wantLevel:     AccessAdminReadOnly,
			wantColor:     model.CardColorGray,
			allowed: map[CardAction]bool{
				ActionViewCard: true,
			},
		},
		{
			name:        "team_admin_no_card_role_grey_readonly",
			isTeamAdmin: true,
			wantLevel:   AccessAdminReadOnly,
			wantColor:   model.CardColorGray,
			allowed: map[CardAction]bool{
				ActionViewCard: true,
			},
		},
		{
			name:           "project_admin_no_card_role_grey_readonly",
			isProjectAdmin: true,
			wantLevel:      AccessAdminReadOnly,
			wantColor:      model.CardColorGray,
			allowed: map[CardAction]bool{
				ActionViewCard: true,
			},
		},
		{
			name:      "creator_only",
			roles:     CardRoleSet{Creator: true},
			wantLevel: AccessMember,
			wantColor: model.CardColorGreen,
			allowed: map[CardAction]bool{
				ActionViewCard:                    true,
				ActionEditTitlePriorityDDL:        true,
				ActionEditGoalAndCriteria:         true,
				ActionEditPlannedStartDate:        true,
				ActionManageChecklist:             true,
				ActionEditCustomFields:            true,
				ActionSendPlainMessage:            true,
				ActionMentionExistingMember:       true,
				ActionInviteProjectMemberToCard:   true,
				ActionRemoveParticipantOrObserver: true,
				ActionApproveOrRejectReview:       true,
				ActionDirectComplete:              true,
				ActionPauseResumeCancel:           true,
				ActionRecallOwnMessage:            true,
			},
		},
		{
			name:      "owner_only",
			roles:     CardRoleSet{Owner: true},
			wantLevel: AccessMember,
			wantColor: model.CardColorRed,
			allowed: map[CardAction]bool{
				ActionViewCard:                    true,
				ActionEditPlannedStartDate:        true, // tested with earlierStart below
				ActionManageChecklist:             true,
				ActionEditCustomFields:            true,
				ActionSendPlainMessage:            true,
				ActionMentionExistingMember:       true,
				ActionInviteProjectMemberToCard:   true,
				ActionRemoveParticipantOrObserver: true,
				ActionRequestOwnerHandover:        true,
				ActionRequestReview:               true,
				ActionRecallOwnMessage:            true,
			},
		},
		{
			name:          "creator_and_owner_self_assigned",
			roles:         CardRoleSet{Creator: true, Owner: true},
			wantLevel:     AccessMember,
			wantColor:     model.CardColorRed,
			wantDualBadge: true,
			allowed: map[CardAction]bool{
				ActionViewCard:                    true,
				ActionEditTitlePriorityDDL:        true,
				ActionEditGoalAndCriteria:         true,
				ActionEditPlannedStartDate:        true,
				ActionManageChecklist:             true,
				ActionEditCustomFields:            true,
				ActionSendPlainMessage:            true,
				ActionMentionExistingMember:       true,
				ActionInviteProjectMemberToCard:   true,
				ActionRemoveParticipantOrObserver: true,
				ActionRequestOwnerHandover:        true,
				ActionApproveOrRejectReview:       true,
				ActionDirectComplete:              true,
				ActionPauseResumeCancel:           true,
				ActionRecallOwnMessage:            true,
				// ActionRequestReview intentionally false (Creator uses DirectComplete)
			},
		},
		{
			name:      "participant",
			roles:     CardRoleSet{Participant: true},
			wantLevel: AccessMember,
			wantColor: model.CardColorAmber,
			allowed: map[CardAction]bool{
				ActionViewCard:              true,
				ActionEditPlannedStartDate:  true, // earlier only
				ActionManageChecklist:       true,
				ActionEditCustomFields:      true,
				ActionSendPlainMessage:      true,
				ActionMentionExistingMember: true,
				ActionRequestReview:         true,
				ActionRecallOwnMessage:      true,
			},
		},
		{
			name:      "observer",
			roles:     CardRoleSet{Observer: true},
			wantLevel: AccessMember,
			wantColor: model.CardColorBlue,
			allowed: map[CardAction]bool{
				ActionViewCard: true,
			},
		},
	}

	allActions := []CardAction{
		ActionViewCard,
		ActionEditTitlePriorityDDL,
		ActionEditGoalAndCriteria,
		ActionEditPlannedStartDate,
		ActionManageChecklist,
		ActionEditCustomFields,
		ActionSendPlainMessage,
		ActionMentionExistingMember,
		ActionInviteProjectMemberToCard,
		ActionRemoveParticipantOrObserver,
		ActionRequestOwnerHandover,
		ActionRequestReview,
		ActionApproveOrRejectReview,
		ActionDirectComplete,
		ActionPauseResumeCancel,
		ActionRecallOwnMessage,
	}

	for _, tc := range cases {
		kinds := []model.AccountKind{model.AccountKindHuman}
		if !tc.isGlobalAdmin && !tc.isTeamAdmin && !tc.isProjectAdmin {
			kinds = append(kinds, model.AccountKindAgent)
		}

		for _, kind := range kinds {
			t.Run(tc.name+"_"+string(kind), func(t *testing.T) {
				var actor model.Account
				if kind == model.AccountKindHuman {
					actor = makeHuman(tc.isGlobalAdmin)
				} else {
					actor = makeAgent(ownerUser.ID)
				}

				ctx := CardContext{
					Actor:               actor,
					IsTeamAdmin:         tc.isTeamAdmin,
					IsProjectAdmin:      tc.isProjectAdmin,
					Roles:               tc.roles,
					TaskStatus:          model.TaskStatusUnstarted,
					StartLocked:         false,
					CurrentPlannedStart: baseStart,
					NewPlannedStart:     &earlierStart,
				}

				acc := eng.EvaluateCardAccess(ctx)
				if acc.Level != tc.wantLevel || acc.Color != tc.wantColor || acc.DualBadge != tc.wantDualBadge {
					t.Fatalf("EvaluateCardAccess got %+v, want level=%s color=%s dual=%v",
						acc, tc.wantLevel, tc.wantColor, tc.wantDualBadge)
				}

				for _, act := range allActions {
					err := eng.AuthorizeCardAction(ctx, act)
					wantOK := tc.allowed[act]
					if wantOK && err != nil {
						t.Fatalf("action %s should be allowed, got error: %v", act, err)
					}
					if !wantOK && err == nil {
						t.Fatalf("action %s should be denied, got nil", act)
					}
					if tc.wantLevel == AccessNone && !errors.Is(err, ErrNotFound) {
						t.Fatalf("outsider action %s must return ErrNotFound, got %v", act, err)
					}
				}
			})
		}
	}

	// Planned start date specific rules:
	// 1. Creator can push planned_start_date LATER while unstarted
	creatorLater := CardContext{
		Actor:               makeHuman(false),
		Roles:               CardRoleSet{Creator: true},
		TaskStatus:          model.TaskStatusUnstarted,
		StartLocked:         false,
		CurrentPlannedStart: baseStart,
		NewPlannedStart:     &laterStart,
	}
	if err := eng.AuthorizeCardAction(creatorLater, ActionEditPlannedStartDate); err != nil {
		t.Fatalf("creator should be able to postpone start date before start: %v", err)
	}

	// 2. Owner and Participant CANNOT push planned_start_date LATER (only earlier!)
	for _, r := range []CardRoleSet{{Owner: true}, {Participant: true}} {
		ctx := CardContext{
			Actor:               makeAgent(ownerUser.ID),
			Roles:               r,
			TaskStatus:          model.TaskStatusUnstarted,
			StartLocked:         false,
			CurrentPlannedStart: baseStart,
			NewPlannedStart:     &laterStart,
		}
		if err := eng.AuthorizeCardAction(ctx, ActionEditPlannedStartDate); !errors.Is(err, ErrStartDateAdvanceOnly) {
			t.Fatalf("roles %+v moving start date later must fail with ErrStartDateAdvanceOnly, got %v", r, err)
		}
	}

	// 3. Once started / start_locked, NOBODY (not even Creator) can change planned_start_date,
	//    while Observers consistently receive ErrForbidden regardless of task status.
	creatorLocked := creatorLater
	creatorLocked.TaskStatus = model.TaskStatusInProgress
	creatorLocked.StartLocked = true
	creatorLocked.NewPlannedStart = &earlierStart
	if err := eng.AuthorizeCardAction(creatorLocked, ActionEditPlannedStartDate); !errors.Is(err, ErrStartDateLocked) {
		t.Fatalf("creator editing locked start date must fail with ErrStartDateLocked, got %v", err)
	}
	observerLocked := creatorLocked
	observerLocked.Roles = CardRoleSet{Observer: true}
	if err := eng.AuthorizeCardAction(observerLocked, ActionEditPlannedStartDate); !errors.Is(err, ErrForbidden) {
		t.Fatalf("observer editing locked start date must fail with ErrForbidden, got %v", err)
	}

	// 4. Disabled account is always denied even if Creator/Global Admin
	disabledCreator := creatorLater
	disabledCreator.Actor.Status = model.AccountStatusDisabled
	if err := eng.AuthorizeCardAction(disabledCreator, ActionViewCard); !errors.Is(err, ErrAccountDisabled) {
		t.Fatalf("disabled account must fail with ErrAccountDisabled, got %v", err)
	}
}
