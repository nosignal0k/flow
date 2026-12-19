package service_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nosignal0k/flow/internal/auth"
	"github.com/nosignal0k/flow/internal/config"
	"github.com/nosignal0k/flow/internal/domain/model"
	"github.com/nosignal0k/flow/internal/service"
	"github.com/nosignal0k/flow/internal/store/memstore"
)

type fakeOAuth struct {
	*auth.OAuthManager
	nextResult auth.OAuthIdentityResult
	nextErr    error
}

func newFakeOAuth(cfg config.Config) *fakeOAuth {
	cfg.Google = config.OAuthProviderConfig{
		DisplayName:  "Google",
		ClientID:     "test-client",
		ClientSecret: "test-secret",
	}
	return &fakeOAuth{OAuthManager: auth.NewOAuthManager(cfg)}
}

func (f *fakeOAuth) AuthCodeURL(_ context.Context, p model.OAuthProvider, state, nonce, verifier string) (string, error) {
	return "https://idp.example/auth?provider=" + string(p) + "&state=" + state + "&challenge=" + auth.PKCEChallengeS256(verifier), nil
}

func (f *fakeOAuth) Exchange(_ context.Context, p model.OAuthProvider, _, _, _ string) (auth.OAuthIdentityResult, error) {
	if f.nextErr != nil {
		return auth.OAuthIdentityResult{}, f.nextErr
	}
	res := f.nextResult
	res.Provider = p
	return res, nil
}

func newTestService(t *testing.T) (*service.Service, *fakeOAuth) {
	t.Helper()
	cfg := config.Config{
		PublicURL:          "https://flow.example.com",
		DefaultTimezone:    "Asia/Shanghai",
		SessionCookieName:  "flow_session",
		SessionTTL:         24 * time.Hour,
		StateSigningSecret: []byte("unit-test-state-signing-secret-32b"),
	}
	fo := newFakeOAuth(cfg)
	svc := service.New(memstore.New(), cfg, fo)
	return svc, fo
}

func assertAppErrCode(t *testing.T, err error, wantStatus int, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error status=%d code=%s, got nil", wantStatus, wantCode)
	}
	var ae *service.AppError
	if !errors.As(err, &ae) {
		t.Fatalf("expected *service.AppError, got %T (%v)", err, err)
	}
	if ae.Status != wantStatus || ae.Code != wantCode {
		t.Fatalf("got status=%d code=%s detail=%q, want status=%d code=%s", ae.Status, ae.Code, ae.Detail, wantStatus, wantCode)
	}
}

