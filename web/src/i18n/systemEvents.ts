import type { TFunction } from 'i18next';

export interface StructuredSystemEvent {
  eventType: string;
  payload?: Record<string, unknown> | null;
  actorName?: string;
}

const KNOWN_ROLES = new Set([
  'owner',
  'creator',
  'creator_owner',
  'participant',
  'observer',
  'admin_readonly',
]);

const KNOWN_STATUSES = new Set([
  'unstarted',
  'in_progress',
  'pending_review',
  'completed',
  'paused',
  'cancelled',
]);

/**
 * Formats structured backend `system_event` codes into the viewer's active language.
 * Ready for M2/M3 Session timeline rendering with instant zh-CN / en-US switching.
 */
export function formatSystemEvent(event: StructuredSystemEvent, t: TFunction): string {
  const rawPayload = event.payload ?? {};
  const params: Record<string, string> = {};

  for (const [key, value] of Object.entries(rawPayload)) {
    if (value === null || value === undefined) {
      continue;
    }
    if (key === 'role' && typeof value === 'string' && KNOWN_ROLES.has(value)) {
      params[key] = t(`roles.${value}`);
      continue;
    }
    if (
      (key === 'to_status' || key === 'from_status' || key === 'status') &&
      typeof value === 'string' &&
      KNOWN_STATUSES.has(value)
    ) {
      params[key] = t(`taskStatus.${value}`);
      continue;
    }
    if (key === 'checked' && typeof value === 'boolean') {
      params.state = value ? t('events.checklistChecked') : t('events.checklistUnchecked');
      continue;
    }
    params[key] = String(value);
  }

  if (!params.actor) {
    params.actor = event.actorName || t('common.system');
  }

  const key = `events.${event.eventType}`;
  const translated = t(key, { ...params, defaultValue: '' });
  if (translated) {
    return translated;
  }

  return t('events.unknown', { eventType: event.eventType });
}
