package service

import (
	"errors"
	"net/http"

	"github.com/nosignal0k/flow/internal/backup"
	"github.com/nosignal0k/flow/internal/domain/policy"
	"github.com/nosignal0k/flow/internal/domain/statemachine"
	"github.com/nosignal0k/flow/internal/store"
)

// Stable machine-readable error codes matching the locked M1/M2 REST API contracts.
const (
	CodeUnauthorized                = "UNAUTHORIZED"
	CodeInvalidCredentials          = "INVALID_CREDENTIALS"
	CodeForbidden                   = "FORBIDDEN"
	CodeNotFound                    = "NOT_FOUND"
	CodeConflict                    = "CONFLICT"
	CodeValidationError             = "VALIDATION_ERROR"
	CodeRateLimited                 = "RATE_LIMITED"
	CodeInstanceAlreadyInitialized  = "INSTANCE_ALREADY_INITIALIZED"
	CodeInstanceNotInitialized      = "INSTANCE_NOT_INITIALIZED"
	CodeInviteInvalid               = "INVITE_INVALID"
	CodeInviteExpired               = "INVITE_EXPIRED"
	CodeInviteUsed                  = "INVITE_USED"
	CodeInviteRevoked               = "INVITE_REVOKED"
	CodeAdminHandoverRequired       = "ADMIN_HANDOVER_REQUIRED"
	CodeNotTeamMember               = "NOT_TEAM_MEMBER"
	CodeNotProjectMember            = "NOT_PROJECT_MEMBER"
	CodeInvalidTransition           = "INVALID_TRANSITION"
	CodeStartDateLocked             = "START_DATE_LOCKED"
	CodeStartDateAdvanceOnly        = "START_DATE_ADVANCE_ONLY"
	CodeTaskTerminal                = "TASK_TERMINAL"
	CodeTaskPaused                  = "TASK_PAUSED"
	CodeRecallBlocked               = "RECALL_BLOCKED"
	CodeInboxItemClosed             = "INBOX_ITEM_CLOSED"
	CodeHandoverPending             = "HANDOVER_PENDING"
	CodeMentionNotAllowed           = "MENTION_NOT_ALLOWED"
	CodeAgentMentionRateLimited     = "AGENT_MENTION_RATE_LIMITED"
	CodeWebhookURLBlocked           = "WEBHOOK_URL_BLOCKED"
	CodeBackupInvalid               = "BACKUP_INVALID"
	CodeBackupChecksumMismatch      = "BACKUP_CHECKSUM_MISMATCH"
	CodeBackupRedactedNotRestorable = "BACKUP_REDACTED_NOT_RESTORABLE"
	CodeBackupVersionUnsupported    = "BACKUP_VERSION_UNSUPPORTED"
	CodeBackupTooLarge              = "BACKUP_TOO_LARGE"
	CodeOAuthNotLinked              = "OAUTH_NOT_LINKED"
	CodeOAuthConflict               = "OAUTH_CONFLICT"
	CodeLastAuthMethod              = "LAST_AUTH_METHOD"
	CodeNotImplemented              = "NOT_IMPLEMENTED"
	CodeInternalError               = "INTERNAL_ERROR"
)

// AppError represents a structured domain/service error mapped directly to RFC 9457 responses.
type AppError struct {
	Status int
	Code   string
	Detail string
	Err    error
}

