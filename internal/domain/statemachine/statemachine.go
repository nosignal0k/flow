package statemachine

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/nosignal0k/flow/internal/domain/model"
)

var (
	ErrInvalidTransition          = errors.New("invalid task state transition")
	ErrInvalidDateRange           = errors.New("planned due date must not be earlier than planned start date")
	ErrStartDateLocked            = errors.New("planned start date is locked after task has started")
	ErrAcceptanceCriteriaRequired = errors.New("acceptance criteria must be filled before requesting review")
	ErrDeliverySummaryRequired    = errors.New("delivery summary is required when requesting review")
	ErrRejectReasonRequired       = errors.New("reject reason is required when rejecting review")
	ErrMissingPausedFromStatus    = errors.New("paused task is missing paused_from_status")
)

// CreateInput captures the fields needed to compute initial state on task creation.
type CreateInput struct {
	PlannedStartDate model.Date
	PlannedDueDate   model.Date
	Today            model.Date // Current natural date in the team's timezone
	CreatorID        uuid.UUID
	OwnerID          uuid.UUID
}

// CreateResult describes the initial task state and assignment notice requirement.
type CreateResult struct {
	Status               model.TaskStatus
	StartLocked          bool
	SendAssignmentNotice bool
	InitialAssignAcked   bool
}

// InitTask computes the initial state of a newly created task.
func InitTask(in CreateInput) (CreateResult, error) {
	if in.PlannedStartDate.IsZero() || in.PlannedDueDate.IsZero() || in.Today.IsZero() {
		return CreateResult{}, fmt.Errorf("%w: start, due, and today dates are required", ErrInvalidDateRange)
	}
	if in.PlannedDueDate.Before(in.PlannedStartDate) {
		return CreateResult{}, ErrInvalidDateRange
	}

	selfAssigned := in.CreatorID == in.OwnerID
	res := CreateResult{
		SendAssignmentNotice: !selfAssigned,
		InitialAssignAcked:   selfAssigned,
	}
	if !in.PlannedStartDate.After(in.Today) {
		res.Status = model.TaskStatusInProgress
		res.StartLocked = true
	} else {
		res.Status = model.TaskStatusUnstarted
		res.StartLocked = false
	}
	return res, nil
}

// Snapshot represents the minimal state machine view of an existing task.
type Snapshot struct {
	Status             model.TaskStatus
	PausedFromStatus   *model.TaskStatus
	PlannedStartDate   model.Date
	PlannedDueDate     model.Date
	StartLocked        bool
	AcceptanceCriteria string
	CreatorID          uuid.UUID
	OwnerID            uuid.UUID
	InitialAssignAcked bool
}

// AutoStartResult is returned when an unstarted task reaches its planned start date.
type AutoStartResult struct {
	Changed     bool
	Status      model.TaskStatus
	StartLocked bool
}

// AutoStart checks whether an unstarted task should automatically transition to in_progress on today.
func AutoStart(s Snapshot, today model.Date) (AutoStartResult, error) {
	if s.Status != model.TaskStatusUnstarted {
		return AutoStartResult{Changed: false, Status: s.Status, StartLocked: s.StartLocked}, nil
	}
	if !s.PlannedStartDate.After(today) {
		return AutoStartResult{
			Changed:     true,
			Status:      model.TaskStatusInProgress,
			StartLocked: true,
		}, nil
	}
	return AutoStartResult{Changed: false, Status: s.Status, StartLocked: s.StartLocked}, nil
}

// UpdateStartDateResult captures the effect of updating planned_start_date before start.
type UpdateStartDateResult struct {
	PlannedStartDate model.Date
	Status           model.TaskStatus
	StartLocked      bool
	StartedNow       bool
}