func TestSetupAuthInvitesAndStrictNoAutoMergeSSO(t *testing.T) {
	ctx := context.Background()
	svc, fo := newTestService(t)
	meta := service.RequestMeta{IPAddress: "127.0.0.1", UserAgent: "test-agent"}

	// Initially uninitialized
	st, err := svc.GetSetupStatus(ctx)
	if err != nil || st.Initialized {
		t.Fatalf("expected uninitialized status, got %+v err=%v", st, err)
	}

	adminEmail := "admin@example.com"
	initRes, err := svc.InitializeInstance(ctx, service.SetupInitInput{
		Username:        "admin",
		DisplayName:     "Root Admin",
		Email:           &adminEmail,
		Password:        "StrongAdminPass1!",
		DefaultTimezone: "Asia/Shanghai",
		Locale:          "zh-CN",
	}, meta)
	if err != nil {
		t.Fatalf("InitializeInstance failed: %v", err)
	}
	if !initRes.Account.IsGlobalAdmin || initRes.SessionToken == "" {
		t.Fatalf("unexpected init result: %+v", initRes)
	}

	// Second init MUST fail with INSTANCE_ALREADY_INITIALIZED
	_, err = svc.InitializeInstance(ctx, service.SetupInitInput{
		Username:    "admin2",
		DisplayName: "Admin 2",
		Password:    "StrongAdminPass1!",
	}, meta)
	assertAppErrCode(t, err, http.StatusConflict, service.CodeInstanceAlreadyInitialized)

	// CRITICAL SECURITY TEST: OAuth login with SAME email as Global Admin MUST NOT auto-merge!
	fo.nextResult = auth.OAuthIdentityResult{
		Subject:       "google-sub-attacker",
		Email:         "admin@example.com",
		DisplayName:   "Attacker",
		SuggestedUser: "attacker",
	}
	startRes, err := svc.StartOAuth(ctx, service.OAuthStartInput{
		Provider: model.OAuthProviderGoogle,
		Mode:     "login",
	}, nil)
	if err != nil {
		t.Fatalf("StartOAuth login failed: %v", err)
	}
	// Extract state param from fake URL
	stateParam := extractQueryParam(t, startRes.AuthURL, "state")
	cbRes := svc.HandleOAuthCallback(ctx, model.OAuthProviderGoogle, "fake-code", stateParam, startRes.StateCookie, nil, meta)
	if cbRes.SessionToken != "" || cbRes.RedirectURL != "/login?error=oauth_not_linked" {
		t.Fatalf("SECURITY VIOLATION: unlinked OAuth with matching admin email must be rejected, got %+v", cbRes)
	}

	// Verify explicit binding by logged-in admin works, and then login succeeds
	adminPrincipal, err := svc.AuthenticateSession(ctx, initRes.SessionToken)
	if err != nil {
		t.Fatalf("AuthenticateSession failed: %v", err)
	}
	fo.nextResult = auth.OAuthIdentityResult{
		Subject:       "google-sub-real-admin",
		Email:         "admin@example.com",
		DisplayName:   "Root Admin",
		SuggestedUser: "admin",
	}
	bindStart, err := svc.StartOAuth(ctx, service.OAuthStartInput{
		Provider: model.OAuthProviderGoogle,
		Mode:     "bind",
	}, &adminPrincipal)
	if err != nil {
		t.Fatalf("StartOAuth bind failed: %v", err)
	}
	bindCB := svc.HandleOAuthCallback(ctx, model.OAuthProviderGoogle, "code2", extractQueryParam(t, bindStart.AuthURL, "state"), bindStart.StateCookie, &adminPrincipal, meta)
	if bindCB.RedirectURL != "/settings?oauth=bound" {
		t.Fatalf("expected bind redirect, got %+v", bindCB)
	}

	// Now login with bound (google, google-sub-real-admin) succeeds
	loginStart, err := svc.StartOAuth(ctx, service.OAuthStartInput{
		Provider: model.OAuthProviderGoogle,
		Mode:     "login",
	}, nil)
	if err != nil {
		t.Fatalf("StartOAuth bound login failed: %v", err)
	}
	loginCB := svc.HandleOAuthCallback(ctx, model.OAuthProviderGoogle, "code3", extractQueryParam(t, loginStart.AuthURL, "state"), loginStart.StateCookie, nil, meta)
	if loginCB.SessionToken == "" || loginCB.RedirectURL != "/" {
		t.Fatalf("bound OAuth login failed: %+v", loginCB)
	}

	// Invite lifecycle: Global Admin creates one-time invite -> Bob registers via OAuth invite -> cannot reuse invite!
	invRes, err := svc.CreateInvite(ctx, adminPrincipal, "Invite for Bob", nil, meta)
	if err != nil {
		t.Fatalf("CreateInvite failed: %v", err)
	}
	fo.nextResult = auth.OAuthIdentityResult{
		Subject:       "google-sub-bob",
		Email:         "bob@example.com",
		DisplayName:   "Bob",
		SuggestedUser: "bob",
	}
	invStart, err := svc.StartOAuth(ctx, service.OAuthStartInput{
		Provider:    model.OAuthProviderGoogle,
		Mode:        "invite",
		InviteToken: invRes.Token,
		RedirectTo:  "/tasks",
	}, nil)
	if err != nil {
		t.Fatalf("StartOAuth invite failed: %v", err)
	}
	invCB := svc.HandleOAuthCallback(ctx, model.OAuthProviderGoogle, "code4", extractQueryParam(t, invStart.AuthURL, "state"), invStart.StateCookie, nil, meta)
	if invCB.SessionToken == "" || invCB.RedirectURL != "/tasks" {
		t.Fatalf("OAuth invite registration failed or ignored redirect_to: %+v", invCB)
	}

	// Unknown invite token on RegisterByInvite must return 404 INVITE_INVALID (matching ValidateInvite)
	_, _, err = svc.RegisterByInvite(ctx, service.RegisterByInviteInput{
		Token:       "flow_inv_does_not_exist",
		Username:    "ghost",
		DisplayName: "Ghost",
		Password:    "StrongPass123!",
	}, meta)
	assertAppErrCode(t, err, http.StatusNotFound, service.CodeInviteInvalid)

	// Case-insensitive username and email uniqueness collisions must return 409 CONFLICT
	invCase, err := svc.CreateInvite(ctx, adminPrincipal, "Case collision check", nil, meta)
	if err != nil {
		t.Fatalf("CreateInvite case check: %v", err)
	}
	_, _, err = svc.RegisterByInvite(ctx, service.RegisterByInviteInput{
		Token:       invCase.Token,
		Username:    "Admin", // collides case-insensitively with "admin"
		DisplayName: "Upper Admin",
		Password:    "StrongPass123!",
	}, meta)
	assertAppErrCode(t, err, http.StatusConflict, service.CodeConflict)

	upperAdminEmail := "ADMIN@EXAMPLE.COM"
	_, _, err = svc.RegisterByInvite(ctx, service.RegisterByInviteInput{
		Token:       invCase.Token,
		Username:    "other_user",
		DisplayName: "Other User",
		Email:       &upperAdminEmail, // collides case-insensitively with "admin@example.com"
		Password:    "StrongPass123!",
	}, meta)
	assertAppErrCode(t, err, http.StatusConflict, service.CodeConflict)

	// Provider ?error=... callback preserves mode-specific redirect target when state cookie is valid
	bindErrRes := svc.HandleOAuthProviderError(ctx, model.OAuthProviderGoogle, bindStart.StateCookie, "access_denied", meta)
	if bindErrRes.RedirectURL != "/settings?oauth=oauth_failed" {
		t.Fatalf("expected bind provider error redirect /settings?oauth=oauth_failed, got %q", bindErrRes.RedirectURL)
	}
	invErrRes := svc.HandleOAuthProviderError(ctx, model.OAuthProviderGoogle, invStart.StateCookie, "access_denied", meta)
	if invErrRes.RedirectURL != "/invite/"+invRes.Token+"?error=oauth_failed" {
		t.Fatalf("expected invite provider error redirect, got %q", invErrRes.RedirectURL)
	}

	// Invite is now consumed -> validate returns 410 INVITE_USED
	_, err = svc.ValidateInvite(ctx, invRes.Token)
	assertAppErrCode(t, err, http.StatusGone, service.CodeInviteUsed)

	// Bob has no password and 1 OAuth identity -> cannot unlink his only auth method!
	bobP, err := svc.AuthenticateSession(ctx, invCB.SessionToken)
	if err != nil {
		t.Fatalf("AuthenticateSession bob failed: %v", err)
	}
	bobMe, err := svc.GetMe(ctx, bobP)
	if err != nil || len(bobMe.OAuthIdentities) != 1 {
		t.Fatalf("expected 1 oauth identity for bob, got %+v err=%v", bobMe, err)
	}
	err = svc.UnlinkOAuthIdentity(ctx, bobP, bobMe.OAuthIdentities[0].ID, meta)
	assertAppErrCode(t, err, http.StatusConflict, service.CodeLastAuthMethod)

	// Bob sets a local password (no current_password required since he had none), then unlinking succeeds
	if err := svc.ChangePassword(ctx, bobP, "", "BobNewPassword99!", meta); err != nil {
		t.Fatalf("Bob set initial password failed: %v", err)
	}
	if err := svc.UnlinkOAuthIdentity(ctx, bobP, bobMe.OAuthIdentities[0].ID, meta); err != nil {
		t.Fatalf("Bob unlink after setting password failed: %v", err)
	}

	// Audit logs recorded for security events
	logs, err := svc.ListAuditLogs(ctx, adminPrincipal, 50, 0)
	if err != nil || len(logs) < 5 {
		t.Fatalf("expected security audit logs, got count=%d err=%v", len(logs), err)
	}
}

