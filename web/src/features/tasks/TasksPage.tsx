import { useState } from 'react';
import { Calendar, Columns3, GanttChart, Plus } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { AuthMeResponse } from '@/api/types';
import { Button } from '@/components/ui/Button';
import { CreateTaskDialog } from '@/features/tasks/CreateTaskDialog';
import { TaskCalendarView } from '@/features/tasks/TaskCalendarView';
import { TaskDetailDrawer } from '@/features/tasks/TaskDetailDrawer';
import { TaskFilterBar } from '@/features/tasks/TaskFilterBar';
import { TaskGanttView } from '@/features/tasks/TaskGanttView';
import { TaskKanbanView } from '@/features/tasks/TaskKanbanView';
import { TaskSearchResults } from '@/features/tasks/TaskSearchResults';
import { cn } from '@/lib/cn';
import { useTaskViewStore } from '@/stores/useTaskViewStore';

interface TasksPageProps {
  me: AuthMeResponse;
}

export function TasksPage({ me }: TasksPageProps) {
  const { t } = useTranslation();
  const [createOpen, setCreateOpen] = useState(false);

  const view = useTaskViewStore((s) => s.view);
  const setView = useTaskViewStore((s) => s.setView);
  const projectId = useTaskViewStore((s) => s.projectId);
  const searchQuery = useTaskViewStore((s) => s.searchQuery);
  const selectedTaskId = useTaskViewStore((s) => s.selectedTaskId);
  const setSelectedTaskId = useTaskViewStore((s) => s.setSelectedTaskId);

  const trimmedSearch = searchQuery.trim();

  const views = [
    { id: 'kanban' as const, label: t('tasks.viewKanban'), icon: Columns3 },
    { id: 'calendar' as const, label: t('tasks.viewCalendar'), icon: Calendar },
    { id: 'gantt' as const, label: t('tasks.viewGantt'), icon: GanttChart },
  ];

  return (
    <div className="flex flex-col min-h-full bg-[var(--surface-canvas)]">
      {/* Top View Switcher & Create Task Action */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] bg-[var(--surface-primary)] px-4 py-2.5 md:px-6">
        <div
          role="tablist"
          aria-label={t('tasks.title')}
          className="inline-flex rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-subtle)] p-0.5"
        >
          {views.map((item) => {
            const Icon = item.icon;
            const active = view === item.id;
            return (
              <button
                key={item.id}
                role="tab"
                type="button"
                aria-selected={active}
                onClick={() => setView(item.id)}
                className={cn(
                  'inline-flex items-center gap-1.5 rounded-[var(--radius-sm)] px-3 py-1.5 text-[13px] font-medium transition-colors',
                  active
                    ? 'bg-[var(--surface-primary)] text-[var(--ink-primary)] shadow-2xs'
                    : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]',
                )}
              >
                <Icon className="h-3.5 w-3.5" aria-hidden="true" />
                {item.label}
              </button>
            );
          })}
        </div>

        <Button variant="primary" size="sm" onClick={() => setCreateOpen(true)}>
          <Plus className="h-3.5 w-3.5" />
          {t('tasks.createButton')}
        </Button>
      </div>

      {/* Hierarchical Filter & Independent Fuzzy Search Bar */}
      <TaskFilterBar />

      {/* Active Workspace View */}
      <div className="flex-1">
        {trimmedSearch.length > 0 ? (
          <TaskSearchResults query={trimmedSearch} />
        ) : view === 'kanban' ? (
          <TaskKanbanView />
        ) : view === 'calendar' ? (
          <TaskCalendarView />
        ) : (
          <TaskGanttView />
        )}
      </div>

      {/* Create Task Dialog */}
      <CreateTaskDialog
        me={me}
        open={createOpen}
        onOpenChange={setCreateOpen}
        defaultProjectId={projectId}
      />

      {/* Slide-over Card Detail & Live Session Drawer */}
      <TaskDetailDrawer
        taskId={selectedTaskId}
        me={me}
        onClose={() => setSelectedTaskId(null)}
      />
    </div>
  );
}