// UpdateStartDate validates and computes the state after changing planned_start_date.
// Role-level authorization (creator arbitrary vs owner/participant earlier-only) is enforced by PolicyEngine.
func UpdateStartDate(s Snapshot, newStart, today model.Date) (UpdateStartDateResult, error) {
	if s.StartLocked || s.Status != model.TaskStatusUnstarted {
		return UpdateStartDateResult{}, ErrStartDateLocked
	}
	if newStart.IsZero() || today.IsZero() {
		return UpdateStartDateResult{}, ErrInvalidDateRange
	}
	if s.PlannedDueDate.Before(newStart) {
		return UpdateStartDateResult{}, ErrInvalidDateRange
	}
	if !newStart.After(today) {
		return UpdateStartDateResult{
			PlannedStartDate: newStart,
			Status:           model.TaskStatusInProgress,
			StartLocked:      true,
			StartedNow:       true,
		}, nil
	}
	return UpdateStartDateResult{
		PlannedStartDate: newStart,
		Status:           model.TaskStatusUnstarted,
		StartLocked:      false,
		StartedNow:       false,
	}, nil
}

// TransitionResult describes the new state and required side effects of a state transition.
type TransitionResult struct {
	Status               model.TaskStatus
	PausedFromStatus     *model.TaskStatus
	StartLocked          bool
	ExpirePendingInbox   bool
	ExpireReason         string
	OpenPauseInterval    bool
	ClosePauseInterval   bool
	ReissueAssignNotice  bool
	ReissueReviewRequest bool
	AutoStartedOnResume  bool
	SetCompletedAt       bool
	SetCancelledAt       bool
}

// RequestReview transitions in_progress -> pending_review.
func RequestReview(s Snapshot, deliverySummary string) (TransitionResult, error) {
	if s.Status != model.TaskStatusInProgress {
		return TransitionResult{}, fmt.Errorf("%w: cannot request review from %s", ErrInvalidTransition, s.Status)
	}
	if strings.TrimSpace(s.AcceptanceCriteria) == "" {
		return TransitionResult{}, ErrAcceptanceCriteriaRequired
	}
	if strings.TrimSpace(deliverySummary) == "" {
		return TransitionResult{}, ErrDeliverySummaryRequired
	}
	return TransitionResult{
		Status:      model.TaskStatusPendingReview,
		StartLocked: s.StartLocked,
	}, nil
}

// ApproveReview transitions pending_review -> completed.
func ApproveReview(s Snapshot) (TransitionResult, error) {
	if s.Status != model.TaskStatusPendingReview {
		return TransitionResult{}, fmt.Errorf("%w: cannot approve review from %s", ErrInvalidTransition, s.Status)
	}
	return TransitionResult{
		Status:             model.TaskStatusCompleted,
		StartLocked:        s.StartLocked,
		ExpirePendingInbox: true,
		ExpireReason:       "completed",
		SetCompletedAt:     true,
	}, nil
}

// RejectReview transitions pending_review -> in_progress.
func RejectReview(s Snapshot, reason string) (TransitionResult, error) {
	if s.Status != model.TaskStatusPendingReview {
		return TransitionResult{}, fmt.Errorf("%w: cannot reject review from %s", ErrInvalidTransition, s.Status)
	}
	if strings.TrimSpace(reason) == "" {
		return TransitionResult{}, ErrRejectReasonRequired
	}
	return TransitionResult{
		Status:      model.TaskStatusInProgress,
		StartLocked: s.StartLocked,
	}, nil
}

// DirectComplete transitions unstarted | in_progress | pending_review -> completed (Creator only).
func DirectComplete(s Snapshot) (TransitionResult, error) {
	switch s.Status {
	case model.TaskStatusUnstarted, model.TaskStatusInProgress, model.TaskStatusPendingReview:
		return TransitionResult{
			Status:             model.TaskStatusCompleted,
			StartLocked:        s.StartLocked,
			ExpirePendingInbox: true,
			ExpireReason:       "completed",
			SetCompletedAt:     true,
		}, nil
	default:
		return TransitionResult{}, fmt.Errorf("%w: cannot directly complete from %s", ErrInvalidTransition, s.Status)
	}
}

// Pause transitions unstarted | in_progress | pending_review -> paused (Creator only).
func Pause(s Snapshot) (TransitionResult, error) {
	switch s.Status {
	case model.TaskStatusUnstarted, model.TaskStatusInProgress, model.TaskStatusPendingReview:
		from := s.Status
		return TransitionResult{
			Status:             model.TaskStatusPaused,
			PausedFromStatus:   &from,
			StartLocked:        s.StartLocked,
			ExpirePendingInbox: true,
			ExpireReason:       "paused",
			OpenPauseInterval:  true,
		}, nil
	default:
		return TransitionResult{}, fmt.Errorf("%w: cannot pause from %s", ErrInvalidTransition, s.Status)
	}
}

