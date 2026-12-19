import { Database, FolderKanban, Link2, ScrollText, Users, UsersRound, Webhook } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';
import type { AuthMeResponse } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { AccountsSection } from '@/features/admin/AccountsSection';
import { AuditLogsSection } from '@/features/admin/AuditLogsSection';
import { BackupSection } from '@/features/admin/BackupSection';
import { InvitesSection } from '@/features/admin/InvitesSection';
import { ProjectsSection } from '@/features/admin/ProjectsSection';
import { TeamsSection } from '@/features/admin/TeamsSection';
import { WebhooksSection } from '@/features/admin/WebhooksSection';
import { cn } from '@/lib/cn';

interface AdminPageProps {
  me: AuthMeResponse;
}

type AdminTab = 'invites' | 'teams' | 'projects' | 'accounts' | 'webhooks' | 'backup' | 'audit';

export function AdminPage({ me }: AdminPageProps) {
  const { t } = useTranslation();
  const [searchParams, setSearchParams] = useSearchParams();

  const isGlobalAdmin = me.account.is_global_admin;
  const isTeamAdmin = me.admin_team_ids.length > 0;
  const isProjectAdmin = me.admin_project_ids.length > 0;

  const availableTabs: Array<{ id: AdminTab; label: string; icon: typeof Link2 }> = [
    ...(isGlobalAdmin
      ? [{ id: 'invites' as const, label: t('admin.tabs.invites'), icon: Link2 }]
      : []),
    ...(isGlobalAdmin || isTeamAdmin
      ? [{ id: 'teams' as const, label: t('admin.tabs.teams'), icon: UsersRound }]
      : []),
    ...(isGlobalAdmin || isTeamAdmin || isProjectAdmin
      ? [{ id: 'projects' as const, label: t('admin.tabs.projects'), icon: FolderKanban }]
      : []),
    ...(isGlobalAdmin
      ? [{ id: 'accounts' as const, label: t('admin.tabs.accounts'), icon: Users }]
      : []),
    ...(isGlobalAdmin
      ? [{ id: 'webhooks' as const, label: t('admin.tabs.webhooks'), icon: Webhook }]
      : []),
    ...(isGlobalAdmin
      ? [{ id: 'backup' as const, label: t('admin.tabs.backup'), icon: Database }]
      : []),
    ...(isGlobalAdmin
      ? [{ id: 'audit' as const, label: t('admin.tabs.auditLogs'), icon: ScrollText }]
      : []),
  ];

  if (availableTabs.length === 0) {
    return (
      <div className="mx-auto max-w-[820px] p-4 md:p-6">
        <Alert tone="info">{t('admin.noAdminAccess')}</Alert>
      </div>
    );
  }

  const requestedTab = searchParams.get('tab') as AdminTab | null;
  const activeTab: AdminTab =
    requestedTab && availableTabs.some((tab) => tab.id === requestedTab)
      ? requestedTab
      : availableTabs[0]!.id;

  function selectTab(id: AdminTab) {
    setSearchParams({ tab: id }, { replace: true });
  }

  return (
    <div className="min-h-full bg-[var(--surface-canvas)]">
      {/* Header & Section Tabs */}
      <div className="border-b border-[var(--border-subtle)] bg-[var(--surface-primary)] px-4 pt-5 md:px-6">
        <div className="mx-auto max-w-[1040px] space-y-4">
          <div className="space-y-1">
            <h1 className="text-[20px] font-semibold text-[var(--ink-primary)]">
              {t('admin.title')}
            </h1>
            <p className="text-[13.5px] text-[var(--ink-secondary)]">{t('admin.subtitle')}</p>
          </div>

          <nav
            aria-label={t('admin.title')}
            className="-mb-px flex items-center gap-1 overflow-x-auto"
          >
            {availableTabs.map((tab) => {
              const Icon = tab.icon;
              const active = activeTab === tab.id;
              return (
                <button
                  key={tab.id}
                  type="button"
                  onClick={() => selectTab(tab.id)}
                  className={cn(
                    'inline-flex items-center gap-2 whitespace-nowrap border-b-2 px-3 py-2.5 text-[13.5px] font-medium transition-colors',
                    active
                      ? 'border-[var(--accent-brand)] text-[var(--accent-brand-ink)]'
                      : 'border-transparent text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]',
                  )}
                >
                  <Icon className="h-3.5 w-3.5" aria-hidden="true" />
                  {tab.label}
                </button>
              );
            })}
          </nav>
        </div>
      </div>

      {/* Active Admin Section */}
      <div className="mx-auto max-w-[1040px] p-4 md:p-6">
        {activeTab === 'invites' && isGlobalAdmin && <InvitesSection />}
        {activeTab === 'teams' && (isGlobalAdmin || isTeamAdmin) && <TeamsSection me={me} />}
        {activeTab === 'projects' && <ProjectsSection me={me} />}
        {activeTab === 'accounts' && isGlobalAdmin && <AccountsSection me={me} />}
        {activeTab === 'webhooks' && isGlobalAdmin && <WebhooksSection me={me} />}
        {activeTab === 'backup' && isGlobalAdmin && <BackupSection me={me} />}
        {activeTab === 'audit' && isGlobalAdmin && <AuditLogsSection />}
      </div>
    </div>
  );
}
