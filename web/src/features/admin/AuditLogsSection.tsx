import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import { Alert } from '@/components/ui/Alert';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { formatDateTime } from '@/lib/format';
import { usePreferencesStore } from '@/stores/usePreferencesStore';

const PAGE_SIZE = 50;

export function AuditLogsSection() {
  const { t } = useTranslation();
  const locale = usePreferencesStore((s) => s.locale);
  const [offset, setOffset] = useState(0);

  const logsQuery = useQuery({
    queryKey: queryKeys.auditLogs(PAGE_SIZE, offset),
    queryFn: () => api.listAuditLogs({ limit: PAGE_SIZE, offset }),
  });

  const logs = logsQuery.data?.logs ?? [];

  return (
    <section className="space-y-4">
      <div className="space-y-1">
        <h2 className="text-[16px] font-semibold text-[var(--ink-primary)]">
          {t('admin.auditLogs.title')}
        </h2>
        <p className="text-[13px] text-[var(--ink-secondary)]">
          {t('admin.auditLogs.subtitle')}
        </p>
      </div>

      {logsQuery.isError && <Alert tone="error">{formatApiError(logsQuery.error, t)}</Alert>}

      <div className="overflow-x-auto rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)]">
        <table className="w-full border-collapse text-left text-[13px]">
          <thead>
            <tr className="border-b border-[var(--border-subtle)] bg-[var(--surface-subtle)] text-[12px] font-medium text-[var(--ink-secondary)]">
              <th className="px-4 py-2.5">{t('admin.auditLogs.time')}</th>
              <th className="px-4 py-2.5">{t('admin.auditLogs.eventType')}</th>
              <th className="px-4 py-2.5">{t('admin.auditLogs.target')}</th>
              <th className="px-4 py-2.5">{t('admin.auditLogs.ipAddress')}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-subtle)]">
            {logsQuery.isLoading ? (
              <tr>
                <td colSpan={4} className="px-4 py-8 text-center text-[var(--ink-muted)]">
                  {t('app.loading')}
                </td>
              </tr>
            ) : logs.length === 0 ? (
              <tr>
                <td colSpan={4} className="px-4 py-10 text-center text-[var(--ink-muted)]">
                  {t('admin.auditLogs.empty')}
                </td>
              </tr>
            ) : (
              logs.map((log) => (
                <tr key={log.id} className="hover:bg-[var(--surface-canvas)]/70">
                  <td className="px-4 py-2.5 tabular-nums text-[var(--ink-secondary)] whitespace-nowrap">
                    {formatDateTime(log.created_at, locale)}
                  </td>
                  <td className="px-4 py-2.5">
                    <Badge tone="neutral" className="font-mono-code">
                      {log.event_type}
                    </Badge>
                  </td>
                  <td className="px-4 py-2.5 text-[var(--ink-secondary)]">
                    <span className="font-medium text-[var(--ink-primary)]">{log.target_type}</span>
                    {log.target_id && (
                      <span className="ml-2 font-mono-code text-[11.5px] text-[var(--ink-muted)]">
                        {log.target_id.slice(0, 8)}
                      </span>
                    )}
                  </td>
                  <td className="px-4 py-2.5 font-mono-code text-[12px] text-[var(--ink-muted)]">
                    {log.ip_address || '—'}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      <div className="flex items-center justify-end gap-2">
        <Button
          variant="secondary"
          size="sm"
          disabled={offset === 0}
          onClick={() => setOffset((v) => Math.max(0, v - PAGE_SIZE))}
        >
          {t('admin.auditLogs.prev')}
        </Button>
        <Button
          variant="secondary"
          size="sm"
          disabled={logs.length < PAGE_SIZE}
          onClick={() => setOffset((v) => v + PAGE_SIZE)}
        >
          {t('admin.auditLogs.next')}
        </Button>
      </div>
    </section>
  );
}
