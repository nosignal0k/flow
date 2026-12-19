import { useState } from 'react';
import * as DropdownMenu from '@radix-ui/react-dropdown-menu';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  CheckSquare,
  Inbox,
  LogOut,
  Menu,
  PanelLeftClose,
  PanelLeftOpen,
  Settings,
  Shield,
  X,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { api } from '@/api/endpoints';
import { queryKeys } from '@/api/queries';
import { useFlowSSE } from '@/api/sse';
import type { AuthMeResponse } from '@/api/types';
import { FlowLogo } from '@/components/FlowLogo';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { PreferencesControls } from '@/components/ui/PreferencesControls';
import type { Locale } from '@/i18n';
import { cn } from '@/lib/cn';
import { useInboxStore } from '@/stores/useInboxStore';
import { usePreferencesStore } from '@/stores/usePreferencesStore';
import type { ThemeMode } from '@/theme/theme';

interface AppShellProps {
  me: AuthMeResponse;
}

export function AppShell({ me }: AppShellProps) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const queryClient = useQueryClient();
  const sidebarCollapsed = usePreferencesStore((s) => s.sidebarCollapsed);
  const toggleSidebar = usePreferencesStore((s) => s.toggleSidebar);
  const sseStatus = useInboxStore((s) => s.sseStatus);
  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);

  // Maintain live SSE stream while authenticated
  useFlowSSE(true);

  const inboxCountQuery = useQuery({
    queryKey: queryKeys.inbox({ sort: 'ddl' }),
    queryFn: () => api.listInbox({ sort: 'ddl' }),
    staleTime: 30_000,
  });
  const inboxSessionCount = inboxCountQuery.data?.sessions.length ?? 0;

  const hasAdminScope =
    me.account.is_global_admin ||
    me.admin_team_ids.length > 0 ||
    me.admin_project_ids.length > 0;

  const prefMutation = useMutation({
    mutationFn: api.updateMe,
    onSuccess: (res) => {
      queryClient.setQueryData<AuthMeResponse>(queryKeys.me, (old) =>
        old ? { ...old, account: res.account } : old,
      );
    },
  });

  const logoutMutation = useMutation({
    mutationFn: api.logout,
    onSettled: () => {
      queryClient.removeQueries({ queryKey: queryKeys.me });
      queryClient.clear();
      navigate('/login', { replace: true });
    },
  });

  function handlePersistTheme(theme: ThemeMode) {
    prefMutation.mutate({ theme });
  }

  function handlePersistLocale(locale: Locale) {
    prefMutation.mutate({ locale });
  }

  const navItems = [
    { to: '/inbox', label: t('nav.inbox'), icon: Inbox, show: true },
    { to: '/tasks', label: t('nav.tasks'), icon: CheckSquare, show: true },
    { to: '/admin', label: t('nav.admin'), icon: Shield, show: hasAdminScope },
    { to: '/settings', label: t('nav.settings'), icon: Settings, show: true },
  ].filter((item) => item.show);

  const activeNav = navItems.find((item) => location.pathname.startsWith(item.to));

  const roleLabel = me.account.is_global_admin
    ? t('roles.global_admin')
    : me.admin_team_ids.length > 0
      ? t('roles.team_admin')
      : me.admin_project_ids.length > 0
        ? t('roles.project_admin')
        : t('roles.member');

  const initials = (me.account.display_name || me.account.username)
    .slice(0, 2)
    .toUpperCase();

  return (
    <div className="flex h-dvh w-full overflow-hidden bg-[var(--surface-canvas)] text-[var(--ink-primary)]">
      {/* Desktop Sidebar Rail */}
      <aside
        className={cn(
          'hidden md:flex flex-col shrink-0 border-r border-[var(--border-subtle)] bg-[var(--surface-subtle)] transition-[width] duration-150',
          sidebarCollapsed ? 'w-[60px]' : 'w-[224px]',
        )}
      >
        <div
          className={cn(
            'flex h-12 items-center border-b border-[var(--border-subtle)] px-3',
            sidebarCollapsed ? 'justify-center' : 'justify-between',
          )}
        >
          <NavLink to="/inbox" className="focus-visible:outline-none">
            <FlowLogo compact={sidebarCollapsed} />
          </NavLink>
          {!sidebarCollapsed && (
            <Button
              variant="ghost"
              size="icon"
              onClick={toggleSidebar}
              aria-label={t('nav.collapseSidebar')}
              title={t('nav.collapseSidebar')}
              className="h-7 w-7"
            >
              <PanelLeftClose className="h-4 w-4" />
            </Button>
          )}
        </div>

        <nav className="flex-1 space-y-1 p-2" aria-label={t('nav.menu')}>
          {navItems.map((item) => {
            const Icon = item.icon;
            return (
              <NavLink
                key={item.to}
                to={item.to}
                title={sidebarCollapsed ? item.label : undefined}
                className={({ isActive }) =>
                  cn(
                    'group relative flex items-center gap-2.5 rounded-[var(--radius-md)] px-2.5 py-2 text-[13.5px] font-medium transition-colors',
                    sidebarCollapsed && 'justify-center px-0',
                    isActive
                      ? 'bg-[var(--surface-primary)] text-[var(--ink-primary)] shadow-2xs ring-1 ring-[var(--border-subtle)]'
                      : 'text-[var(--ink-secondary)] hover:bg-[var(--surface-hover)] hover:text-[var(--ink-primary)]',
                  )
                }
              >
                {({ isActive }) => (
                  <>
                    {isActive && (
                      <span
                        className="absolute left-0 top-1.5 bottom-1.5 w-[2.5px] rounded-r bg-[var(--accent-brand)]"
                        aria-hidden="true"
                      />
                    )}
                    <Icon
                      className={cn(
                        'h-4 w-4 shrink-0',
                        isActive ? 'text-[var(--accent-brand)]' : 'text-[var(--ink-muted)]',
                      )}
                      aria-hidden="true"
                    />
                    {!sidebarCollapsed && <span className="truncate flex-1">{item.label}</span>}
                    {item.to === '/inbox' && inboxSessionCount > 0 && (
                      <span
                        data-testid="inbox-nav-count"
                        className={cn(
                          'tabular-nums rounded-full bg-[var(--accent-brand)] text-[var(--ink-inverse)] text-[10.5px] font-semibold leading-none',
                          sidebarCollapsed
                            ? 'absolute right-1.5 top-1.5 px-1 py-0.5'
                            : 'px-1.5 py-0.5',
                        )}
                      >
                        {inboxSessionCount}
                      </span>
                    )}
                  </>
                )}
              </NavLink>
            );
          })}
        </nav>

        <div className="border-t border-[var(--border-subtle)] p-2 space-y-1.5">
          {sidebarCollapsed && (
            <Button
              variant="ghost"
              size="icon"
              onClick={toggleSidebar}
              aria-label={t('nav.expandSidebar')}
              title={t('nav.expandSidebar')}
              className="w-full h-8"
            >
              <PanelLeftOpen className="h-4 w-4" />
            </Button>
          )}

          <DropdownMenu.Root>
            <DropdownMenu.Trigger asChild>
              <button
                type="button"
                className={cn(
                  'flex w-full items-center gap-2.5 rounded-[var(--radius-md)] px-2 py-1.5 text-left transition-colors hover:bg-[var(--surface-hover)]',
                  sidebarCollapsed && 'justify-center px-0',
                )}
              >
                <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[var(--accent-brand-subtle)] text-[11.5px] font-semibold text-[var(--accent-brand-ink)] border border-[var(--accent-brand-border)]">
                  {initials}
                </span>
                {!sidebarCollapsed && (
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-[13px] font-medium text-[var(--ink-primary)]">
                      {me.account.display_name}
                    </span>
                    <span className="block truncate text-[11.5px] text-[var(--ink-muted)]">
                      {roleLabel}
                    </span>
                  </span>
                )}
              </button>
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <DropdownMenu.Content
                side="top"
                align="start"
                sideOffset={6}
                className="z-50 min-w-[200px] rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-elevated)] p-1 shadow-[var(--shadow-popover)]"
              >
                <div className="px-2.5 py-2 border-b border-[var(--border-subtle)]">
                  <p className="text-[13px] font-medium text-[var(--ink-primary)] truncate">
                    {me.account.display_name}
                  </p>
                  <p className="font-mono-code text-[11.5px] text-[var(--ink-muted)] truncate">
                    @{me.account.username}
                  </p>
                </div>
                <DropdownMenu.Item
                  onSelect={() => navigate('/settings')}
                  className="mt-1 flex cursor-pointer items-center gap-2 rounded-[var(--radius-sm)] px-2.5 py-1.5 text-[13px] text-[var(--ink-primary)] outline-none hover:bg-[var(--surface-hover)]"
                >
                  <Settings className="h-3.5 w-3.5" />
                  {t('nav.settings')}
                </DropdownMenu.Item>
                <DropdownMenu.Item
                  onSelect={() => logoutMutation.mutate()}
                  className="flex cursor-pointer items-center gap-2 rounded-[var(--radius-sm)] px-2.5 py-1.5 text-[13px] text-[var(--status-danger)] outline-none hover:bg-[var(--status-danger-subtle)]"
                >
                  <LogOut className="h-3.5 w-3.5" />
                  {t('nav.signOut')}
                </DropdownMenu.Item>
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
        </div>
      </aside>

      {/* Main Content Area */}
      <div className="flex flex-1 flex-col min-w-0">
        {/* Top Utility Bar */}
        <header className="flex h-12 shrink-0 items-center justify-between border-b border-[var(--border-subtle)] bg-[var(--surface-primary)] px-4 md:px-5">
          <div className="flex items-center gap-3 min-w-0">
            <div className="md:hidden">
              <FlowLogo compact />
            </div>
            <h1 className="truncate text-[14.5px] font-semibold text-[var(--ink-primary)]">
              {activeNav?.label ?? t('app.name')}
            </h1>
            {me.account.is_global_admin && (
              <Badge tone="brand" className="hidden sm:inline-flex">
                {t('roles.global_admin')}
              </Badge>
            )}
          </div>

          <div className="flex items-center gap-1.5">
            <span
              data-sse-status={sseStatus}
              title={
                sseStatus === 'connected'
                  ? t('inbox.sseConnected')
                  : sseStatus === 'reconnecting'
                    ? t('inbox.sseReconnecting')
                    : t('inbox.sseConnecting')
              }
              className="hidden sm:inline-flex items-center gap-1.5 rounded-full border border-[var(--border-subtle)] bg-[var(--surface-canvas)] px-2 py-0.5 text-[11px] font-medium text-[var(--ink-muted)]"
            >
              <span
                className={cn(
                  'h-1.5 w-1.5 rounded-full',
                  sseStatus === 'connected'
                    ? 'bg-[var(--status-success)]'
                    : sseStatus === 'reconnecting'
                      ? 'bg-[var(--status-warning)]'
                      : 'bg-[var(--ink-muted)]',
                )}
              />
              <span>
                {sseStatus === 'connected'
                  ? t('inbox.sseConnected')
                  : sseStatus === 'reconnecting'
                    ? t('inbox.sseReconnecting')
                    : t('inbox.sseConnecting')}
              </span>
            </span>
            <PreferencesControls
              onPersistTheme={handlePersistTheme}
              onPersistLocale={handlePersistLocale}
            />
            <Button
              variant="ghost"
              size="icon"
              className="md:hidden"
              onClick={() => setMobileMenuOpen((v) => !v)}
              aria-label={t('nav.menu')}
            >
              {mobileMenuOpen ? <X className="h-4 w-4" /> : <Menu className="h-4 w-4" />}
            </Button>
          </div>
        </header>

        {/* Mobile Drawer Overlay */}
        {mobileMenuOpen && (
          <div className="md:hidden border-b border-[var(--border-subtle)] bg-[var(--surface-primary)] px-4 py-3 space-y-3">
            <div className="flex items-center justify-between">
              <div className="min-w-0">
                <p className="text-[13.5px] font-medium text-[var(--ink-primary)] truncate">
                  {me.account.display_name}
                </p>
                <div className="mt-0.5 flex items-center gap-2">
                  <span className="font-mono-code text-[12px] text-[var(--ink-muted)] truncate">
                    @{me.account.username}
                  </span>
                  <Badge tone="neutral">{roleLabel}</Badge>
                </div>
              </div>
              <Button
                variant="danger-subtle"
                size="sm"
                loading={logoutMutation.isPending}
                onClick={() => logoutMutation.mutate()}
              >
                <LogOut className="h-3.5 w-3.5" />
                {t('nav.signOut')}
              </Button>
            </div>
          </div>
        )}

        {/* Workspace Outlet */}
        <main className="flex-1 overflow-y-auto pb-16 md:pb-0">
          <Outlet />
        </main>
      </div>

      {/* Mobile Bottom Navigation */}
      <nav
        aria-label={t('nav.menu')}
        className="fixed bottom-0 inset-x-0 z-40 flex md:hidden h-14 items-center justify-around border-t border-[var(--border-subtle)] bg-[var(--surface-primary)] px-2"
      >
        {navItems.map((item) => {
          const Icon = item.icon;
          return (
            <NavLink
              key={item.to}
              to={item.to}
              className={({ isActive }) =>
                cn(
                  'flex flex-1 flex-col items-center justify-center gap-0.5 py-1.5 text-[11px] font-medium transition-colors',
                  isActive ? 'text-[var(--accent-brand)]' : 'text-[var(--ink-muted)]',
                )
              }
            >
              <span className="relative">
                <Icon className="h-4 w-4" aria-hidden="true" />
                {item.to === '/inbox' && inboxSessionCount > 0 && (
                  <span className="absolute -right-2 -top-1.5 tabular-nums rounded-full bg-[var(--accent-brand)] px-1 text-[9.5px] font-semibold leading-3.5 text-[var(--ink-inverse)]">
                    {inboxSessionCount}
                  </span>
                )}
              </span>
              <span>{item.label}</span>
            </NavLink>
          );
        })}
      </nav>
    </div>
  );
}
