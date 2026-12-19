package statemachine

import (
	"errors"
	"testing"

	"github.com/nosignal0k/flow/internal/domain/model"
)

func ptrStatus(s model.TaskStatus) *model.TaskStatus { return &s }

func TestInitTask(t *testing.T) {
	creator := model.NewID()
	owner := model.NewID()
	today := model.MustParseDate("2026-12-19")

	tests := []struct {
		name             string
		in               CreateInput
		wantStatus       model.TaskStatus
		wantStartLocked  bool
		wantAssignNotice bool
		wantInitialAcked bool
		wantErr          error
	}{
		{
			name: "future start date starts unstarted with assign notice",
			in: CreateInput{
				PlannedStartDate: model.MustParseDate("2026-12-20"),
				PlannedDueDate:   model.MustParseDate("2026-12-25"),
				Today:            today,
				CreatorID:        creator,
				OwnerID:          owner,
			},
			wantStatus:       model.TaskStatusUnstarted,
			wantStartLocked:  false,
			wantAssignNotice: true,
			wantInitialAcked: false,
		},
		{
			name: "start date equals today starts in_progress and locked",
			in: CreateInput{
				PlannedStartDate: today,
				PlannedDueDate:   model.MustParseDate("2026-12-25"),
				Today:            today,
				CreatorID:        creator,
				OwnerID:          owner,
			},
			wantStatus:       model.TaskStatusInProgress,
			wantStartLocked:  true,
			wantAssignNotice: true,
			wantInitialAcked: false,
		},
		{
			name: "start date in past starts in_progress and self-assigned skips notice",
			in: CreateInput{
				PlannedStartDate: model.MustParseDate("2026-12-15"),
				PlannedDueDate:   model.MustParseDate("2026-12-25"),
				Today:            today,
				CreatorID:        creator,
				OwnerID:          creator,
			},
			wantStatus:       model.TaskStatusInProgress,
			wantStartLocked:  true,
			wantAssignNotice: false,
			wantInitialAcked: true,
		},
		{
			name: "due date equals start date is valid",
			in: CreateInput{
				PlannedStartDate: today,
				PlannedDueDate:   today,
				Today:            today,
				CreatorID:        creator,
				OwnerID:          creator,
			},
			wantStatus:       model.TaskStatusInProgress,
			wantStartLocked:  true,
			wantAssignNotice: false,
			wantInitialAcked: true,
		},
		{
			name: "due date earlier than start date fails",
			in: CreateInput{
				PlannedStartDate: model.MustParseDate("2026-12-20"),
				PlannedDueDate:   model.MustParseDate("2026-12-19"),
				Today:            today,
				CreatorID:        creator,
				OwnerID:          owner,
			},
			wantErr: ErrInvalidDateRange,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := InitTask(tc.in)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected error %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Status != tc.wantStatus || got.StartLocked != tc.wantStartLocked ||
				got.SendAssignmentNotice != tc.wantAssignNotice || got.InitialAssignAcked != tc.wantInitialAcked {
				t.Fatalf("got %+v, want status=%s locked=%v notice=%v acked=%v",
					got, tc.wantStatus, tc.wantStartLocked, tc.wantAssignNotice, tc.wantInitialAcked)
			}
		})
	}
}

