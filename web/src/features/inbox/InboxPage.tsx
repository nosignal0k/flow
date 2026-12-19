import { useState } from 'react';
import { Bot, Inbox, Link2, Users } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import type { AuthMeResponse } from '@/api/types';
import { cn } from '@/lib/cn';

interface InboxPageProps {
  me: AuthMeResponse;
}

export function InboxPage({ me }: InboxPageProps) {
  const { t } = useTranslation();
  const [sortMode, setSortMode] = useState<'ddl' | 'priority'>('ddl');

  const hasAdminScope =
    me.account.is_global_admin ||
    me.admin_team_ids.length > 0 ||
    me.admin_project_ids.length > 0;

  return (
    <div className="grid h-full min-h-[calc(100dvh-3rem)] grid-cols-1 lg:grid-cols-[320px_1fr] xl:grid-cols-[320px_1fr_360px] bg-[var(--surface-primary)]">
      {/* Left Pane: Pending Inbox Sessions */}
      <section className="flex flex-col border-b lg:border-b-0 lg:border-r border-[var(--border-subtle)] bg-[var(--surface-canvas)]">
        <div className="flex items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-4 py-3">
          <div className="flex items-center gap-2">
            <h2 className="text-[13.5px] font-semibold text-[var(--ink-primary)]">
              {t('inbox.paneListTitle')}
            </h2>
            <span className="tabular-nums rounded-full bg-[var(--surface-subtle)] px-2 py-0.5 text-[11.5px] font-medium text-[var(--ink-muted)]">
              0
            </span>
          </div>

          <div
            role="group"
            aria-label={t('inbox.title')}
            className="inline-flex rounded-[var(--radius-sm)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-0.5 text-[12px]"
          >
            <button
              type="button"
              onClick={() => setSortMode('ddl')}
              className={cn(
                'rounded-[3px] px-2 py-0.5 font-medium transition-colors',
                sortMode === 'ddl'
                  ? 'bg-[var(--accent-brand-subtle)] text-[var(--accent-brand-ink)]'
                  : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]',
              )}
            >
              {t('inbox.sortDdl')}
            </button>
            <button
              type="button"
              onClick={() => setSortMode('priority')}
              className={cn(
                'rounded-[3px] px-2 py-0.5 font-medium transition-colors',
                sortMode === 'priority'
                  ? 'bg-[var(--accent-brand-subtle)] text-[var(--accent-brand-ink)]'
                  : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]',
              )}
            >
              {t('inbox.sortPriority')}
            </button>
          </div>
        </div>

        <div className="flex flex-1 flex-col items-center justify-center p-6 text-center">
          <Inbox className="h-6 w-6 text-[var(--ink-muted)]" aria-hidden="true" />
          <p className="mt-2.5 text-[13px] text-[var(--ink-muted)] max-w-[26ch]">
            {t('inbox.subtitle')}
          </p>
        </div>
      </section>

      {/* Center Pane: Session Timeline Workspace */}
      <section className="flex flex-col border-b xl:border-b-0 xl:border-r border-[var(--border-subtle)] bg-[var(--surface-primary)]">
        <div className="border-b border-[var(--border-subtle)] px-5 py-3">
          <h2 className="text-[13.5px] font-semibold text-[var(--ink-primary)]">
            {t('inbox.paneSessionTitle')}
          </h2>
        </div>

        <div className="flex flex-1 items-center justify-center p-6 sm:p-10">
          <div className="w-full max-w-[460px] space-y-6">
            <div className="space-y-2">
              <h3 className="text-[18px] font-semibold text-[var(--ink-primary)]">
                {t('inbox.emptyTitle')}
              </h3>
              <p className="text-[13.5px] leading-6 text-[var(--ink-secondary)]">
                {t('inbox.emptyDesc')}
              </p>
            </div>

            <div className="space-y-2.5">
              <p className="text-[12.5px] font-medium text-[var(--ink-muted)]">
                {t('inbox.quickActionsTitle')}
              </p>
              <div className="divide-y divide-[var(--border-subtle)] rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-canvas)]">
                {me.account.is_global_admin && (
                  <Link
                    to="/admin?tab=invites"
                    className="flex items-center gap-3 px-4 py-3 text-[13.5px] font-medium text-[var(--ink-primary)] transition-colors hover:bg-[var(--surface-hover)]"
                  >
                    <Link2 className="h-4 w-4 text-[var(--accent-brand)] shrink-0" />
                    <span>{t('inbox.actionInvites')}</span>
                  </Link>
                )}
                {hasAdminScope && (
                  <Link
                    to="/admin?tab=teams"
                    className="flex items-center gap-3 px-4 py-3 text-[13.5px] font-medium text-[var(--ink-primary)] transition-colors hover:bg-[var(--surface-hover)]"
                  >
                    <Users className="h-4 w-4 text-[var(--accent-brand)] shrink-0" />
                    <span>{t('inbox.actionTeams')}</span>
                  </Link>
                )}
                <Link
                  to="/settings?tab=agents"
                  className="flex items-center gap-3 px-4 py-3 text-[13.5px] font-medium text-[var(--ink-primary)] transition-colors hover:bg-[var(--surface-hover)]"
                >
                  <Bot className="h-4 w-4 text-[var(--accent-brand)] shrink-0" />
                  <span>{t('inbox.actionAgents')}</span>
                </Link>
              </div>
            </div>
          </div>
        </div>
      </section>

      {/* Right Pane: Task Card Detail Slot */}
      <aside className="hidden xl:flex flex-col bg-[var(--surface-canvas)]">
        <div className="border-b border-[var(--border-subtle)] px-5 py-3">
          <h2 className="text-[13.5px] font-semibold text-[var(--ink-primary)]">
            {t('inbox.paneDetailTitle')}
          </h2>
        </div>
        <div className="flex flex-1 items-center justify-center p-6 text-center">
          <p className="text-[13px] text-[var(--ink-muted)] max-w-[26ch]">
            {t('common.noData')}
          </p>
        </div>
      </aside>
    </div>
  );
}
