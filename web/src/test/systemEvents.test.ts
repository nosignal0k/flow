import { describe, expect, it } from 'vitest';
import i18n from '@/i18n';
import enUS from '@/i18n/locales/en-US';
import zhCN from '@/i18n/locales/zh-CN';
import { formatSystemEvent } from '@/i18n/systemEvents';

function collectKeys(obj: Record<string, unknown>, prefix = ''): string[] {
  const keys: string[] = [];
  for (const [key, value] of Object.entries(obj)) {
    const full = prefix ? `${prefix}.${key}` : key;
    if (value && typeof value === 'object' && !Array.isArray(value)) {
      keys.push(...collectKeys(value as Record<string, unknown>, full));
    } else {
      keys.push(full);
    }
  }
  return keys.sort();
}

describe('formatSystemEvent (bilingual)', () => {
  it('formats structured due_date_changed event in zh-CN and en-US', async () => {
    await i18n.changeLanguage('zh-CN');
    const zh = formatSystemEvent(
      {
        eventType: 'task.due_date_changed',
        actorName: '陈明',
        payload: { from: '2026-12-20', to: '2026-12-25' },
      },
      i18n.t,
    );
    expect(zh).toContain('陈明');
    expect(zh).toContain('2026-12-20');
    expect(zh).toContain('2026-12-25');

    await i18n.changeLanguage('en-US');
    const en = formatSystemEvent(
      {
        eventType: 'task.due_date_changed',
        actorName: 'Alex',
        payload: { from: '2026-12-20', to: '2026-12-25' },
      },
      i18n.t,
    );
    expect(en).toBe('Alex changed deadline from 2026-12-20 to 2026-12-25.');
  });

  it('translates nested role, status, and checklist boolean fields', async () => {
    await i18n.changeLanguage('en-US');
    expect(
      formatSystemEvent(
        {
          eventType: 'task.member_added',
          actorName: 'Alex',
          payload: { target: 'Bot-1', role: 'participant' },
        },
        i18n.t,
      ),
    ).toBe('Alex added Bot-1 as Participant.');

    expect(
      formatSystemEvent(
        {
          eventType: 'task.resumed',
          actorName: 'Alex',
          payload: { to_status: 'pending_review' },
        },
        i18n.t,
      ),
    ).toBe('Alex resumed the task (Pending Review).');

    expect(
      formatSystemEvent(
        {
          eventType: 'task.checklist_toggled',
          actorName: 'Alex',
          payload: { title: 'Write tests', checked: true },
        },
        i18n.t,
      ),
    ).toBe('Alex marked "Write tests" as done.');
  });

  it('falls back gracefully on unknown event codes', async () => {
    await i18n.changeLanguage('en-US');
    expect(
      formatSystemEvent({ eventType: 'task.future_event', payload: {} }, i18n.t),
    ).toBe('System event: task.future_event');
  });

  it('maintains 100% key parity between en-US and zh-CN dictionaries', () => {
    expect(collectKeys(zhCN)).toEqual(collectKeys(enUS));
  });

  it('formats all 20 M2 backend system_event codes cleanly in en-US and zh-CN', async () => {
    const m2Events: Array<{ eventType: string; payload: Record<string, unknown> }> = [
      { eventType: 'task.created', payload: {} },
      { eventType: 'task.title_changed', payload: { from: 'Old', to: 'New' } },
      { eventType: 'task.priority_changed', payload: { from: 'P2', to: 'P0' } },
      { eventType: 'task.goal_changed', payload: {} },
      { eventType: 'task.acceptance_criteria_changed', payload: {} },
      { eventType: 'task.start_date_changed', payload: { from: '2026-12-10', to: '2026-12-08' } },
      { eventType: 'task.due_date_changed', payload: { from: '2026-12-18', to: '2026-12-22' } },
      { eventType: 'task.auto_started', payload: {} },
      { eventType: 'task.completed_directly', payload: {} },
      { eventType: 'task.paused', payload: { from_status: 'in_progress' } },
      { eventType: 'task.resumed', payload: { to_status: 'in_progress' } },
      { eventType: 'task.cancelled', payload: { from_status: 'unstarted' } },
      { eventType: 'task.checklist_added', payload: { title: 'Step 1' } },
      { eventType: 'task.checklist_updated', payload: { title: 'Step 1 edited' } },
      { eventType: 'task.checklist_toggled', payload: { title: 'Step 1', checked: true } },
      { eventType: 'task.checklist_deleted', payload: { title: 'Step 1' } },
      { eventType: 'task.custom_fields_updated', payload: {} },
      { eventType: 'task.member_added', payload: { target: 'Bob', role: 'participant' } },
      { eventType: 'task.member_removed', payload: { target: 'Bob', role: 'participant' } },
      { eventType: 'task.observer_promoted', payload: { target: 'Carol' } },
      { eventType: 'task.review_requested', payload: {} },
      { eventType: 'task.review_approved', payload: { comment: 'Looks good' } },
      { eventType: 'task.review_rejected', payload: { reason: 'Fix edge case' } },
      { eventType: 'task.owner_changed', payload: { target: 'Bob', from: 'Alex' } },
      { eventType: 'task.handover_rejected', payload: { target: 'Bob', reason: 'Busy' } },
      {
        eventType: 'task.offboarding_succession',
        payload: { target: 'Bob', role: 'creator_owner', from: 'Alex' },
      },
    ];

    for (const lng of ['en-US', 'zh-CN'] as const) {
      await i18n.changeLanguage(lng);
      for (const evt of m2Events) {
        const text = formatSystemEvent(
          { eventType: evt.eventType, payload: evt.payload, actorName: 'Alex' },
          i18n.t,
        );
        expect(text).not.toContain('System event:');
        expect(text).not.toContain('系统事件：');
        expect(text.length).toBeGreaterThan(3);
      }
    }
  });
});
