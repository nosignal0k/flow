import type { ReactNode } from 'react';
import { Bot, Database, Inbox } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { FlowLogo } from '@/components/FlowLogo';
import { PreferencesControls } from '@/components/ui/PreferencesControls';

interface AuthSplitLayoutProps {
  statusLabel: string;
  children: ReactNode;
}

export function AuthSplitLayout({ statusLabel, children }: AuthSplitLayoutProps) {
  const { t } = useTranslation();

  const pillars = [
    {
      icon: Bot,
      title: t('auth.pillars.parityTitle'),
      desc: t('auth.pillars.parityDesc'),
    },
    {
      icon: Inbox,
      title: t('auth.pillars.handoffTitle'),
      desc: t('auth.pillars.handoffDesc'),
    },
    {
      icon: Database,
      title: t('auth.pillars.sovereigntyTitle'),
      desc: t('auth.pillars.sovereigntyDesc'),
    },
  ];

  return (
    <div className="min-h-dvh grid grid-cols-1 lg:grid-cols-[440px_1fr] xl:grid-cols-[480px_1fr] bg-[var(--surface-primary)]">
      {/* Left architectural identity surface */}
      <aside className="hidden lg:flex flex-col justify-between bg-blueprint-grid border-r border-[var(--identity-border)] p-10 text-[var(--identity-ink)]">
        <div className="space-y-12">
          <FlowLogo inverted />

          <div className="space-y-4">
            <h1 className="text-[28px] font-semibold leading-[1.2] tracking-[-0.03em] text-[var(--identity-ink)]">
              {t('app.tagline')}
            </h1>
            <p className="text-[14px] leading-6 text-[var(--identity-muted)] max-w-[38ch]">
              {t('app.description')}
            </p>
          </div>

          <div className="space-y-5 pt-2 border-t border-[var(--identity-border)]">
            {pillars.map((item) => {
              const Icon = item.icon;
              return (
                <div key={item.title} className="flex items-start gap-3">
                  <div className="mt-0.5 flex h-7 w-7 shrink-0 items-center justify-center rounded-[var(--radius-sm)] border border-[var(--identity-border)] bg-[var(--identity-surface-deep)] text-[#93C5FD]">
                    <Icon className="h-3.5 w-3.5" aria-hidden="true" />
                  </div>
                  <div className="space-y-0.5">
                    <h2 className="text-[13.5px] font-medium text-[var(--identity-ink)]">
                      {item.title}
                    </h2>
                    <p className="text-[12.5px] leading-5 text-[var(--identity-muted)]">
                      {item.desc}
                    </p>
                  </div>
                </div>
              );
            })}
          </div>
        </div>

        <div className="flex items-center justify-between pt-6 border-t border-[var(--identity-border)] text-[12px] text-[var(--identity-muted)]">
          <span className="inline-flex items-center gap-2">
            <span className="h-1.5 w-1.5 rounded-full bg-[#4ADE80]" aria-hidden="true" />
            {statusLabel}
          </span>
          <span className="font-mono-code opacity-80">HTTP / OpenAPI / MCP</span>
        </div>
      </aside>

      {/* Right focused form workspace */}
      <main className="flex flex-col min-h-dvh bg-[var(--surface-primary)]">
        <header className="flex items-center justify-between px-5 py-4 lg:justify-end lg:px-8">
          <div className="lg:hidden">
            <FlowLogo />
          </div>
          <PreferencesControls />
        </header>

        <div className="flex flex-1 items-center justify-center px-5 pb-12 pt-4 sm:px-8">
          <div className="w-full max-w-[440px]">{children}</div>
        </div>
      </main>
    </div>
  );
}
