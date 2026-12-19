import { useEffect, useRef } from 'react';
import * as RadixDialog from '@radix-ui/react-dialog';
import { useQuery } from '@tanstack/react-query';
import {
  AlertTriangle,
  ArrowLeft,
  Clock,
  FileText,
  Inbox as InboxIcon,
  Loader2,
  X,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { AuthMeResponse, InboxSessionDTO, TaskPriority } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge, RolePill } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Select } from '@/components/ui/Input';
import { SessionPanel } from '@/features/inbox/SessionPanel';
import { TaskDetailContent } from '@/features/tasks/TaskDetailContent';
import { cn } from '@/lib/cn';
import { useDraftStore } from '@/stores/useDraftStore';
import { useInboxStore } from '@/stores/useInboxStore';
import { ROLE_TOKEN_VARS } from '@/theme/theme';

const PRIORITY_STYLES: Record<TaskPriority, { bg: string; text: string }> = {
  P0: { bg: 'var(--priority-p0-bg)', text: 'var(--priority-p0-text)' },
  P1: { bg: 'var(--priority-p1-bg)', text: 'var(--priority-p1-text)' },
  P2: { bg: 'var(--priority-p2-bg)', text: 'var(--priority-p2-text)' },
  P3: { bg: 'var(--priority-p3-bg)', text: 'var(--priority-p3-text)' },
};

interface InboxPageProps {
  me: AuthMeResponse;
}

