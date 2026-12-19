import { create } from 'zustand';
import i18n, {
  type Locale,
  detectInitialLocale,
  isLocale,
  persistLocale,
} from '@/i18n';
import {
  type ResolvedTheme,
  type ThemeMode,
  applyThemeToDOM,
  getStoredThemeMode,
  isThemeMode,
  persistThemeMode,
  resolveThemeMode,
} from '@/theme/theme';

interface PreferencesState {
  theme: ThemeMode;
  resolvedTheme: ResolvedTheme;
  locale: Locale;
  sidebarCollapsed: boolean;
  setTheme: (mode: ThemeMode) => void;
  syncSystemTheme: () => void;
  setLocale: (locale: Locale) => void;
  toggleSidebar: () => void;
  hydrateFromAccount: (prefs: { theme?: string; locale?: string }) => void;
}

const initialTheme = getStoredThemeMode();
const initialLocale = detectInitialLocale();

export const usePreferencesStore = create<PreferencesState>((set, get) => ({
  theme: initialTheme,
  resolvedTheme: resolveThemeMode(initialTheme),
  locale: initialLocale,
  sidebarCollapsed: false,

  setTheme: (mode) => {
    persistThemeMode(mode);
    const resolved = applyThemeToDOM(mode);
    set({ theme: mode, resolvedTheme: resolved });
  },

  syncSystemTheme: () => {
    const current = get().theme;
    if (current === 'system') {
      const resolved = applyThemeToDOM('system');
      set({ resolvedTheme: resolved });
    }
  },

  setLocale: (locale) => {
    persistLocale(locale);
    if (typeof document !== 'undefined') {
      document.documentElement.lang = locale;
    }
    void i18n.changeLanguage(locale);
    set({ locale });
  },

  toggleSidebar: () => {
    set((state) => ({ sidebarCollapsed: !state.sidebarCollapsed }));
  },

  hydrateFromAccount: (prefs) => {
    if (prefs.theme && isThemeMode(prefs.theme) && prefs.theme !== get().theme) {
      get().setTheme(prefs.theme);
    }
    if (prefs.locale && isLocale(prefs.locale) && prefs.locale !== get().locale) {
      get().setLocale(prefs.locale);
    }
  },
}));
