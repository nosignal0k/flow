export type ThemeMode = 'light' | 'dark' | 'system';
export type ResolvedTheme = 'light' | 'dark';

export type CardRoleVisual =
  | 'owner'
  | 'creator'
  | 'participant'
  | 'observer'
  | 'admin_readonly';

export type ScheduleSegmentColor = 'blue' | 'gray' | 'red';

export const THEME_STORAGE_KEY = 'flow_theme';

export function isThemeMode(value: unknown): value is ThemeMode {
  return value === 'light' || value === 'dark' || value === 'system';
}

export function getStoredThemeMode(): ThemeMode {
  try {
    const raw = window.localStorage.getItem(THEME_STORAGE_KEY);
    if (isThemeMode(raw)) {
      return raw;
    }
  } catch {
    // Ignore storage access errors in restricted contexts.
  }
  return 'system';
}

export function getSystemPrefersDark(): boolean {
  if (typeof window === 'undefined' || !window.matchMedia) {
    return false;
  }
  return window.matchMedia('(prefers-color-scheme: dark)').matches;
}

export function resolveThemeMode(mode: ThemeMode): ResolvedTheme {
  if (mode === 'system') {
    return getSystemPrefersDark() ? 'dark' : 'light';
  }
  return mode;
}

export function applyThemeToDOM(mode: ThemeMode): ResolvedTheme {
  const resolved = resolveThemeMode(mode);
  if (typeof document !== 'undefined') {
    document.documentElement.classList.toggle('dark', resolved === 'dark');
    document.documentElement.dataset.themeMode = mode;
  }
  return resolved;
}

export function persistThemeMode(mode: ThemeMode): void {
  try {
    window.localStorage.setItem(THEME_STORAGE_KEY, mode);
  } catch {
    // Ignore storage quota errors.
  }
}

export function subscribeSystemThemeChange(callback: () => void): () => void {
  if (typeof window === 'undefined' || !window.matchMedia) {
    return () => {};
  }
  const media = window.matchMedia('(prefers-color-scheme: dark)');
  const listener = () => callback();
  media.addEventListener('change', listener);
  return () => media.removeEventListener('change', listener);
}

export interface RoleTokenVars {
  bg: string;
  border: string;
  bar: string;
  text: string;
  badge: string;
}

export const ROLE_TOKEN_VARS: Record<CardRoleVisual, RoleTokenVars> = {
  owner: {
    bg: 'var(--role-owner-bg)',
    border: 'var(--role-owner-border)',
    bar: 'var(--role-owner-bar)',
    text: 'var(--role-owner-text)',
    badge: 'var(--role-owner-badge)',
  },
  creator: {
    bg: 'var(--role-creator-bg)',
    border: 'var(--role-creator-border)',
    bar: 'var(--role-creator-bar)',
    text: 'var(--role-creator-text)',
    badge: 'var(--role-creator-badge)',
  },
  participant: {
    bg: 'var(--role-participant-bg)',
    border: 'var(--role-participant-border)',
    bar: 'var(--role-participant-bar)',
    text: 'var(--role-participant-text)',
    badge: 'var(--role-participant-badge)',
  },
  observer: {
    bg: 'var(--role-observer-bg)',
    border: 'var(--role-observer-border)',
    bar: 'var(--role-observer-bar)',
    text: 'var(--role-observer-text)',
    badge: 'var(--role-observer-badge)',
  },
  admin_readonly: {
    bg: 'var(--role-admin-bg)',
    border: 'var(--role-admin-border)',
    bar: 'var(--role-admin-bar)',
    text: 'var(--role-admin-text)',
    badge: 'var(--role-admin-badge)',
  },
};

export interface ScheduleTokenVars {
  fill: string;
  subtle: string;
  text: string;
  ink: string;
}

export const SCHEDULE_TOKEN_VARS: Record<ScheduleSegmentColor, ScheduleTokenVars> = {
  blue: {
    fill: 'var(--schedule-normal-fill)',
    subtle: 'var(--schedule-normal-subtle)',
    text: 'var(--schedule-normal-text)',
    ink: 'var(--schedule-normal-ink)',
  },
  gray: {
    fill: 'var(--schedule-paused-fill)',
    subtle: 'var(--schedule-paused-subtle)',
    text: 'var(--schedule-paused-text)',
    ink: 'var(--schedule-paused-ink)',
  },
  red: {
    fill: 'var(--schedule-overdue-fill)',
    subtle: 'var(--schedule-overdue-subtle)',
    text: 'var(--schedule-overdue-text)',
    ink: 'var(--schedule-overdue-ink)',
  },
};
