import { useQuery } from '@tanstack/react-query';
import { ChevronDown, Loader2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { KanbanColumnDTO, ListTasksParams } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Button } from '@/components/ui/Button';
import { TaskCard } from '@/features/tasks/TaskCard';
import { cn } from '@/lib/cn';
import { type TaskStatusKey, useTaskViewStore } from '@/stores/useTaskViewStore';

const KANBAN_COLUMNS: readonly TaskStatusKey[] = [
  'unstarted',
  'in_progress',
  'pending_review',
  'paused',
  'completed',
  'cancelled',
];

const COLUMN_DOT_COLOR: Record<TaskStatusKey, string> = {
  unstarted: 'bg-[var(--ink-muted)]',
  in_progress: 'bg-[var(--accent-brand)]',
  pending_review: 'bg-[var(--status-warning)]',
  paused: 'bg-[var(--schedule-paused-fill)]',
  completed: 'bg-[var(--status-success)]',
  cancelled: 'bg-[var(--status-danger)]',
};

export function TaskKanbanView() {
  const { t } = useTranslation();
  const teamId = useTaskViewStore((s) => s.teamId);
  const projectId = useTaskViewStore((s) => s.projectId);
  const myRole = useTaskViewStore((s) => s.myRole);
  const due = useTaskViewStore((s) => s.due);
  const priority = useTaskViewStore((s) => s.priority);
  const memberId = useTaskViewStore((s) => s.memberId);
  const completedLimit = useTaskViewStore((s) => s.completedLimit);
  const cancelledLimit = useTaskViewStore((s) => s.cancelledLimit);
  const mobileKanbanStatus = useTaskViewStore((s) => s.mobileKanbanStatus);

  const setSelectedTaskId = useTaskViewStore((s) => s.setSelectedTaskId);
  const setMobileKanbanStatus = useTaskViewStore((s) => s.setMobileKanbanStatus);
  const loadMoreCompleted = useTaskViewStore((s) => s.loadMoreCompleted);
  const loadMoreCancelled = useTaskViewStore((s) => s.loadMoreCancelled);

  const params: ListTasksParams = {
    team_id: teamId || undefined,
    project_id: projectId || undefined,
    my_role: myRole || undefined,
    due: due || undefined,
    priority: priority || undefined,
    member_id: memberId || undefined,
    completed_limit: completedLimit,
    completed_offset: 0,
    cancelled_limit: cancelledLimit,
    cancelled_offset: 0,
  };

  const tasksQuery = useQuery({
    queryKey: queryKeys.tasks(params),
    queryFn: () => api.listTasks(params),
    placeholderData: (prev) => prev,
  });

  if (tasksQuery.isError) {
    return (
      <div className="p-4 md:p-6">
        <Alert tone="error">{formatApiError(tasksQuery.error, t)}</Alert>
      </div>
    );
  }

  if (tasksQuery.isLoading && !tasksQuery.data) {
    return (
      <div className="flex items-center justify-center py-16 text-[13px] text-[var(--ink-muted)] gap-2">
        <Loader2 className="h-4 w-4 animate-spin" />
        <span>{t('app.loading')}</span>
      </div>
    );
  }

  const columns = tasksQuery.data?.columns;

  function renderColumn(status: TaskStatusKey) {
    const col: KanbanColumnDTO = columns?.[status] ?? { items: [], total: 0, has_more: false };
    const remaining = Math.max(0, col.total - col.items.length);
    const isHistoryColumn = status === 'completed' || status === 'cancelled';

    return (
      <section
        key={status}
        data-kanban-column={status}
        className="flex flex-col rounded-[var(--radius-md)] border border-[var(--border-subtle)] bg-[var(--surface-subtle)]/70 min-h-[260px]"
      >
        <header className="flex items-center justify-between gap-2 border-b border-[var(--border-subtle)] px-3 py-2.5">
          <div className="flex items-center gap-2 min-w-0">
            <span
              className={cn('h-2 w-2 rounded-full shrink-0', COLUMN_DOT_COLOR[status])}
              aria-hidden="true"
            />
            <h2 className="truncate text-[13px] font-semibold text-[var(--ink-primary)]">
              {t(`taskStatus.${status}`)}
            </h2>
          </div>
          <span className="tabular-nums rounded-full bg-[var(--surface-primary)] border border-[var(--border-subtle)] px-2 py-0.5 text-[11.5px] font-medium text-[var(--ink-secondary)]">
            {col.total}
          </span>
        </header>

        <div className="flex-1 space-y-2 p-2.5">
          {col.items.length === 0 ? (
            <p className="py-8 text-center text-[12.5px] text-[var(--ink-muted)]">
              {t('tasks.kanban.emptyColumn')}
            </p>
          ) : (
            col.items.map((task) => (
              <TaskCard key={task.id} task={task} onClick={setSelectedTaskId} />
            ))
          )}

          {isHistoryColumn && col.has_more && (
            <Button
              variant="secondary"
              size="sm"
              className="w-full justify-between"
              onClick={status === 'completed' ? loadMoreCompleted : loadMoreCancelled}
            >
              <span className="inline-flex items-center gap-1">
                <ChevronDown className="h-3.5 w-3.5" />
                {t('tasks.kanban.loadMore')}
              </span>
              <span className="tabular-nums text-[11.5px] text-[var(--ink-muted)]">
                {t('tasks.kanban.remainingCount', { count: remaining })}
              </span>
            </Button>
          )}
        </div>
      </section>
    );
  }

  return (
    <div className="p-4 md:p-5">
      {/* Mobile column switcher (< 768px) */}
      <div className="md:hidden space-y-3">
        <div
          role="tablist"
          aria-label={t('tasks.viewKanban')}
          className="flex items-center gap-1.5 overflow-x-auto pb-1"
        >
          {KANBAN_COLUMNS.map((status) => {
            const count = columns?.[status]?.total ?? 0;
            const active = mobileKanbanStatus === status;
            return (
              <button
                key={status}
                type="button"
                role="tab"
                aria-selected={active}
                onClick={() => setMobileKanbanStatus(status)}
                className={cn(
                  'inline-flex shrink-0 items-center gap-1.5 rounded-full border px-3 py-1.5 text-[12.5px] font-medium transition-colors',
                  active
                    ? 'border-[var(--accent-brand-border)] bg-[var(--accent-brand-subtle)] text-[var(--accent-brand-ink)]'
                    : 'border-[var(--border-default)] bg-[var(--surface-primary)] text-[var(--ink-secondary)]',
                )}
              >
                <span className={cn('h-1.5 w-1.5 rounded-full', COLUMN_DOT_COLOR[status])} />
                <span>{t(`taskStatus.${status}`)}</span>
                <span className="tabular-nums opacity-75">{count}</span>
              </button>
            );
          })}
        </div>

        {renderColumn(mobileKanbanStatus)}
      </div>

      {/* Desktop / Tablet 6-column horizontal board */}
      <div className="hidden md:grid grid-flow-col auto-cols-[minmax(252px,1fr)] gap-3 overflow-x-auto pb-2 items-start">
        {KANBAN_COLUMNS.map((status) => renderColumn(status))}
      </div>
    </div>
  );
}