func TestOrgHierarchyAdminHandoverAndAgentDisableScope(t *testing.T) {
	ctx := context.Background()
	svc, _ := newTestService(t)
	meta := service.RequestMeta{IPAddress: "127.0.0.1"}

	initRes, err := svc.InitializeInstance(ctx, service.SetupInitInput{
		Username:    "admin",
		DisplayName: "Global Admin",
		Password:    "AdminPass123!",
	}, meta)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	adminP, _ := svc.AuthenticateSession(ctx, initRes.SessionToken)

	// Create invites and register Alice (Team Admin) and Bob (Member / Project Admin)
	registerUser := func(username, display string) service.Principal {
		inv, err := svc.CreateInvite(ctx, adminP, display, nil, meta)
		if err != nil {
			t.Fatalf("CreateInvite %s: %v", username, err)
		}
		_, tok, err := svc.RegisterByInvite(ctx, service.RegisterByInviteInput{
			Token:       inv.Token,
			Username:    username,
			DisplayName: display,
			Password:    "MemberPass123!",
		}, meta)
		if err != nil {
			t.Fatalf("RegisterByInvite %s: %v", username, err)
		}
		p, err := svc.AuthenticateSession(ctx, tok)
		if err != nil {
			t.Fatalf("AuthenticateSession %s: %v", username, err)
		}
		return p
	}

	aliceP := registerUser("alice", "Alice")
	bobP := registerUser("bob", "Bob")

	// Non-global-admin cannot create invites or teams
	_, err = svc.CreateInvite(ctx, aliceP, "nope", nil, meta)
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)
	_, err = svc.CreateTeam(ctx, aliceP, service.CreateTeamInput{Name: "Nope"}, meta)
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)

	// Global Admin creates team with Alice as Team Admin
	aliceID := aliceP.Account.ID
	team, err := svc.CreateTeam(ctx, adminP, service.CreateTeamInput{
		Name:           "Core Team",
		Timezone:       "Asia/Shanghai",
		AdminAccountID: &aliceID,
	}, meta)
	if err != nil {
		t.Fatalf("CreateTeam: %v", err)
	}

	// Alice updates timezone (allowed), cannot reassign Team Admin (Global Admin only!)
	tz := "America/New_York"
	if _, err := svc.UpdateTeam(ctx, aliceP, team.ID, service.UpdateTeamInput{Timezone: &tz}, meta); err != nil {
		t.Fatalf("Team Admin should update timezone: %v", err)
	}
	bobID := bobP.Account.ID
	_, err = svc.UpdateTeam(ctx, aliceP, team.ID, service.UpdateTeamInput{AdminAccountID: &bobID}, meta)
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)

	// Cannot create project with Bob as admin before Bob is a team member
	_, err = svc.CreateProject(ctx, aliceP, team.ID, service.CreateProjectInput{
		Name:           "Alpha",
		AdminAccountID: &bobID,
	}, meta)
	assertAppErrCode(t, err, http.StatusUnprocessableEntity, service.CodeNotTeamMember)

	// Add Bob to team -> create project with Bob as Project Admin
	if _, err := svc.AddTeamMember(ctx, aliceP, team.ID, bobID, meta); err != nil {
		t.Fatalf("AddTeamMember bob: %v", err)
	}
	proj, err := svc.CreateProject(ctx, aliceP, team.ID, service.CreateProjectInput{
		Name:           "Alpha",
		AdminAccountID: &bobID,
	}, meta)
	if err != nil {
		t.Fatalf("CreateProject: %v", err)
	}

	// Cannot remove active Project Admin (Bob) from project or team until replaced!
	err = svc.RemoveProjectMember(ctx, aliceP, proj.ID, bobID, meta)
	assertAppErrCode(t, err, http.StatusConflict, service.CodeAdminHandoverRequired)
	err = svc.RemoveTeamMember(ctx, aliceP, team.ID, bobID, meta)
	assertAppErrCode(t, err, http.StatusConflict, service.CodeAdminHandoverRequired)

	// Cannot disable active Team Admin (Alice) globally until replaced!
	_, err = svc.UpdateAccountStatus(ctx, adminP, aliceID, model.AccountStatusDisabled, meta)
	assertAppErrCode(t, err, http.StatusConflict, service.CodeAdminHandoverRequired)

	// Bob creates his own Agent -> Alice (Team Admin) adds Bob's Agent to team & project
	agentRec, err := svc.CreateAgent(ctx, bobP, service.CreateAgentInput{
		Username:    "bob_bot",
		DisplayName: "Bob Coder Agent",
	}, meta)
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}
	if _, err := svc.AddTeamMember(ctx, aliceP, team.ID, agentRec.Account.ID, meta); err != nil {
		t.Fatalf("AddTeamMember agent: %v", err)
	}
	if _, err := svc.AddProjectMember(ctx, bobP, proj.ID, agentRec.Account.ID, meta); err != nil {
		t.Fatalf("AddProjectMember agent: %v", err)
	}

	// Issue Bearer token for Bob's Agent and verify authentication works
	tokDTO, plainTok, err := svc.CreateAgentToken(ctx, bobP, agentRec.Account.ID, "MCP token", nil, meta)
	if err != nil || !strings.HasPrefix(plainTok, auth.PrefixAgentToken) {
		t.Fatalf("CreateAgentToken failed: tok=%+v err=%v", tokDTO, err)
	}
	agentP, err := svc.AuthenticateBearer(ctx, plainTok)
	if err != nil || agentP.Account.ID != agentRec.Account.ID {
		t.Fatalf("AuthenticateBearer failed: %+v err=%v", agentP, err)
	}

	// CRITICAL PRD RULE: Team Admin (Alice) CANNOT globally disable Bob's Agent!
	_, err = svc.DisableAgent(ctx, aliceP, agentRec.Account.ID, meta)
	assertAppErrCode(t, err, http.StatusForbidden, service.CodeForbidden)

	// Team Admin (Alice) CAN remove Bob's Agent from Alice's team (only revoking team/project access; Agent stays globally active!)
	if err := svc.RemoveTeamMember(ctx, aliceP, team.ID, agentRec.Account.ID, meta); err != nil {
		t.Fatalf("Team Admin should remove agent from team: %v", err)
	}
	// Agent token still authenticates globally because Agent is still active!
	if _, err := svc.AuthenticateBearer(ctx, plainTok); err != nil {
		t.Fatalf("agent removed from one team must remain globally active: %v", err)
	}

	// Agent owner (Bob) CAN globally disable his own Agent -> token immediately stops working!
	disabled, err := svc.DisableAgent(ctx, bobP, agentRec.Account.ID, meta)
	if err != nil || disabled.Account.Status != model.AccountStatusDisabled {
		t.Fatalf("owner DisableAgent failed: %+v err=%v", disabled, err)
	}
	if _, err := svc.AuthenticateBearer(ctx, plainTok); err == nil {
		t.Fatalf("disabled agent bearer token must immediately be rejected")
	}
}

func extractQueryParam(t *testing.T, rawURL, key string) string {
	t.Helper()
	parts := strings.SplitN(rawURL, "?", 2)
	if len(parts) != 2 {
		t.Fatalf("no query in %s", rawURL)
	}
	for _, kv := range strings.Split(parts[1], "&") {
		pair := strings.SplitN(kv, "=", 2)
		if len(pair) == 2 && pair[0] == key {
			return pair[1]
		}
	}
	t.Fatalf("missing param %s in %s", key, rawURL)
	return ""
}