// Resume transitions paused -> unstarted | in_progress | pending_review according to paused_from_status and today.
// Planned due date (DDL) is never auto-extended.
func Resume(s Snapshot, today model.Date) (TransitionResult, error) {
	if s.Status != model.TaskStatusPaused {
		return TransitionResult{}, fmt.Errorf("%w: cannot resume from %s", ErrInvalidTransition, s.Status)
	}
	if s.PausedFromStatus == nil {
		return TransitionResult{}, ErrMissingPausedFromStatus
	}

	switch *s.PausedFromStatus {
	case model.TaskStatusUnstarted:
		needAssignReissue := !s.InitialAssignAcked && s.CreatorID != s.OwnerID
		if !s.PlannedStartDate.After(today) {
			return TransitionResult{
				Status:              model.TaskStatusInProgress,
				PausedFromStatus:    nil,
				StartLocked:         true,
				ClosePauseInterval:  true,
				AutoStartedOnResume: true,
				ReissueAssignNotice: needAssignReissue,
			}, nil
		}
		return TransitionResult{
			Status:              model.TaskStatusUnstarted,
			PausedFromStatus:    nil,
			StartLocked:         false,
			ClosePauseInterval:  true,
			ReissueAssignNotice: needAssignReissue,
		}, nil

	case model.TaskStatusInProgress:
		return TransitionResult{
			Status:             model.TaskStatusInProgress,
			PausedFromStatus:   nil,
			StartLocked:        true,
			ClosePauseInterval: true,
		}, nil

	case model.TaskStatusPendingReview:
		return TransitionResult{
			Status:               model.TaskStatusPendingReview,
			PausedFromStatus:     nil,
			StartLocked:          true,
			ClosePauseInterval:   true,
			ReissueReviewRequest: true,
		}, nil

	default:
		return TransitionResult{}, fmt.Errorf("%w: invalid paused_from_status %s", ErrInvalidTransition, *s.PausedFromStatus)
	}
}

// Cancel transitions unstarted | in_progress | pending_review | paused -> cancelled (Creator only).
func Cancel(s Snapshot) (TransitionResult, error) {
	switch s.Status {
	case model.TaskStatusUnstarted, model.TaskStatusInProgress, model.TaskStatusPendingReview, model.TaskStatusPaused:
		return TransitionResult{
			Status:             model.TaskStatusCancelled,
			PausedFromStatus:   nil,
			StartLocked:        s.StartLocked,
			ExpirePendingInbox: true,
			ExpireReason:       "cancelled",
			ClosePauseInterval: s.Status == model.TaskStatusPaused,
			SetCancelledAt:     true,
		}, nil
	default:
		return TransitionResult{}, fmt.Errorf("%w: cannot cancel from %s", ErrInvalidTransition, s.Status)
	}
}

// CanTransition reports whether a direct status transition from -> to is permitted by the 6-state machine.
func CanTransition(from, to model.TaskStatus) bool {
	switch from {
	case model.TaskStatusUnstarted:
		return to == model.TaskStatusInProgress || to == model.TaskStatusCompleted || to == model.TaskStatusPaused || to == model.TaskStatusCancelled
	case model.TaskStatusInProgress:
		return to == model.TaskStatusPendingReview || to == model.TaskStatusCompleted || to == model.TaskStatusPaused || to == model.TaskStatusCancelled
	case model.TaskStatusPendingReview:
		return to == model.TaskStatusInProgress || to == model.TaskStatusCompleted || to == model.TaskStatusPaused || to == model.TaskStatusCancelled
	case model.TaskStatusPaused:
		return to == model.TaskStatusUnstarted || to == model.TaskStatusInProgress || to == model.TaskStatusPendingReview || to == model.TaskStatusCancelled
	case model.TaskStatusCompleted, model.TaskStatusCancelled:
		return false
	default:
		return false
	}
}
