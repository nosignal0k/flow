import type { TFunction } from 'i18next';
import { isApiError } from '@/api/client';

export function formatApiError(error: unknown, t: TFunction): string {
  if (isApiError(error)) {
    switch (error.code) {
      case 'INVITE_USED':
        return t('invite.invalidReasonUsed');
      case 'INVITE_EXPIRED':
        return t('invite.invalidReasonExpired');
      case 'INVITE_REVOKED':
        return t('invite.invalidReasonRevoked');
      case 'INVITE_INVALID':
        return t('invite.invalidReasonNotFound');
      case 'OAUTH_NOT_LINKED':
        return t('auth.oauthNotLinked');
      case 'OAUTH_CONFLICT':
        return t('auth.oauthConflict');
      case 'LAST_AUTH_METHOD':
        return t('auth.lastAuthMethod');
      case 'RATE_LIMITED':
        return t('auth.rateLimited');
      case 'NOT_TEAM_MEMBER':
        return t('auth.notTeamMember');
      case 'ADMIN_HANDOVER_REQUIRED':
        return t('auth.adminHandoverRequired');
      case 'INVALID_TRANSITION':
        return t('tasks.errors.invalidTransition');
      case 'START_DATE_LOCKED':
        return t('tasks.errors.startDateLocked');
      case 'START_DATE_ADVANCE_ONLY':
        return t('tasks.errors.startDateAdvanceOnly');
      case 'TASK_TERMINAL':
        return t('tasks.errors.taskTerminal');
      case 'NOT_PROJECT_MEMBER':
        return t('tasks.errors.notProjectMember');
      case 'TASK_PAUSED':
        return t('inbox.errors.taskPaused');
      case 'RECALL_BLOCKED':
        return t('inbox.errors.recallBlocked');
      case 'INBOX_ITEM_CLOSED':
        return t('inbox.errors.itemClosed');
      case 'HANDOVER_PENDING':
        return t('inbox.errors.handoverPending');
      case 'MENTION_NOT_ALLOWED':
        return t('inbox.errors.mentionNotAllowed');
      case 'AGENT_MENTION_RATE_LIMITED':
        return t('inbox.errors.agentMentionRateLimited');
      case 'WEBHOOK_URL_BLOCKED':
        return t('settings.webhooks.urlBlockedError');
      case 'INVALID_CREDENTIALS':
        return t('auth.invalidCredentials');
      case 'INSTANCE_ALREADY_INITIALIZED':
        return t('setup.errors.alreadyInitialized');
      case 'BACKUP_INVALID':
        return t('setup.errors.backupInvalid');
      case 'BACKUP_CHECKSUM_MISMATCH':
        return t('setup.errors.backupChecksumMismatch');
      case 'BACKUP_REDACTED_NOT_RESTORABLE':
        return t('setup.errors.backupRedacted');
      case 'BACKUP_VERSION_UNSUPPORTED':
        return t('setup.errors.backupVersionUnsupported');
      case 'BACKUP_TOO_LARGE':
        return t('setup.errors.backupTooLarge');
      default:
        break;
    }

    if (error.errors && error.errors.length > 0) {
      const details = error.errors.map((e) => e.message).filter(Boolean);
      if (details.length > 0) {
        return details.join('; ');
      }
    }

    if (error.detail) {
      return error.detail;
    }
    if (error.title) {
      return error.title;
    }
  }

  if (error instanceof Error && error.message) {
    return error.message;
  }

  return t('common.unexpectedError');
}

export function formatOAuthQueryError(code: string, t: TFunction): string {
  const normalized = code.toLowerCase();
  switch (normalized) {
    case 'oauth_not_linked':
      return t('auth.oauthNotLinked');
    case 'oauth_conflict':
    case 'conflict':
      return t('auth.oauthConflict');
    case 'oauth_failed':
    case 'error':
      return t('auth.oauthFailed');
    case 'account_disabled':
      return t('auth.accountDisabled');
    case 'username_conflict':
      return t('auth.usernameConflict');
    case 'invite_used':
      return t('invite.invalidReasonUsed');
    case 'invite_expired':
      return t('invite.invalidReasonExpired');
    case 'invite_revoked':
      return t('invite.invalidReasonRevoked');
    case 'invite_invalid':
      return t('invite.invalidReasonNotFound');
    default:
      return code;
  }
}
