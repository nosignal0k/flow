import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import enUS from '@/i18n/locales/en-US';
import zhCN from '@/i18n/locales/zh-CN';

export type Locale = 'zh-CN' | 'en-US';

export const LOCALE_STORAGE_KEY = 'flow_locale';

export function isLocale(value: unknown): value is Locale {
  return value === 'zh-CN' || value === 'en-US';
}

export function detectInitialLocale(): Locale {
  if (typeof window !== 'undefined') {
    try {
      const stored = window.localStorage.getItem(LOCALE_STORAGE_KEY);
      if (isLocale(stored)) {
        return stored;
      }
    } catch {
      // Ignore storage access errors.
    }
    const navLang = window.navigator?.language?.toLowerCase() ?? '';
    if (navLang.startsWith('en')) {
      return 'en-US';
    }
  }
  return 'zh-CN';
}

export function persistLocale(locale: Locale): void {
  try {
    window.localStorage.setItem(LOCALE_STORAGE_KEY, locale);
  } catch {
    // Ignore storage access errors.
  }
}

const initialLocale = detectInitialLocale();

void i18n.use(initReactI18next).init({
  resources: {
    'zh-CN': { translation: zhCN },
    'en-US': { translation: enUS },
  },
  lng: initialLocale,
  fallbackLng: 'en-US',
  showSupportNotice: false,
  interpolation: {
    escapeValue: false,
  },
});

if (typeof document !== 'undefined') {
  document.documentElement.lang = initialLocale;
}

export default i18n;
