import { type ChangeEvent, type FormEvent, useState } from 'react';
import * as Tabs from '@radix-ui/react-tabs';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { FileJson, Upload } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import { isApiError } from '@/api/client';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys, useSetupStatus } from '@/api/queries';
import type { BackupCountsDTO } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Button } from '@/components/ui/Button';
import { Field, Input, Select } from '@/components/ui/Input';
import { AuthSplitLayout } from '@/features/auth/AuthSplitLayout';
import { COMMON_TIMEZONES, formatFileSize } from '@/lib/format';
import { usePreferencesStore } from '@/stores/usePreferencesStore';

const MAX_BACKUP_BYTES = 64 * 1024 * 1024;

const BACKUP_COUNT_KEYS: ReadonlyArray<keyof BackupCountsDTO> = [
  'accounts',
  'teams',
  'projects',
  'tasks',
  'session_messages',
  'inbox_items',
  'webhooks',
];

interface ParsedBackupSummary {
  fileName: string;
  fileSize: number;
  rawText: string;
  format: string;
  formatVersion: number | string;
  appVersion: string;
  mode: string;
  exportedAt: string;
  counts?: Partial<BackupCountsDTO>;
}

export function SetupWizardPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const locale = usePreferencesStore((s) => s.locale);
  const hydrateFromAccount = usePreferencesStore((s) => s.hydrateFromAccount);
  const setupStatus = useSetupStatus();

  const defaultTz = setupStatus.data?.default_timezone || 'Asia/Shanghai';
  const [username, setUsername] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [timezone, setTimezone] = useState(defaultTz);
  const [formError, setFormError] = useState<string | null>(null);

  const [backupSummary, setBackupSummary] = useState<ParsedBackupSummary | null>(null);
  const [backupError, setBackupError] = useState<string | null>(null);
  const [restoreNotice, setRestoreNotice] = useState<string | null>(null);

  const timezoneOptions = COMMON_TIMEZONES.includes(timezone)
    ? COMMON_TIMEZONES
    : [timezone, ...COMMON_TIMEZONES];

  const initMutation = useMutation({
    mutationFn: api.initSetup,
    onSuccess: async (res) => {
      hydrateFromAccount(res.account);
      await queryClient.invalidateQueries({ queryKey: queryKeys.setupStatus });
      await queryClient.invalidateQueries({ queryKey: queryKeys.me });
      navigate('/inbox', { replace: true });
    },
    onError: (err) => {
      setFormError(formatApiError(err, t));
    },
  });

  const restoreMutation = useMutation({
    mutationFn: api.restoreSetup,
    onSuccess: async (res) => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.setupStatus });
      navigate('/login?restored=1', { replace: true, state: { restored: res } });
    },
    onError: (err) => {
      if (isApiError(err) && (err.status === 501 || err.code === 'NOT_IMPLEMENTED')) {
        setRestoreNotice(t('setup.restoreMilestoneNotice'));
        return;
      }
      setBackupError(formatApiError(err, t));
    },
  });

  function handleInitSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError(null);

    if (password.length < 8) {
      setFormError(t('auth.passwordTooShort'));
      return;
    }
    if (password !== confirmPassword) {
      setFormError(t('auth.passwordMismatch'));
      return;
    }

    initMutation.mutate({
      username: username.trim(),
      display_name: displayName.trim(),
      email: email.trim() || undefined,
      password,
      default_timezone: timezone,
      locale,
    });
  }

  async function handleFileSelect(e: ChangeEvent<HTMLInputElement>) {
    setBackupError(null);
    setRestoreNotice(null);
    const file = e.target.files?.[0];
    if (!file) {
      setBackupSummary(null);
      return;
    }

    if (file.size > MAX_BACKUP_BYTES) {
      setBackupSummary(null);
      setBackupError(t('setup.restoreFileTooLarge'));
      return;
    }

    try {
      const text = await file.text();
      const parsed = JSON.parse(text) as Record<string, unknown>;
      if (parsed.format !== 'flow-backup') {
        setBackupSummary(null);
        setBackupError(t('setup.restoreInvalidFormat'));
        return;
      }

      setBackupSummary({
        fileName: file.name,
        fileSize: file.size,
        rawText: text,
        format: String(parsed.format),
        formatVersion:
          typeof parsed.format_version === 'number' || typeof parsed.format_version === 'string'
            ? parsed.format_version
            : '1',
        appVersion: typeof parsed.app_version === 'string' ? parsed.app_version : '—',
        mode: typeof parsed.mode === 'string' ? parsed.mode : 'unknown',
        exportedAt: typeof parsed.exported_at === 'string' ? parsed.exported_at : '—',
        counts:
          parsed.counts && typeof parsed.counts === 'object'
            ? (parsed.counts as Partial<BackupCountsDTO>)
            : undefined,
      });
    } catch {
      setBackupSummary(null);
      setBackupError(t('setup.restoreInvalidJson'));
    }
  }

  return (
    <AuthSplitLayout statusLabel={t('app.instanceUninitialized')}>
      <div className="space-y-6">
        <div className="space-y-1.5">
          <h1 className="text-[22px] font-semibold text-[var(--ink-primary)]">
            {t('setup.title')}
          </h1>
          <p className="text-[13.5px] text-[var(--ink-secondary)]">{t('setup.subtitle')}</p>
        </div>

        <Tabs.Root defaultValue="new" className="space-y-5">
          <Tabs.List className="grid grid-cols-2 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-subtle)] p-1">
            <Tabs.Trigger
              value="new"
              className="rounded-[var(--radius-sm)] px-3 py-1.5 text-[13px] font-medium text-[var(--ink-secondary)] transition-colors data-[state=active]:bg-[var(--surface-primary)] data-[state=active]:text-[var(--ink-primary)] data-[state=active]:shadow-xs"
            >
              {t('setup.tabNew')}
            </Tabs.Trigger>
            <Tabs.Trigger
              value="restore"
              className="rounded-[var(--radius-sm)] px-3 py-1.5 text-[13px] font-medium text-[var(--ink-secondary)] transition-colors data-[state=active]:bg-[var(--surface-primary)] data-[state=active]:text-[var(--ink-primary)] data-[state=active]:shadow-xs"
            >
              {t('setup.tabRestore')}
            </Tabs.Trigger>
          </Tabs.List>

          <Tabs.Content value="new" className="focus:outline-none">
            <form onSubmit={handleInitSubmit} className="space-y-4">
              {formError && <Alert tone="error">{formError}</Alert>}

              <div className="space-y-3.5">
                <p className="text-[12.5px] font-medium text-[var(--ink-secondary)] border-b border-[var(--border-subtle)] pb-1.5">
                  {t('setup.adminSection')}
                </p>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <Field label={t('auth.username')} htmlFor="setup-username" required>
                    <Input
                      id="setup-username"
                      value={username}
                      onChange={(e) => setUsername(e.target.value)}
                      placeholder={t('auth.usernamePlaceholder')}
                      autoComplete="username"
                      required
                    />
                  </Field>
                  <Field label={t('auth.displayName')} htmlFor="setup-display-name" required>
                    <Input
                      id="setup-display-name"
                      value={displayName}
                      onChange={(e) => setDisplayName(e.target.value)}
                      placeholder={t('auth.displayNamePlaceholder')}
                      autoComplete="name"
                      required
                    />
                  </Field>
                </div>

                <Field
                  label={t('auth.email')}
                  htmlFor="setup-email"
                  optionalLabel={t('common.optional')}
                >
                  <Input
                    id="setup-email"
                    type="email"
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    placeholder={t('auth.emailPlaceholder')}
                    autoComplete="email"
                  />
                </Field>

                <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                  <Field label={t('auth.password')} htmlFor="setup-password" required>
                    <Input
                      id="setup-password"
                      type="password"
                      value={password}
                      onChange={(e) => setPassword(e.target.value)}
                      placeholder={t('auth.passwordPlaceholder')}
                      autoComplete="new-password"
                      minLength={8}
                      required
                    />
                  </Field>
                  <Field label={t('auth.confirmPassword')} htmlFor="setup-confirm" required>
                    <Input
                      id="setup-confirm"
                      type="password"
                      value={confirmPassword}
                      onChange={(e) => setConfirmPassword(e.target.value)}
                      placeholder={t('auth.confirmPasswordPlaceholder')}
                      autoComplete="new-password"
                      minLength={8}
                      required
                    />
                  </Field>
                </div>
              </div>

              <div className="space-y-3 pt-1">
                <p className="text-[12.5px] font-medium text-[var(--ink-secondary)] border-b border-[var(--border-subtle)] pb-1.5">
                  {t('setup.instanceSection')}
                </p>

                <Field
                  label={t('setup.defaultTimezone')}
                  htmlFor="setup-timezone"
                  hint={t('setup.defaultTimezoneHint')}
                >
                  <Select
                    id="setup-timezone"
                    value={timezone}
                    onChange={(e) => setTimezone(e.target.value)}
                  >
                    {timezoneOptions.map((tz) => (
                      <option key={tz} value={tz}>
                        {tz}
                      </option>
                    ))}
                  </Select>
                </Field>
              </div>

              <Button
                type="submit"
                variant="primary"
                size="lg"
                loading={initMutation.isPending}
                className="w-full"
              >
                {initMutation.isPending ? t('setup.initializing') : t('setup.initButton')}
              </Button>
            </form>
          </Tabs.Content>

          <Tabs.Content value="restore" className="space-y-4 focus:outline-none">
            <p className="text-[13px] leading-5 text-[var(--ink-secondary)]">
              {t('setup.restoreSubtitle')}
            </p>

            {backupError && <Alert tone="error">{backupError}</Alert>}
            {restoreNotice && <Alert tone="info">{restoreNotice}</Alert>}

            <label
              htmlFor="backup-file-input"
              className="flex flex-col items-center justify-center gap-2 rounded-[var(--radius-md)] border border-dashed border-[var(--border-strong)] bg-[var(--surface-subtle)] px-4 py-7 text-center cursor-pointer transition-colors hover:border-[var(--accent-brand)] hover:bg-[var(--accent-brand-subtle)]/40"
            >
              <Upload className="h-5 w-5 text-[var(--ink-secondary)]" aria-hidden="true" />
              <span className="text-[13.5px] font-medium text-[var(--ink-primary)]">
                {t('setup.restoreDropzone')}
              </span>
              <span className="text-[12px] text-[var(--ink-muted)] max-w-[36ch]">
                {t('setup.restoreDropzoneHint')}
              </span>
              <input
                id="backup-file-input"
                type="file"
                accept=".json,application/json"
                onChange={(e) => void handleFileSelect(e)}
                className="sr-only"
              />
            </label>

            {backupSummary && (
              <div className="space-y-3 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-canvas)] p-3.5">
                <div className="flex items-center gap-2 text-[13px] font-medium text-[var(--ink-primary)]">
                  <FileJson className="h-4 w-4 text-[var(--accent-brand)] shrink-0" />
                  <span className="truncate">
                    {t('setup.restoreSelectedFile', {
                      name: backupSummary.fileName,
                      size: formatFileSize(backupSummary.fileSize),
                    })}
                  </span>
                </div>

                <dl className="grid grid-cols-2 gap-x-4 gap-y-1.5 text-[12.5px]">
                  <dt className="text-[var(--ink-muted)]">{t('setup.restoreSummaryFormat')}</dt>
                  <dd className="font-mono-code text-[var(--ink-primary)]">
                    {backupSummary.format}
                  </dd>
                  <dt className="text-[var(--ink-muted)]">{t('setup.restoreSummaryVersion')}</dt>
                  <dd className="tabular-nums text-[var(--ink-primary)]">
                    v{backupSummary.formatVersion}
                  </dd>
                  <dt className="text-[var(--ink-muted)]">{t('setup.restoreSummaryAppVersion')}</dt>
                  <dd className="font-mono-code text-[var(--ink-primary)]">
                    {backupSummary.appVersion}
                  </dd>
                  <dt className="text-[var(--ink-muted)]">{t('setup.restoreSummaryMode')}</dt>
                  <dd className="font-mono-code text-[var(--ink-primary)]">{backupSummary.mode}</dd>
                  <dt className="text-[var(--ink-muted)]">{t('setup.restoreSummaryExported')}</dt>
                  <dd className="tabular-nums text-[var(--ink-primary)] break-all">
                    {backupSummary.exportedAt}
                  </dd>
                </dl>

                {backupSummary.counts && (
                  <div className="space-y-1.5 pt-2 border-t border-[var(--border-subtle)]">
                    <p className="text-[12px] font-medium text-[var(--ink-secondary)]">
                      {t('setup.restoreSummaryCountsTitle')}
                    </p>
                    <dl className="grid grid-cols-2 sm:grid-cols-4 gap-2 text-[12px]">
                      {BACKUP_COUNT_KEYS.map((key) => {
                        const val = backupSummary.counts?.[key];
                        if (typeof val !== 'number') return null;
                        return (
                          <div
                            key={key}
                            className="rounded-[var(--radius-sm)] border border-[var(--border-subtle)] bg-[var(--surface-primary)] px-2.5 py-1.5"
                          >
                            <dt className="text-[11px] text-[var(--ink-muted)] truncate">
                              {t(`admin.backup.counts.${key}`)}
                            </dt>
                            <dd className="font-semibold tabular-nums text-[var(--ink-primary)]">
                              {val}
                            </dd>
                          </div>
                        );
                      })}
                    </dl>
                  </div>
                )}

                {backupSummary.mode === 'redacted' && (
                  <Alert tone="warning">{t('setup.restoreRedactedWarning')}</Alert>
                )}
              </div>
            )}

            <Button
              type="button"
              variant="primary"
              size="lg"
              className="w-full"
              disabled={!backupSummary || backupSummary.mode === 'redacted'}
              loading={restoreMutation.isPending}
              onClick={() => {
                if (backupSummary) {
                  setBackupError(null);
                  setRestoreNotice(null);
                  restoreMutation.mutate(backupSummary.rawText);
                }
              }}
            >
              {restoreMutation.isPending ? t('setup.restoring') : t('setup.restoreButton')}
            </Button>
          </Tabs.Content>
        </Tabs.Root>
      </div>
    </AuthSplitLayout>
  );
}