func TestAutoStartAndUpdateStartDate(t *testing.T) {
	today := model.MustParseDate("2026-12-19")
	snap := Snapshot{
		Status:           model.TaskStatusUnstarted,
		PlannedStartDate: model.MustParseDate("2026-12-21"),
		PlannedDueDate:   model.MustParseDate("2026-12-25"),
		StartLocked:      false,
	}

	// Not yet start date
	res, err := AutoStart(snap, today)
	if err != nil || res.Changed || res.Status != model.TaskStatusUnstarted || res.StartLocked {
		t.Fatalf("unexpected AutoStart before start: res=%+v err=%v", res, err)
	}

	// Reaches planned start date
	res, err = AutoStart(snap, model.MustParseDate("2026-12-21"))
	if err != nil || !res.Changed || res.Status != model.TaskStatusInProgress || !res.StartLocked {
		t.Fatalf("unexpected AutoStart on start date: res=%+v err=%v", res, err)
	}

	// Move start date earlier but still future -> stays unstarted
	upd, err := UpdateStartDate(snap, model.MustParseDate("2026-12-20"), today)
	if err != nil || upd.StartedNow || upd.Status != model.TaskStatusUnstarted || upd.StartLocked {
		t.Fatalf("unexpected UpdateStartDate future: %+v err=%v", upd, err)
	}

	// Move start date to today -> immediately transitions to in_progress & locks
	upd, err = UpdateStartDate(snap, today, today)
	if err != nil || !upd.StartedNow || upd.Status != model.TaskStatusInProgress || !upd.StartLocked {
		t.Fatalf("unexpected UpdateStartDate today: %+v err=%v", upd, err)
	}

	// Move start date past due date -> rejected
	if _, err := UpdateStartDate(snap, model.MustParseDate("2026-12-26"), today); !errors.Is(err, ErrInvalidDateRange) {
		t.Fatalf("expected ErrInvalidDateRange, got %v", err)
	}

	// Locked task cannot change start date
	locked := snap
	locked.Status = model.TaskStatusInProgress
	locked.StartLocked = true
	if _, err := UpdateStartDate(locked, model.MustParseDate("2026-12-18"), today); !errors.Is(err, ErrStartDateLocked) {
		t.Fatalf("expected ErrStartDateLocked, got %v", err)
	}
}

func TestReviewLifecycle(t *testing.T) {
	inProg := Snapshot{
		Status:             model.TaskStatusInProgress,
		StartLocked:        true,
		AcceptanceCriteria: "All tests green",
	}

	// Missing acceptance criteria fails
	noAC := inProg
	noAC.AcceptanceCriteria = "   "
	if _, err := RequestReview(noAC, "Done"); !errors.Is(err, ErrAcceptanceCriteriaRequired) {
		t.Fatalf("expected ErrAcceptanceCriteriaRequired, got %v", err)
	}

	// Missing delivery summary fails
	if _, err := RequestReview(inProg, "  "); !errors.Is(err, ErrDeliverySummaryRequired) {
		t.Fatalf("expected ErrDeliverySummaryRequired, got %v", err)
	}

	// Request review succeeds
	rev, err := RequestReview(inProg, "PR merged and verified")
	if err != nil || rev.Status != model.TaskStatusPendingReview {
		t.Fatalf("RequestReview failed: %+v err=%v", rev, err)
	}

	// Cannot request review from unstarted or pending_review
	for _, st := range []model.TaskStatus{
		model.TaskStatusUnstarted, model.TaskStatusPendingReview,
		model.TaskStatusPaused, model.TaskStatusCompleted, model.TaskStatusCancelled,
	} {
		s := inProg
		s.Status = st
		if _, err := RequestReview(s, "summary"); !errors.Is(err, ErrInvalidTransition) {
			t.Fatalf("expected ErrInvalidTransition requesting review from %s, got %v", st, err)
		}
	}

	// Reject requires reason
	pending := inProg
	pending.Status = model.TaskStatusPendingReview
	if _, err := RejectReview(pending, ""); !errors.Is(err, ErrRejectReasonRequired) {
		t.Fatalf("expected ErrRejectReasonRequired, got %v", err)
	}
	rej, err := RejectReview(pending, "Missing edge case test")
	if err != nil || rej.Status != model.TaskStatusInProgress {
		t.Fatalf("RejectReview failed: %+v err=%v", rej, err)
	}

	// Approve review completes and expires pending inbox items
	app, err := ApproveReview(pending)
	if err != nil || app.Status != model.TaskStatusCompleted || !app.ExpirePendingInbox || app.ExpireReason != "completed" || !app.SetCompletedAt {
		t.Fatalf("ApproveReview unexpected result: %+v err=%v", app, err)
	}
}