export function InboxPage({ me }: InboxPageProps) {
  const { t } = useTranslation();

  const sort = useInboxStore((s) => s.sort);
  const teamId = useInboxStore((s) => s.teamId);
  const projectId = useInboxStore((s) => s.projectId);
  const selectedTaskId = useInboxStore((s) => s.selectedTaskId);
  const mobileDetailOpen = useInboxStore((s) => s.mobileDetailOpen);

  const setSort = useInboxStore((s) => s.setSort);
  const setTeamId = useInboxStore((s) => s.setTeamId);
  const setProjectId = useInboxStore((s) => s.setProjectId);
  const setSelectedTaskId = useInboxStore((s) => s.setSelectedTaskId);
  const setMobileDetailOpen = useInboxStore((s) => s.setMobileDetailOpen);

  const prevSessionIdsRef = useRef<string[]>([]);

  const inboxParams = {
    sort,
    team_id: teamId || undefined,
    project_id: projectId || undefined,
  };

  const inboxQuery = useQuery({
    queryKey: queryKeys.inbox(inboxParams),
    queryFn: () => api.listInbox(inboxParams),
  });

  const teamsQuery = useQuery({
    queryKey: queryKeys.teams,
    queryFn: () => api.listTeams(),
    staleTime: 30_000,
  });

  const projectsQuery = useQuery({
    queryKey: queryKeys.projects(teamId || undefined),
    queryFn: () => api.listProjects(teamId || undefined),
    staleTime: 30_000,
  });

  const selectedTaskQuery = useQuery({
    queryKey: queryKeys.taskDetail(selectedTaskId ?? ''),
    queryFn: () => api.getTask(selectedTaskId!),
    enabled: Boolean(selectedTaskId),
  });

  const sessions = inboxQuery.data?.sessions ?? [];
  const teams = teamsQuery.data?.teams ?? [];
  const projects = projectsQuery.data?.projects ?? [];

  function pickNextSessionAfterRemoval(removedTaskId: string, currentSessions: InboxSessionDTO[]) {
    if (currentSessions.length === 0) {
      return null;
    }
    const prevIds = prevSessionIdsRef.current;
    const prevIdx = prevIds.indexOf(removedTaskId);
    if (prevIdx >= 0) {
      // Find first session after prevIdx in previous order that still exists
      for (let i = prevIdx + 1; i < prevIds.length; i += 1) {
        const candidate = prevIds[i];
        if (candidate && currentSessions.some((s) => s.task.id === candidate)) {
          return candidate;
        }
      }
    }
    return currentSessions[0]?.task.id ?? null;
  }

  // Auto-select on desktop initial load & auto-advance when current session leaves Inbox
  // (strictly intercepted whenever user has an active or superseded draft on that task!).
  useEffect(() => {
    if (!inboxQuery.data) return;

    const currentIds = sessions.map((s) => s.task.id);
    const isDesktop =
      typeof window !== 'undefined' &&
      typeof window.matchMedia === 'function' &&
      window.matchMedia('(min-width: 1024px)').matches;

    if (!selectedTaskId) {
      if (isDesktop && currentIds.length > 0) {
        setSelectedTaskId(currentIds[0]!);
      }
      prevSessionIdsRef.current = currentIds;
      return;
    }

    const stillInInbox = currentIds.includes(selectedTaskId);
    const wasInInbox = prevSessionIdsRef.current.includes(selectedTaskId);

    if (!stillInInbox && wasInInbox) {
      const draftState = useDraftStore.getState();
      const protectedDraft =
        draftState.hasActiveDraftForTask(selectedTaskId) ||
        draftState.getSupersededDraftsForTask(selectedTaskId).length > 0;

      if (!protectedDraft) {
        setSelectedTaskId(pickNextSessionAfterRemoval(selectedTaskId, sessions));
      }
    }

    prevSessionIdsRef.current = currentIds;
  }, [inboxQuery.data, sessions, selectedTaskId, setSelectedTaskId]);

  function handleInboxItemsResolved(completedTaskId: string) {
    // Re-evaluate auto-advance once queries settle (e.g. after discarding a superseded draft)
    window.setTimeout(() => {
      const latest = useInboxStore.getState().selectedTaskId;
      if (latest !== completedTaskId) return;
      const latestSessions = inboxQuery.data?.sessions ?? [];
      if (latestSessions.some((s) => s.task.id === completedTaskId)) return;

      const draftState = useDraftStore.getState();
      const stillProtected =
        draftState.hasActiveDraftForTask(completedTaskId) ||
        draftState.getSupersededDraftsForTask(completedTaskId).length > 0;

      if (!stillProtected) {
        setSelectedTaskId(pickNextSessionAfterRemoval(completedTaskId, latestSessions));
      }
    }, 0);
  }

  const activeSession = sessions.find((s) => s.task.id === selectedTaskId);
  const activeTaskSummary = activeSession?.task ?? selectedTaskQuery.data?.task;

  return (
    <div className="flex h-[calc(100dvh-3rem-3.5rem)] md:h-[calc(100dvh-3rem)] w-full overflow-hidden bg-[var(--surface-primary)]">
      {/* LEFT PANE: Inbox Session List (Desktop fixed 320px; Mobile full screen when no task selected) */}
      <section
        aria-label={t('inbox.paneListTitle')}
        className={cn(
          'flex h-full flex-col border-r border-[var(--border-subtle)] bg-[var(--surface-canvas)]',
          'lg:w-[320px] lg:shrink-0 lg:flex',
          selectedTaskId ? 'hidden lg:flex' : 'flex w-full',
        )}
      >
        {/* List Header: Title + Sort Toggle */}
        <div className="shrink-0 space-y-2 border-b border-[var(--border-subtle)] p-3">
          <div className="flex items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <h2 className="text-[13.5px] font-semibold text-[var(--ink-primary)]">
                {t('inbox.paneListTitle')}
              </h2>
              <span className="tabular-nums rounded-full bg-[var(--surface-subtle)] border border-[var(--border-subtle)] px-2 py-0.5 text-[11.5px] font-medium text-[var(--ink-secondary)]">
                {sessions.length}
              </span>
            </div>

            <div
              role="group"
              aria-label={t('inbox.title')}
              className="inline-flex rounded-[var(--radius-sm)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-0.5 text-[11.5px]"
            >
              <button
                type="button"
                onClick={() => setSort('ddl')}
                className={cn(
                  'rounded-[3px] px-2 py-0.5 font-medium transition-colors',
                  sort === 'ddl'
                    ? 'bg-[var(--accent-brand-subtle)] text-[var(--accent-brand-ink)]'
                    : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]',
                )}
              >
                {t('inbox.sortDdl')}
              </button>
              <button
                type="button"
                onClick={() => setSort('priority')}
                className={cn(
                  'rounded-[3px] px-2 py-0.5 font-medium transition-colors',
                  sort === 'priority'
                    ? 'bg-[var(--accent-brand-subtle)] text-[var(--accent-brand-ink)]'
                    : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]',
                )}
              >
                {t('inbox.sortPriority')}
              </button>
            </div>
          </div>

          {/* Cascading Team -> Project Filters */}
          <div className="grid grid-cols-2 gap-1.5">
            <Select
              aria-label={t('tasks.filters.team')}
              value={teamId}
              onChange={(e) => setTeamId(e.target.value)}
              className="h-7 text-[12px] px-2"
            >
              <option value="">{t('tasks.filters.allTeams')}</option>
              {teams.map((team) => (
                <option key={team.id} value={team.id}>
                  {team.name}
                </option>
              ))}
            </Select>
            <Select
              aria-label={t('tasks.filters.project')}
              value={projectId}
              onChange={(e) => setProjectId(e.target.value)}
              className="h-7 text-[12px] px-2"
            >
              <option value="">{t('tasks.filters.allProjects')}</option>
              {projects.map((proj) => (
                <option key={proj.id} value={proj.id}>
                  {proj.name}
                </option>
              ))}
            </Select>
          </div>
        </div>

        {/* Scrollable Session Rows */}
        <div className="flex-1 overflow-y-auto divide-y divide-[var(--border-subtle)]">
          {inboxQuery.isError && (
            <div className="p-3">
              <Alert tone="error">{formatApiError(inboxQuery.error, t)}</Alert>
            </div>
          )}

          {inboxQuery.isLoading && !inboxQuery.data ? (
            <div className="flex items-center justify-center py-12 text-[13px] text-[var(--ink-muted)] gap-2">
              <Loader2 className="h-4 w-4 animate-spin" />
              <span>{t('app.loading')}</span>
            </div>
          ) : sessions.length === 0 ? (
            <div className="flex flex-col items-center justify-center p-8 text-center space-y-2">
              <InboxIcon className="h-6 w-6 text-[var(--ink-muted)] opacity-70" />
              <p className="text-[13.5px] font-medium text-[var(--ink-primary)]">
                {t('inbox.emptyTitle')}
              </p>
              <p className="text-[12.5px] text-[var(--ink-muted)] max-w-[26ch]">
                {t('inbox.emptyDesc')}
              </p>
            </div>
          ) : (
            sessions.map((session) => (
              <InboxSessionRow
                key={session.task.id}
                session={session}
                selected={session.task.id === selectedTaskId}
                onSelect={() => setSelectedTaskId(session.task.id)}
              />
            ))
          )}
        </div>
      </section>

      {/* CENTER PANE: Live Session Timeline + Pending Actions + Composer */}
      <section
        aria-label={t('inbox.paneSessionTitle')}
        className={cn(
          'flex h-full min-w-0 flex-1 flex-col bg-[var(--surface-primary)]',
          'lg:flex xl:border-r xl:border-[var(--border-subtle)]',
          selectedTaskId ? 'flex' : 'hidden lg:flex',
        )}
      >
        {selectedTaskId ? (
          <>
            {/* Session Top Header (Mobile back button + tappable card title to open Detail Drawer!) */}
            <header className="flex shrink-0 items-center justify-between gap-2 border-b border-[var(--border-subtle)] bg-[var(--surface-primary)] px-3.5 py-2.5">
              <div className="flex items-center gap-2 min-w-0">
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setSelectedTaskId(null)}
                  className="lg:hidden px-1.5"
                >
                  <ArrowLeft className="h-4 w-4" />
                  <span>{t('inbox.backToList')}</span>
                </Button>

                <button
                  type="button"
                  onClick={() => setMobileDetailOpen(true)}
                  className="min-w-0 text-left group xl:cursor-default"
                >
                  <div className="flex items-center gap-1.5 min-w-0">
                    {activeTaskSummary && (
                      <span
                        style={{
                          backgroundColor: PRIORITY_STYLES[activeTaskSummary.priority].bg,
                          color: PRIORITY_STYLES[activeTaskSummary.priority].text,
                        }}
                        className="shrink-0 rounded-[var(--radius-sm)] px-1.5 py-0.5 text-[10.5px] font-semibold tabular-nums"
                      >
                        {activeTaskSummary.priority}
                      </span>
                    )}
                    <h2 className="truncate text-[14px] font-semibold text-[var(--ink-primary)] group-hover:underline xl:group-hover:no-underline">
                      {activeTaskSummary?.title ?? t('app.loading')}
                    </h2>
                  </div>
                  {activeTaskSummary && (
                    <p className="truncate text-[11.5px] text-[var(--ink-muted)]">
                      {activeTaskSummary.team_name} / {activeTaskSummary.project_name}
                    </p>
                  )}
                </button>
              </div>

              <Button
                variant="secondary"
                size="sm"
                onClick={() => setMobileDetailOpen(true)}
                className="xl:hidden shrink-0"
              >
                <FileText className="h-3.5 w-3.5" />
                {t('inbox.viewDetails')}
              </Button>
            </header>

            <div className="flex-1 min-h-0">
              <SessionPanel
                taskId={selectedTaskId}
                me={me}
                onInboxItemsResolved={handleInboxItemsResolved}
              />
            </div>
          </>
        ) : (
          <div className="flex flex-1 flex-col items-center justify-center p-8 text-center space-y-2">
            <InboxIcon className="h-7 w-7 text-[var(--ink-muted)] opacity-60" />
            <p className="text-[14px] font-medium text-[var(--ink-primary)]">
              {sessions.length === 0 ? t('inbox.emptyTitle') : t('inbox.paneSessionTitle')}
            </p>
            <p className="text-[13px] text-[var(--ink-muted)] max-w-[34ch]">
              {sessions.length === 0 ? t('inbox.emptyDesc') : t('inbox.selectSessionHint')}
            </p>
          </div>
        )}
      </section>

      {/* RIGHT PANE: Embedded Card Detail Panel (Desktop >= 1280px) */}
      <aside
        aria-label={t('inbox.paneDetailTitle')}
        className="hidden xl:flex h-full w-[380px] shrink-0 flex-col bg-[var(--surface-primary)]"
      >
        <div className="shrink-0 border-b border-[var(--border-subtle)] px-4 py-3 flex items-center justify-between gap-2">
          <h2 className="text-[13.5px] font-semibold text-[var(--ink-primary)]">
            {t('inbox.paneDetailTitle')}
          </h2>
          {activeTaskSummary && (
            <RolePill
              role={activeTaskSummary.viewer_role}
              label={
                activeTaskSummary.dual_badge && activeTaskSummary.viewer_role === 'owner'
                  ? t('roles.creator_owner')
                  : t(`roles.${activeTaskSummary.viewer_role}`)
              }
            />
          )}
        </div>
        <div className="flex-1 overflow-y-auto p-4">
          {selectedTaskId ? (
            <TaskDetailContent taskId={selectedTaskId} />
          ) : (
            <p className="py-12 text-center text-[13px] text-[var(--ink-muted)]">
              {t('common.noData')}
            </p>
          )}
        </div>
      </aside>

      {/* MOBILE / TABLET CARD DETAIL OVERLAY DRAWER (< 1280px)
          SessionPanel remains mounted underneath so composer drafts & scroll position NEVER reset! */}
      {selectedTaskId && (
        <RadixDialog.Root open={mobileDetailOpen} onOpenChange={setMobileDetailOpen}>
          <RadixDialog.Portal>
            <RadixDialog.Overlay className="fixed inset-0 z-50 bg-[var(--surface-overlay)] backdrop-blur-[1px]" />
            <RadixDialog.Content
              aria-describedby={undefined}
              className="fixed inset-y-0 right-0 z-50 flex w-full max-w-[540px] flex-col border-l border-[var(--border-default)] bg-[var(--surface-primary)] shadow-[var(--shadow-dialog)] focus:outline-none"
            >
              <div className="flex items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-4 py-3">
                <RadixDialog.Title className="truncate text-[15px] font-semibold text-[var(--ink-primary)]">
                  {activeTaskSummary?.title ?? t('inbox.paneDetailTitle')}
                </RadixDialog.Title>
                <RadixDialog.Close asChild>
                  <Button variant="ghost" size="icon" aria-label={t('common.close')}>
                    <X className="h-4 w-4" />
                  </Button>
                </RadixDialog.Close>
              </div>
              <div className="flex-1 overflow-y-auto p-4">
                <TaskDetailContent taskId={selectedTaskId} />
              </div>
            </RadixDialog.Content>
          </RadixDialog.Portal>
        </RadixDialog.Root>
      )}
    </div>
  );
}

