import { beforeEach, describe, expect, it } from 'vitest';
import { useDraftStore } from '@/stores/useDraftStore';
import { usePreferencesStore } from '@/stores/usePreferencesStore';
import { THEME_STORAGE_KEY } from '@/theme/theme';

describe('usePreferencesStore', () => {
  beforeEach(() => {
    localStorage.clear();
    document.documentElement.classList.remove('dark');
  });

  it('persists and applies dark/light/system themes to documentElement', () => {
    const store = usePreferencesStore.getState();

    store.setTheme('dark');
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark');
    expect(document.documentElement.classList.contains('dark')).toBe(true);

    store.setTheme('light');
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('light');
    expect(document.documentElement.classList.contains('dark')).toBe(false);
  });

  it('hydrates locale and theme from server account preferences', () => {
    const store = usePreferencesStore.getState();
    store.hydrateFromAccount({ theme: 'dark', locale: 'en-US' });

    const updated = usePreferencesStore.getState();
    expect(updated.theme).toBe('dark');
    expect(updated.locale).toBe('en-US');
    expect(document.documentElement.lang).toBe('en-US');
    expect(document.documentElement.classList.contains('dark')).toBe(true);
  });
});

describe('useDraftStore', () => {
  it('protects non-empty drafts when superseded by another responder', () => {
    const store = useDraftStore.getState();
    store.setDraft('task-1', 'msg-9', 'Draft answer in progress');
    store.markSuperseded('task-1', 'msg-9', 'Release Bot');

    const entry = useDraftStore.getState().getDraft('task-1', 'msg-9');
    expect(entry?.content).toBe('Draft answer in progress');
    expect(entry?.supersededByName).toBe('Release Bot');

    store.clearDraft('task-1', 'msg-9');
    expect(useDraftStore.getState().getDraft('task-1', 'msg-9')).toBeUndefined();
  });
});
