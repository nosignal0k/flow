import * as DropdownMenu from '@radix-ui/react-dropdown-menu';
import { Languages, Monitor, Moon, Sun } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Button } from '@/components/ui/Button';
import type { Locale } from '@/i18n';
import { usePreferencesStore } from '@/stores/usePreferencesStore';
import type { ThemeMode } from '@/theme/theme';
import { cn } from '@/lib/cn';

interface PreferencesControlsProps {
  onPersistTheme?: (theme: ThemeMode) => void;
  onPersistLocale?: (locale: Locale) => void;
  compact?: boolean;
}

export function PreferencesControls({
  onPersistTheme,
  onPersistLocale,
  compact = false,
}: PreferencesControlsProps) {
  const { t } = useTranslation();
  const theme = usePreferencesStore((s) => s.theme);
  const locale = usePreferencesStore((s) => s.locale);
  const setTheme = usePreferencesStore((s) => s.setTheme);
  const setLocale = usePreferencesStore((s) => s.setLocale);

  function handleLocaleToggle() {
    const next: Locale = locale === 'zh-CN' ? 'en-US' : 'zh-CN';
    setLocale(next);
    onPersistLocale?.(next);
  }

  function handleThemeSelect(next: ThemeMode) {
    setTheme(next);
    onPersistTheme?.(next);
  }

  const ThemeIcon = theme === 'dark' ? Moon : theme === 'light' ? Sun : Monitor;

  return (
    <div className="inline-flex items-center gap-1">
      <Button
        variant="ghost"
        size="sm"
        onClick={handleLocaleToggle}
        aria-label={t('locale.label')}
        title={t('locale.label')}
        className="px-2 text-[12.5px]"
      >
        <Languages className="h-3.5 w-3.5" aria-hidden="true" />
        {!compact && <span>{locale === 'zh-CN' ? '中' : 'EN'}</span>}
      </Button>

      <DropdownMenu.Root>
        <DropdownMenu.Trigger asChild>
          <Button
            variant="ghost"
            size="sm"
            aria-label={t('theme.label')}
            title={t('theme.label')}
            className="px-2"
          >
            <ThemeIcon className="h-3.5 w-3.5" aria-hidden="true" />
            {!compact && <span className="hidden sm:inline text-[12.5px]">{t(`theme.${theme}`)}</span>}
          </Button>
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content
            align="end"
            sideOffset={6}
            className="z-50 min-w-[144px] rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-elevated)] p-1 shadow-[var(--shadow-popover)]"
          >
            {(['light', 'dark', 'system'] as const).map((mode) => {
              const Icon = mode === 'light' ? Sun : mode === 'dark' ? Moon : Monitor;
              const active = theme === mode;
              return (
                <DropdownMenu.Item
                  key={mode}
                  onSelect={() => handleThemeSelect(mode)}
                  className={cn(
                    'flex cursor-pointer items-center gap-2 rounded-[var(--radius-sm)] px-2.5 py-1.5 text-[13px] outline-none transition-colors',
                    active
                      ? 'bg-[var(--accent-brand-subtle)] font-medium text-[var(--accent-brand-ink)]'
                      : 'text-[var(--ink-primary)] hover:bg-[var(--surface-hover)] focus:bg-[var(--surface-hover)]',
                  )}
                >
                  <Icon className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>{t(`theme.${mode}`)}</span>
                </DropdownMenu.Item>
              );
            })}
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
    </div>
  );
}
