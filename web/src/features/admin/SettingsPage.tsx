import { Bot, KeyRound, Terminal, User, Webhook } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';
import type { AuthMeResponse } from '@/api/types';
import { AgentIntegrationsSection } from '@/features/admin/AgentIntegrationsSection';
import { AgentsSection } from '@/features/admin/AgentsSection';
import { ProfileSection } from '@/features/admin/ProfileSection';
import { TokensSection } from '@/features/admin/TokensSection';
import { WebhooksSection } from '@/features/admin/WebhooksSection';
import { cn } from '@/lib/cn';

interface SettingsPageProps {
  me: AuthMeResponse;
}

type SettingsTab = 'profile' | 'agents' | 'tokens' | 'webhooks' | 'integrations';

export function SettingsPage({ me }: SettingsPageProps) {
  const { t } = useTranslation();
  const [searchParams, setSearchParams] = useSearchParams();

  const tabs: Array<{ id: SettingsTab; label: string; icon: typeof User }> = [
    { id: 'profile', label: t('settings.tabs.profile'), icon: User },
    { id: 'agents', label: t('settings.tabs.agents'), icon: Bot },
    { id: 'tokens', label: t('settings.tabs.tokens'), icon: KeyRound },
    { id: 'webhooks', label: t('settings.tabs.webhooks'), icon: Webhook },
    { id: 'integrations', label: t('settings.tabs.integrations'), icon: Terminal },
  ];

  const requestedTab = searchParams.get('tab') as SettingsTab | null;
  const activeTab: SettingsTab =
    requestedTab && tabs.some((tab) => tab.id === requestedTab) ? requestedTab : 'profile';

  function selectTab(id: SettingsTab) {
    setSearchParams({ tab: id }, { replace: true });
  }

  return (
    <div className="min-h-full bg-[var(--surface-canvas)]">
      <div className="border-b border-[var(--border-subtle)] bg-[var(--surface-primary)] px-4 pt-5 md:px-6">
        <div className="mx-auto max-w-[1040px] space-y-4">
          <div className="space-y-1">
            <h1 className="text-[20px] font-semibold text-[var(--ink-primary)]">
              {t('settings.title')}
            </h1>
            <p className="text-[13.5px] text-[var(--ink-secondary)]">{t('settings.subtitle')}</p>
          </div>

          <nav
            aria-label={t('settings.title')}
            className="-mb-px flex items-center gap-1 overflow-x-auto"
          >
            {tabs.map((tab) => {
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

      <div className="mx-auto max-w-[1040px] p-4 md:p-6">
        {activeTab === 'profile' && <ProfileSection me={me} />}
        {activeTab === 'agents' && <AgentsSection me={me} />}
        {activeTab === 'tokens' && <TokensSection me={me} />}
        {activeTab === 'webhooks' && <WebhooksSection me={me} />}
        {activeTab === 'integrations' && <AgentIntegrationsSection />}
      </div>
    </div>
  );
}