interface InboxSessionRowProps {
  session: InboxSessionDTO;
  selected: boolean;
  onSelect: () => void;
}

function InboxSessionRow({ session, selected, onSelect }: InboxSessionRowProps) {
  const { t } = useTranslation();
  const { task } = session;
  const roleVars = ROLE_TOKEN_VARS[task.viewer_role];
  const prioStyle = PRIORITY_STYLES[task.priority];
  const primaryAction = session.items[0]?.action_type ?? 'reply';

  const isOverdue = task.overdue_days > 0;
  const ddlText = isOverdue
    ? t('tasks.card.overdueDays', { count: task.overdue_days })
    : task.days_remaining === 0
      ? t('tasks.card.dueToday')
      : t('tasks.card.daysLeft', { count: task.days_remaining });

  return (
    <button
      type="button"
      onClick={onSelect}
      data-inbox-session={task.id}
      style={{ borderLeftColor: roleVars.bar }}
      className={cn(
        'block w-full border-l-[4px] px-3 py-3 text-left transition-colors',
        selected
          ? 'bg-[var(--surface-primary)] ring-1 ring-inset ring-[var(--border-default)]'
          : 'hover:bg-[var(--surface-hover)]/70',
      )}
    >
      {/* Top row: Priority + Action needed + Pending count */}
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 min-w-0">
          <span
            style={{ backgroundColor: prioStyle.bg, color: prioStyle.text }}
            className="shrink-0 rounded-[var(--radius-sm)] px-1.5 py-0.5 text-[10.5px] font-semibold tabular-nums leading-none"
          >
            {task.priority}
          </span>
          <Badge tone="brand" className="truncate">
            {t(`inbox.actionSummary.${primaryAction}`)}
          </Badge>
        </div>

        <span className="shrink-0 tabular-nums rounded-full bg-[var(--accent-brand)] px-1.5 py-0.5 text-[10.5px] font-semibold leading-none text-[var(--ink-inverse)]">
          {session.pending_count}
        </span>
      </div>

      {/* Card Title */}
      <p className="mt-1.5 text-[13.5px] font-semibold leading-5 text-[var(--ink-primary)] line-clamp-2">
        {task.title}
      </p>

      {/* Bottom row: Who is waiting + DDL countdown */}
      <div className="mt-2 flex items-center justify-between gap-2 text-[11.5px]">
        <span className="truncate text-[var(--ink-secondary)]">
          {session.waiting_on.length > 0
            ? `${t('inbox.waitingOnPrefix')} ${session.waiting_on.join(', ')}`
            : task.project_name}
        </span>

        <span
          className={cn(
            'inline-flex shrink-0 items-center gap-1 font-medium tabular-nums',
            isOverdue ? 'text-[var(--status-danger)]' : 'text-[var(--ink-muted)]',
          )}
        >
          {isOverdue ? (
            <AlertTriangle className="h-3 w-3 shrink-0" />
          ) : (
            <Clock className="h-3 w-3 shrink-0" />
          )}
          {ddlText}
        </span>
      </div>
    </button>
  );
}
