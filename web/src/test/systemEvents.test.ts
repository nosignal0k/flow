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
});
