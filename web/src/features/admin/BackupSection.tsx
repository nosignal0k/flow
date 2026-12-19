import { type FormEvent, useState } from 'react';
import { useMutation, useQuery } from '@tanstack/react-query';
import {
  Archive,
  Database,
  Download,
  Lock,
  RefreshCw,
  ShieldAlert,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { AuthMeResponse, BackupCountsDTO, BackupMode } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Dialog } from '@/components/ui/Dialog';
import { Field, Input } from '@/components/ui/Input';

const COUNT_KEYS: ReadonlyArray<keyof BackupCountsDTO> = [
  'accounts',
  'teams',
  'projects',
  'tasks',
  'session_messages',
  'inbox_items',
  'webhooks',
];

function triggerBrowserDownload(blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}

interface BackupSectionProps {
  me: AuthMeResponse;
}

export function BackupSection({ me }: BackupSectionProps) {
  const { t } = useTranslation();

  const [reauthOpen, setReauthOpen] = useState(false);
  const [currentPassword, setCurrentPassword] = useState('');
  const [reauthError, setReauthError] = useState<string | null>(null);
  const [exportError, setExportError] = useState<string | null>(null);
  const [exportSuccess, setExportSuccess] = useState<string | null>(null);
  const [activeMode, setActiveMode] = useState<BackupMode | null>(null);

  const summaryQuery = useQuery({
    queryKey: queryKeys.backupSummary,
    queryFn: () => api.getBackupSummary(),
  });

  const exportMutation = useMutation({
    mutationFn: api.exportBackup,
    onMutate: (vars) => {
      setActiveMode(vars.mode ?? 'full');
      setExportError(null);
      setExportSuccess(null);
      setReauthError(null);
    },
    onSuccess: ({ blob, filename }) => {
      triggerBrowserDownload(blob, filename);
      setReauthOpen(false);
      setCurrentPassword('');
      setReauthError(null);
      setExportSuccess(t('admin.backup.exportSuccess', { filename }));
    },
    onError: (err) => {
      const msg = formatApiError(err, t);
      if (reauthOpen) {
        setReauthError(msg);
      } else {
        setExportError(msg);
      }
    },
    onSettled: () => {
      setActiveMode(null);
    },
  });

  function handleFullExportClick() {
    setExportError(null);
    setExportSuccess(null);
    if (me.account.has_password) {
      setCurrentPassword('');
      setReauthError(null);
      setReauthOpen(true);
    } else {
      exportMutation.mutate({ mode: 'full' });
    }
  }

  function handleReauthSubmit(e: FormEvent) {
    e.preventDefault();
    if (!currentPassword) return;
    exportMutation.mutate({ mode: 'full', current_password: currentPassword });
  }

  const summary = summaryQuery.data;
  const trackASteps = t('admin.backup.trackASteps', { returnObjects: true }) as string[];
  const trackBSteps = t('admin.backup.trackBSteps', { returnObjects: true }) as string[];

  return (
    <section className="space-y-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h2 className="text-[16px] font-semibold text-[var(--ink-primary)]">
            {t('admin.backup.title')}
          </h2>
          <p className="text-[13px] text-[var(--ink-secondary)]">{t('admin.backup.subtitle')}</p>
        </div>

        <Button
          variant="secondary"
          size="sm"
          loading={summaryQuery.isFetching}
          onClick={() => void summaryQuery.refetch()}
        >
          <RefreshCw className="h-3.5 w-3.5" />
          {t('common.refresh')}
        </Button>
      </div>

      {summaryQuery.isError && (
        <Alert tone="error">{formatApiError(summaryQuery.error, t)}</Alert>
      )}
      {exportError && <Alert tone="error">{exportError}</Alert>}
      {exportSuccess && <Alert tone="success">{exportSuccess}</Alert>}

      {/* Live Instance Summary Counts */}
      <div className="rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Database className="h-4 w-4 text-[var(--accent-brand)]" />
            <h3 className="text-[14px] font-semibold text-[var(--ink-primary)]">
              {t('admin.backup.summaryTitle')}
            </h3>
          </div>
          {summary && (
            <Badge tone="neutral" className="font-mono-code">
              {t('admin.backup.formatMeta', {
                version: summary.format_version,
                appVersion: summary.app_version,
              })}
            </Badge>
          )}
        </div>

        {summaryQuery.isLoading ? (
          <p className="py-4 text-[13px] text-[var(--ink-muted)]">{t('app.loading')}</p>
        ) : summary ? (
          <dl className="grid grid-cols-2 sm:grid-cols-4 lg:grid-cols-7 gap-2.5">
            {COUNT_KEYS.map((key) => (
              <div
                key={key}
                className="rounded-[var(--radius-sm)] border border-[var(--border-subtle)] bg-[var(--surface-canvas)] px-3 py-2"
              >
                <dt className="text-[11.5px] text-[var(--ink-muted)] truncate">
                  {t(`admin.backup.counts.${key}`)}
                </dt>
                <dd className="mt-0.5 text-[18px] font-semibold tabular-nums text-[var(--ink-primary)]">
                  {summary.counts[key]}
                </dd>
              </div>
            ))}
          </dl>
        ) : null}
      </div>

      {/* Export Modes */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {/* Full Backup */}
        <div className="flex flex-col justify-between gap-4 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-4">
          <div className="space-y-2.5">
            <div className="flex items-center justify-between gap-2">
              <h3 className="inline-flex items-center gap-2 text-[14.5px] font-semibold text-[var(--ink-primary)]">
                <Lock className="h-4 w-4 text-[var(--accent-brand)] shrink-0" />
                {t('admin.backup.exportFullTitle')}
              </h3>
              <Badge tone="brand" className="font-mono-code">
                mode: full
              </Badge>
            </div>
            <p className="text-[13px] leading-5 text-[var(--ink-secondary)]">
              {t('admin.backup.exportFullDesc')}
            </p>
            <div className="flex items-start gap-2 rounded-[var(--radius-sm)] border border-[var(--status-warning-border)] bg-[var(--status-warning-subtle)] px-2.5 py-2 text-[12px] text-[var(--status-warning)]">
              <ShieldAlert className="mt-0.5 h-3.5 w-3.5 shrink-0" />
              <span className="text-[var(--ink-primary)]/90">
                {t('admin.backup.exportFullSecurityNote')}
              </span>
            </div>
          </div>

          <div>
            <Button
              variant="primary"
              size="md"
              loading={exportMutation.isPending && activeMode === 'full' && !reauthOpen}
              onClick={handleFullExportClick}
              className="w-full sm:w-auto"
            >
              <Download className="h-3.5 w-3.5" />
              {exportMutation.isPending && activeMode === 'full' && !reauthOpen
                ? t('admin.backup.exporting')
                : t('admin.backup.exportFullButton')}
            </Button>
          </div>
        </div>

        {/* Redacted Backup */}
        <div className="flex flex-col justify-between gap-4 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-4">
          <div className="space-y-2.5">
            <div className="flex items-center justify-between gap-2">
              <h3 className="inline-flex items-center gap-2 text-[14.5px] font-semibold text-[var(--ink-primary)]">
                <Archive className="h-4 w-4 text-[var(--ink-secondary)] shrink-0" />
                {t('admin.backup.exportRedactedTitle')}
              </h3>
              <Badge tone="neutral" className="font-mono-code">
                mode: redacted
              </Badge>
            </div>
            <p className="text-[13px] leading-5 text-[var(--ink-secondary)]">
              {t('admin.backup.exportRedactedDesc')}
            </p>
          </div>

          <div>
            <Button
              variant="secondary"
              size="md"
              loading={exportMutation.isPending && activeMode === 'redacted'}
              onClick={() => exportMutation.mutate({ mode: 'redacted' })}
              className="w-full sm:w-auto"
            >
              <Download className="h-3.5 w-3.5" />
              {exportMutation.isPending && activeMode === 'redacted'
                ? t('admin.backup.exporting')
                : t('admin.backup.exportRedactedButton')}
            </Button>
          </div>
        </div>
      </div>

      {/* Dual-Track Cold Migration Guide */}
      <div className="rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-4 space-y-4">
        <h3 className="text-[14.5px] font-semibold text-[var(--ink-primary)]">
          {t('admin.backup.migrationTitle')}
        </h3>

        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          <div className="rounded-[var(--radius-sm)] border border-[var(--border-subtle)] bg-[var(--surface-canvas)] p-3.5 space-y-2">
            <p className="text-[13px] font-semibold text-[var(--ink-primary)]">
              {t('admin.backup.trackATitle')}
            </p>
            <ol className="list-decimal pl-5 space-y-1.5 text-[12.5px] leading-5 text-[var(--ink-secondary)]">
              {trackASteps.map((step, idx) => (
                <li key={idx}>{step}</li>
              ))}
            </ol>
          </div>

          <div className="rounded-[var(--radius-sm)] border border-[var(--border-subtle)] bg-[var(--surface-canvas)] p-3.5 space-y-2">
            <p className="text-[13px] font-semibold text-[var(--ink-primary)]">
              {t('admin.backup.trackBTitle')}
            </p>
            <ol className="list-decimal pl-5 space-y-1.5 text-[12.5px] leading-5 text-[var(--ink-secondary)]">
              {trackBSteps.map((step, idx) => (
                <li key={idx}>{step}</li>
              ))}
            </ol>
          </div>
        </div>
      </div>

      {/* Full Backup Re-Auth Password Dialog */}
      <Dialog
        open={reauthOpen}
        onOpenChange={(open) => {
          setReauthOpen(open);
          if (!open) {
            setCurrentPassword('');
            setReauthError(null);
          }
        }}
        title={t('admin.backup.reauthTitle')}
        description={t('admin.backup.reauthDesc')}
        maxWidthClassName="max-w-md"
      >
        <form onSubmit={handleReauthSubmit} className="space-y-4">
          {reauthError && <Alert tone="error">{reauthError}</Alert>}
          <Field
            label={t('admin.backup.reauthPasswordLabel')}
            htmlFor="backup-reauth-password"
            required
          >
            <Input
              id="backup-reauth-password"
              type="password"
              value={currentPassword}
              onChange={(e) => setCurrentPassword(e.target.value)}
              autoComplete="current-password"
              autoFocus
              required
            />
          </Field>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setReauthOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              type="submit"
              variant="primary"
              disabled={!currentPassword}
              loading={exportMutation.isPending}
            >
              {t('admin.backup.reauthConfirmButton')}
            </Button>
          </div>
        </form>
      </Dialog>
    </section>
  );
}
