import { Clock, AlertTriangle } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { TaskPriority, TaskSummaryDTO } from '@/api/types';
import { cn } from '@/lib/cn';
import { ROLE_TOKEN_VARS } from '@/theme/theme';

const PRIORITY_STYLES: Record<TaskPriority, { bg: string; text: string }> = {
  P0: { bg: 'var(--priority-p0-bg)', text: 'var(--priority-p0-text)' },
  P1: { bg: 'var(--priority-p1-bg)', text: 'var(--priority-p1-text)' },
  P2: { bg: 'var(--priority-p2-bg)', text: 'var(--priority-p2-text)' },
  P3: { bg: 'var(--priority-p3-bg)', text: 'var(--priority-p3-text)' },
};

interface TaskCardProps {
  task: TaskSummaryDTO;
  onClick: (taskId: string) => void;
  showArchiveHint?: boolean;
}

/**
 * Minimal 4-field Kanban card face strictly following PRD §3.2:
 * 1. Card Title
 * 2. Priority badge (P0-P3)
 * 3. Current Stage / Status
 * 4. Time remaining to DDL (or overdue days)
 * Styled with dual-theme calibrated role colors (4px left accent bar).
 */
export function TaskCard({ task, onClick, showArchiveHint = false }: TaskCardProps) {
  const { t } = useTranslation();
  const roleVars = ROLE_TOKEN_VARS[task.viewer_role];
  const priorityStyle = PRIORITY_STYLES[task.priority];

  const isTerminal = task.status === 'completed' || task.status === 'cancelled';
  const isOverdue = !isTerminal && task.status !== 'paused' && task.overdue_days > 0;

  let deadlineLabel: string;
  if (isTerminal) {
    deadlineLabel = t('tasks.card.dueOn', { date: task.planned_due_date });
  } else if (task.overdue_days > 0) {
    deadlineLabel = t('tasks.card.overdueDays', { count: task.overdue_days });
  } else if (task.days_remaining === 0) {
    deadlineLabel = t('tasks.card.dueToday');
  } else {
    deadlineLabel = t('tasks.card.daysLeft', { count: task.days_remaining });
  }

  return (
    <button
      type="button"
      onClick={() => onClick(task.id)}
      data-viewer-role={task.viewer_role}
      data-card-color={task.card_color}
      style={{
        backgroundColor: roleVars.bg,
        borderColor: roleVars.border,
        borderLeftColor: roleVars.bar,
      }}
      className={cn(
        'group block w-full text-left rounded-[var(--radius-lg)] border border-l-[4px] px-3 py-2.5 transition-colors duration-100',
        'hover:brightness-[0.98] dark:hover:brightness-110 focus-visible:outline-2 focus-visible:outline-[var(--border-focus)]',
      )}
    >
      {/* Row 1: Priority + Stage (+ concise dual-role / read-only qualifier when applicable) */}
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 min-w-0 flex-wrap">
          <span
            style={{
              backgroundColor: priorityStyle.bg,
              color: priorityStyle.text,
            }}
            className="inline-flex items-center rounded-[var(--radius-sm)] px-1.5 py-0.5 text-[11px] font-semibold leading-none tabular-nums"
          >
            {task.priority}
          </span>
          <span
            style={{ color: roleVars.text }}
            className="text-[11.5px] font-medium truncate"
          >
            {t(`taskStatus.${task.status}`)}
          </span>
          {showArchiveHint && isTerminal && (
            <span className="rounded-full border border-[var(--border-default)] bg-[var(--surface-primary)] px-1.5 py-0.5 text-[10.5px] font-medium text-[var(--ink-muted)]">
              {t('tasks.searchArchivedBadge')}
            </span>
          )}
        </div>

        {task.dual_badge && task.viewer_role === 'owner' && (
          <span
            style={{ backgroundColor: roleVars.badge, color: roleVars.text }}
            className="shrink-0 rounded-full px-1.5 py-0.5 text-[10.5px] font-medium leading-none"
          >
            {t('tasks.card.dualRoleTag')}
          </span>
        )}
        {task.viewer_role === 'admin_readonly' && (
          <span
            style={{ backgroundColor: roleVars.badge, color: roleVars.text }}
            className="shrink-0 rounded-full px-1.5 py-0.5 text-[10.5px] font-medium leading-none"
          >
            {t('tasks.card.readOnlyTag')}
          </span>
        )}
      </div>

      {/* Row 2: Card Title */}
      <h3 className="mt-2 text-[13.5px] font-semibold leading-5 text-[var(--ink-primary)] line-clamp-2 break-words">
        {task.title}
      </h3>

      {/* Row 3: Time to DDL */}
      <div
        className={cn(
          'mt-2.5 flex items-center gap-1 text-[11.5px] font-medium tabular-nums',
          isOverdue
            ? 'text-[var(--status-danger)]'
            : !isTerminal && task.days_remaining === 0
              ? 'text-[var(--status-warning)]'
              : 'text-[var(--ink-secondary)]',
        )}
      >
        {isOverdue ? (
          <AlertTriangle className="h-3 w-3 shrink-0" aria-hidden="true" />
        ) : (
          <Clock className="h-3 w-3 shrink-0 opacity-80" aria-hidden="true" />
        )}
        <span>{deadlineLabel}</span>
      </div>
    </button>
  );
}