func (e *AppError) Error() string {
	if e.Detail != "" {
		return e.Detail
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Code
}

func (e *AppError) Unwrap() error { return e.Err }

func newErr(status int, code, detail string) *AppError {
	return &AppError{Status: status, Code: code, Detail: detail}
}

func mapPolicyErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, policy.ErrAccountDisabled):
		return newErr(http.StatusUnauthorized, CodeUnauthorized, "account is disabled")
	case errors.Is(err, policy.ErrNotFound):
		return newErr(http.StatusNotFound, CodeNotFound, "resource not found")
	case errors.Is(err, policy.ErrAdminHandoverRequired):
		return newErr(http.StatusConflict, CodeAdminHandoverRequired, err.Error())
	case errors.Is(err, policy.ErrNotTeamMember):
		return newErr(http.StatusUnprocessableEntity, CodeNotTeamMember, err.Error())
	case errors.Is(err, policy.ErrStartDateLocked):
		return newErr(http.StatusConflict, CodeStartDateLocked, err.Error())
	case errors.Is(err, policy.ErrStartDateAdvanceOnly):
		return newErr(http.StatusForbidden, CodeStartDateAdvanceOnly, err.Error())
	case errors.Is(err, policy.ErrSelfDisableForbidden):
		return newErr(http.StatusConflict, CodeConflict, err.Error())
	case errors.Is(err, policy.ErrForbidden):
		return newErr(http.StatusForbidden, CodeForbidden, "insufficient permissions")
	default:
		return newErr(http.StatusForbidden, CodeForbidden, err.Error())
	}
}

func mapStateMachineErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, statemachine.ErrInvalidDateRange),
		errors.Is(err, statemachine.ErrAcceptanceCriteriaRequired),
		errors.Is(err, statemachine.ErrDeliverySummaryRequired),
		errors.Is(err, statemachine.ErrRejectReasonRequired):
		return newErr(http.StatusUnprocessableEntity, CodeValidationError, err.Error())
	case errors.Is(err, statemachine.ErrStartDateLocked):
		return newErr(http.StatusConflict, CodeStartDateLocked, err.Error())
	case errors.Is(err, statemachine.ErrInvalidTransition),
		errors.Is(err, statemachine.ErrMissingPausedFromStatus):
		return newErr(http.StatusConflict, CodeInvalidTransition, err.Error())
	default:
		return newErr(http.StatusConflict, CodeInvalidTransition, err.Error())
	}
}

func mapStoreErr(err error, notFoundMsg, conflictMsg string) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		return newErr(http.StatusNotFound, CodeNotFound, notFoundMsg)
	case errors.Is(err, store.ErrConflict):
		return newErr(http.StatusConflict, CodeConflict, conflictMsg)
	case errors.Is(err, store.ErrAlreadyInitialized):
		return newErr(http.StatusConflict, CodeInstanceAlreadyInitialized, "instance is already initialized")
	case errors.Is(err, store.ErrInviteUsed):
		return newErr(http.StatusGone, CodeInviteUsed, "invite link has already been used")
	case errors.Is(err, store.ErrInviteRevoked):
		return newErr(http.StatusGone, CodeInviteRevoked, "invite link has been revoked")
	case errors.Is(err, store.ErrInviteExpired):
		return newErr(http.StatusGone, CodeInviteExpired, "invite link has expired")
	case errors.Is(err, store.ErrRecallBlocked):
		return newErr(http.StatusConflict, CodeRecallBlocked, "message has already been handled and cannot be recalled")
	case errors.Is(err, store.ErrInboxItemClosed):
		return newErr(http.StatusConflict, CodeInboxItemClosed, "inbox item is no longer pending")
	case errors.Is(err, store.ErrHandoverPending):
		return newErr(http.StatusConflict, CodeHandoverPending, "a handover request is already pending on this task")
	default:
		return &AppError{Status: http.StatusInternalServerError, Code: CodeInternalError, Detail: "internal server error", Err: err}
	}
}

func mapBackupErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, backup.ErrChecksumMismatch):
		return newErr(http.StatusUnprocessableEntity, CodeBackupChecksumMismatch, err.Error())
	case errors.Is(err, backup.ErrRedactedNotRestorable):
		return newErr(http.StatusUnprocessableEntity, CodeBackupRedactedNotRestorable, err.Error())
	case errors.Is(err, backup.ErrVersionUnsupported):
		return newErr(http.StatusUnprocessableEntity, CodeBackupVersionUnsupported, err.Error())
	case errors.Is(err, backup.ErrInvalidBackup):
		return newErr(http.StatusUnprocessableEntity, CodeBackupInvalid, err.Error())
	default:
		return newErr(http.StatusUnprocessableEntity, CodeBackupInvalid, err.Error())
	}
}