func TestPauseAndResumeRules(t *testing.T) {
	creator := model.NewID()
	owner := model.NewID()
	today := model.MustParseDate("2026-12-19")

	// Pause allowed from unstarted, in_progress, pending_review
	for _, from := range []model.TaskStatus{
		model.TaskStatusUnstarted, model.TaskStatusInProgress, model.TaskStatusPendingReview,
	} {
		res, err := Pause(Snapshot{Status: from, StartLocked: from != model.TaskStatusUnstarted})
		if err != nil {
			t.Fatalf("Pause from %s failed: %v", from, err)
		}
		if res.Status != model.TaskStatusPaused || res.PausedFromStatus == nil || *res.PausedFromStatus != from ||
			!res.ExpirePendingInbox || res.ExpireReason != "paused" || !res.OpenPauseInterval {
			t.Fatalf("unexpected Pause result from %s: %+v", from, res)
		}
	}

	// Pause rejected from paused, completed, cancelled
	for _, from := range []model.TaskStatus{
		model.TaskStatusPaused, model.TaskStatusCompleted, model.TaskStatusCancelled,
	} {
		if _, err := Pause(Snapshot{Status: from}); !errors.Is(err, ErrInvalidTransition) {
			t.Fatalf("expected ErrInvalidTransition pausing from %s, got %v", from, err)
		}
	}

	tests := []struct {
		name              string
		snap              Snapshot
		resumeToday       model.Date
		wantStatus        model.TaskStatus
		wantStartLocked   bool
		wantReissueAssign bool
		wantReissueReview bool
		wantAutoStarted   bool
		wantErr           error
	}{
		{
			name: "resume unstarted before start date with unacked assign reissues notice",
			snap: Snapshot{
				Status:             model.TaskStatusPaused,
				PausedFromStatus:   ptrStatus(model.TaskStatusUnstarted),
				PlannedStartDate:   model.MustParseDate("2026-12-22"),
				CreatorID:          creator,
				OwnerID:            owner,
				InitialAssignAcked: false,
			},
			resumeToday:       today,
			wantStatus:        model.TaskStatusUnstarted,
			wantStartLocked:   false,
			wantReissueAssign: true,
		},
		{
			name: "resume unstarted before start date with already acked assign does not reissue",
			snap: Snapshot{
				Status:             model.TaskStatusPaused,
				PausedFromStatus:   ptrStatus(model.TaskStatusUnstarted),
				PlannedStartDate:   model.MustParseDate("2026-12-22"),
				CreatorID:          creator,
				OwnerID:            owner,
				InitialAssignAcked: true,
			},
			resumeToday:       today,
			wantStatus:        model.TaskStatusUnstarted,
			wantStartLocked:   false,
			wantReissueAssign: false,
		},
		{
			name: "resume unstarted on/after start date auto-starts and locks",
			snap: Snapshot{
				Status:             model.TaskStatusPaused,
				PausedFromStatus:   ptrStatus(model.TaskStatusUnstarted),
				PlannedStartDate:   model.MustParseDate("2026-12-19"),
				CreatorID:          creator,
				OwnerID:            creator,
				InitialAssignAcked: true,
			},
			resumeToday:     today,
			wantStatus:      model.TaskStatusInProgress,
			wantStartLocked: true,
			wantAutoStarted: true,
		},
		{
			name: "resume in_progress stays in_progress without reissuing todos",
			snap: Snapshot{
				Status:           model.TaskStatusPaused,
				PausedFromStatus: ptrStatus(model.TaskStatusInProgress),
				StartLocked:      true,
				CreatorID:        creator,
				OwnerID:          owner,
			},
			resumeToday:     today,
			wantStatus:      model.TaskStatusInProgress,
			wantStartLocked: true,
		},
		{
			name: "resume pending_review stays pending_review and reissues review request",
			snap: Snapshot{
				Status:           model.TaskStatusPaused,
				PausedFromStatus: ptrStatus(model.TaskStatusPendingReview),
				StartLocked:      true,
				CreatorID:        creator,
				OwnerID:          owner,
			},
			resumeToday:       today,
			wantStatus:        model.TaskStatusPendingReview,
			wantStartLocked:   true,
			wantReissueReview: true,
		},
		{
			name: "resume paused without paused_from_status fails",
			snap: Snapshot{
				Status: model.TaskStatusPaused,
			},
			resumeToday: today,
			wantErr:     ErrMissingPausedFromStatus,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Resume(tc.snap, tc.resumeToday)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("expected error %v, got %v", tc.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Status != tc.wantStatus || got.StartLocked != tc.wantStartLocked ||
				got.ReissueAssignNotice != tc.wantReissueAssign || got.ReissueReviewRequest != tc.wantReissueReview ||
				got.AutoStartedOnResume != tc.wantAutoStarted || !got.ClosePauseInterval {
				t.Fatalf("got %+v, want status=%s locked=%v assign=%v review=%v auto=%v",
					got, tc.wantStatus, tc.wantStartLocked, tc.wantReissueAssign, tc.wantReissueReview, tc.wantAutoStarted)
			}
		})
	}
}

func TestDirectCompleteAndCancelAndTransitionMatrix(t *testing.T) {
	// DirectComplete allowed from unstarted, in_progress, pending_review; forbidden from paused, completed, cancelled
	for _, st := range []model.TaskStatus{model.TaskStatusUnstarted, model.TaskStatusInProgress, model.TaskStatusPendingReview} {
		res, err := DirectComplete(Snapshot{Status: st})
		if err != nil || res.Status != model.TaskStatusCompleted || !res.ExpirePendingInbox || !res.SetCompletedAt {
			t.Fatalf("DirectComplete from %s failed: %+v err=%v", st, res, err)
		}
	}
	for _, st := range []model.TaskStatus{model.TaskStatusPaused, model.TaskStatusCompleted, model.TaskStatusCancelled} {
		if _, err := DirectComplete(Snapshot{Status: st}); !errors.Is(err, ErrInvalidTransition) {
			t.Fatalf("expected ErrInvalidTransition DirectComplete from %s, got %v", st, err)
		}
	}

	// Cancel allowed from unstarted, in_progress, pending_review, paused; forbidden from completed, cancelled
	for _, st := range []model.TaskStatus{model.TaskStatusUnstarted, model.TaskStatusInProgress, model.TaskStatusPendingReview, model.TaskStatusPaused} {
		res, err := Cancel(Snapshot{Status: st})
		if err != nil || res.Status != model.TaskStatusCancelled || !res.ExpirePendingInbox || !res.SetCancelledAt {
			t.Fatalf("Cancel from %s failed: %+v err=%v", st, res, err)
		}
		if (st == model.TaskStatusPaused) != res.ClosePauseInterval {
			t.Fatalf("Cancel from %s: ClosePauseInterval=%v", st, res.ClosePauseInterval)
		}
	}
	for _, st := range []model.TaskStatus{model.TaskStatusCompleted, model.TaskStatusCancelled} {
		if _, err := Cancel(Snapshot{Status: st}); !errors.Is(err, ErrInvalidTransition) {
			t.Fatalf("expected ErrInvalidTransition Cancel from %s, got %v", st, err)
		}
	}

	// Exhaustive CanTransition matrix verification
	all := []model.TaskStatus{
		model.TaskStatusUnstarted, model.TaskStatusInProgress, model.TaskStatusPendingReview,
		model.TaskStatusPaused, model.TaskStatusCompleted, model.TaskStatusCancelled,
	}
	allowed := map[[2]model.TaskStatus]bool{
		{model.TaskStatusUnstarted, model.TaskStatusInProgress}:     true,
		{model.TaskStatusUnstarted, model.TaskStatusCompleted}:      true,
		{model.TaskStatusUnstarted, model.TaskStatusPaused}:         true,
		{model.TaskStatusUnstarted, model.TaskStatusCancelled}:      true,
		{model.TaskStatusInProgress, model.TaskStatusPendingReview}: true,
		{model.TaskStatusInProgress, model.TaskStatusCompleted}:     true,
		{model.TaskStatusInProgress, model.TaskStatusPaused}:        true,
		{model.TaskStatusInProgress, model.TaskStatusCancelled}:     true,
		{model.TaskStatusPendingReview, model.TaskStatusInProgress}: true,
		{model.TaskStatusPendingReview, model.TaskStatusCompleted}:  true,
		{model.TaskStatusPendingReview, model.TaskStatusPaused}:     true,
		{model.TaskStatusPendingReview, model.TaskStatusCancelled}:  true,
		{model.TaskStatusPaused, model.TaskStatusUnstarted}:         true,
		{model.TaskStatusPaused, model.TaskStatusInProgress}:        true,
		{model.TaskStatusPaused, model.TaskStatusPendingReview}:     true,
		{model.TaskStatusPaused, model.TaskStatusCancelled}:         true,
	}
	for _, f := range all {
		for _, to := range all {
			want := allowed[[2]model.TaskStatus{f, to}]
			if got := CanTransition(f, to); got != want {
				t.Fatalf("CanTransition(%s -> %s) = %v, want %v", f, to, got, want)
			}
		}
	}
}
