import { useMemo, useRef } from 'react';
import { useQuery } from '@tanstack/react-query';
import { format } from 'date-fns';
import { Crosshair, Loader2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { TimelineTasksParams } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Button } from '@/components/ui/Button';
import {
  clipTaskToDateRange,
  computeGanttViewport,
  formatCivilDate,
  getLocalTodayCivilDate,
} from '@/features/tasks/scheduleMath';
import { cn } from '@/lib/cn';
import { useTaskViewStore } from '@/stores/useTaskViewStore';

function segmentBgClass(color: 'blue' | 'gray' | 'red'): string {
  if (color === 'gray') return 'bg-schedule-paused-hatch';
  if (color === 'red') return 'bg-[var(--schedule-overdue-fill)]';
  return 'bg-[var(--schedule-normal-fill)]';
}

export function TaskGanttView() {
  const { t } = useTranslation();
  const scrollRef = useRef<HTMLDivElement>(null);

  const ganttGranularity = useTaskViewStore((s) => s.ganttGranularity);
  const setGanttGranularity = useTaskViewStore((s) => s.setGanttGranularity);
  const teamId = useTaskViewStore((s) => s.teamId);
  const projectId = useTaskViewStore((s) => s.projectId);
  const myRole = useTaskViewStore((s) => s.myRole);
  const due = useTaskViewStore((s) => s.due);
  const priority = useTaskViewStore((s) => s.priority);
  const memberId = useTaskViewStore((s) => s.memberId);
  const setSelectedTaskId = useTaskViewStore((s) => s.setSelectedTaskId);

  const params: TimelineTasksParams = {
    team_id: teamId || undefined,
    project_id: projectId || undefined,
    my_role: myRole || undefined,
    due: due || undefined,
    priority: priority || undefined,
    member_id: memberId || undefined,
  };

  const timelineQuery = useQuery({
    queryKey: queryKeys.taskTimeline(params),
    queryFn: () => api.listTimelineTasks(params),
    placeholderData: (prev) => prev,
  });

  const items = timelineQuery.data?.items ?? [];
  const todayStr = items[0]?.task.team_today || getLocalTodayCivilDate();

  const viewport = useMemo(
    () => computeGanttViewport(items, todayStr),
    [items, todayStr],
  );

  const pxPerDay = ganttGranularity === 'day' ? 34 : 16;
  const trackWidth = viewport.days.length * pxPerDay;

  function handleJumpToday() {
    if (!scrollRef.current || viewport.todayIndex === null) return;
    const targetLeft = Math.max(0, viewport.todayIndex * pxPerDay - 160);
    scrollRef.current.scrollTo({ left: targetLeft, behavior: 'smooth' });
  }

  // Group header cells by month for top tier
  const monthSpans = useMemo(() => {
    const groups: Array<{ label: string; count: number }> = [];
    for (const day of viewport.days) {
      const label = format(day, 'yyyy-MM');
      const last = groups[groups.length - 1];
      if (last && last.label === label) {
        last.count += 1;
      } else {
        groups.push({ label, count: 1 });
      }
    }
    return groups;
  }, [viewport.days]);

  return (
    <div className="p-4 md:p-6 space-y-4">
      {/* Gantt Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <div
            role="group"
            aria-label={t('tasks.viewGantt')}
            className="inline-flex rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-subtle)] p-0.5 text-[12.5px]"
          >
            <button
              type="button"
              onClick={() => setGanttGranularity('day')}
              className={cn(
                'rounded-[var(--radius-sm)] px-2.5 py-1 font-medium transition-colors',
                ganttGranularity === 'day'
                  ? 'bg-[var(--surface-primary)] text-[var(--ink-primary)] shadow-2xs'
                  : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]',
              )}
            >
              {t('tasks.gantt.granularityDay')}
            </button>
            <button
              type="button"
              onClick={() => setGanttGranularity('week')}
              className={cn(
                'rounded-[var(--radius-sm)] px-2.5 py-1 font-medium transition-colors',
                ganttGranularity === 'week'
                  ? 'bg-[var(--surface-primary)] text-[var(--ink-primary)] shadow-2xs'
                  : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]',
              )}
            >
              {t('tasks.gantt.granularityWeek')}
            </button>
          </div>

          <Button variant="secondary" size="sm" onClick={handleJumpToday}>
            <Crosshair className="h-3.5 w-3.5" />
            {t('tasks.gantt.jumpToday')}
          </Button>
        </div>

        <div className="flex flex-wrap items-center gap-3 text-[12px] text-[var(--ink-secondary)]">
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-4 rounded-[2px] bg-[var(--schedule-normal-fill)]" />
            {t('schedule.normal')}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-4 rounded-[2px] bg-schedule-paused-hatch" />
            {t('schedule.paused')}
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-4 rounded-[2px] bg-[var(--schedule-overdue-fill)]" />
            {t('schedule.overdue')}
          </span>
        </div>
      </div>

      {timelineQuery.isError && (
        <Alert tone="error">{formatApiError(timelineQuery.error, t)}</Alert>
      )}

      {timelineQuery.isLoading && !timelineQuery.data ? (
        <div className="flex items-center justify-center py-16 text-[13px] text-[var(--ink-muted)] gap-2">
          <Loader2 className="h-4 w-4 animate-spin" />
          <span>{t('app.loading')}</span>
        </div>
      ) : items.length === 0 ? (
        <div className="rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] px-6 py-12 text-center space-y-1.5">
          <p className="text-[13.5px] font-medium text-[var(--ink-primary)]">
            {t('tasks.gantt.empty')}
          </p>
          <p className="text-[12.5px] text-[var(--ink-muted)]">
            {t('tasks.calendar.hiddenNotice')}
          </p>
        </div>
      ) : (
        <div className="flex overflow-hidden rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)]">
          {/* Sticky Left Task Column */}
          <div className="w-[168px] sm:w-[240px] shrink-0 border-r border-[var(--border-default)] bg-[var(--surface-primary)]">
            <div className="flex h-[56px] items-end border-b border-[var(--border-subtle)] bg-[var(--surface-subtle)] px-3 pb-2 text-[12px] font-medium text-[var(--ink-secondary)]">
              {t('tasks.gantt.taskColumn')}
            </div>
            <div className="divide-y divide-[var(--border-subtle)]">
              {items.map((item) => (
                <button
                  key={item.task.id}
                  type="button"
                  onClick={() => setSelectedTaskId(item.task.id)}
                  className="flex h-[44px] w-full items-center gap-2 px-3 text-left transition-colors hover:bg-[var(--surface-hover)]"
                >
                  <span className="shrink-0 rounded-[var(--radius-sm)] bg-[var(--surface-subtle)] px-1.5 py-0.5 text-[10.5px] font-semibold tabular-nums text-[var(--ink-secondary)]">
                    {item.task.priority}
                  </span>
                  <span className="min-w-0 flex-1 truncate text-[13px] font-medium text-[var(--ink-primary)]">
                    {item.task.title}
                  </span>
                </button>
              ))}
            </div>
          </div>

          {/* Horizontally Scrollable Timeline Grid */}
          <div ref={scrollRef} className="flex-1 overflow-x-auto">
            <div style={{ width: `${trackWidth}px` }} className="relative">
              {/* Two-Tier Date Header */}
              <div className="h-[56px] border-b border-[var(--border-subtle)] bg-[var(--surface-subtle)]">
                {/* Tier 1: Month */}
                <div className="flex h-[26px] border-b border-[var(--border-subtle)]">
                  {monthSpans.map((group) => (
                    <div
                      key={group.label}
                      style={{ width: `${group.count * pxPerDay}px` }}
                      className="flex items-center border-r border-[var(--border-subtle)] px-2 text-[11.5px] font-semibold tabular-nums text-[var(--ink-secondary)] truncate"
                    >
                      {group.label}
                    </div>
                  ))}
                </div>
                {/* Tier 2: Days or Week starts */}
                <div className="flex h-[30px]">
                  {viewport.days.map((day, idx) => {
                    const iso = formatCivilDate(day);
                    const isToday = idx === viewport.todayIndex;
                    const isMonday = day.getDay() === 1;
                    const showLabel = ganttGranularity === 'day' || isMonday;
                    return (
                      <div
                        key={iso}
                        style={{ width: `${pxPerDay}px` }}
                        className={cn(
                          'flex items-center justify-center border-r border-[var(--border-subtle)]/60 text-[11px] tabular-nums',
                          isToday
                            ? 'bg-[var(--accent-brand-subtle)] font-semibold text-[var(--accent-brand-ink)]'
                            : 'text-[var(--ink-muted)]',
                        )}
                      >
                        {showLabel ? format(day, 'dd') : ''}
                      </div>
                    );
                  })}
                </div>
              </div>

              {/* Today vertical indicator line */}
              {viewport.todayIndex !== null && (
                <div
                  aria-hidden="true"
                  style={{
                    left: `${viewport.todayIndex * pxPerDay + Math.floor(pxPerDay / 2)}px`,
                  }}
                  className="pointer-events-none absolute top-[56px] bottom-0 z-10 w-[1.5px] bg-[var(--accent-brand)]/70"
                />
              )}

              {/* Task Rows */}
              <div className="divide-y divide-[var(--border-subtle)]">
                {items.map((item) => {
                  const span = clipTaskToDateRange(item, viewport.startDate, viewport.endDate);
                  return (
                    <div key={item.task.id} className="relative flex h-[44px] items-center">
                      {/* Subtle day grid background */}
                      <div className="pointer-events-none absolute inset-0 flex">
                        {viewport.days.map((day) => {
                          const isWeekend = day.getDay() === 0 || day.getDay() === 6;
                          return (
                            <div
                              key={formatCivilDate(day)}
                              style={{ width: `${pxPerDay}px` }}
                              className={cn(
                                'h-full border-r border-[var(--border-subtle)]/40',
                                isWeekend && 'bg-[var(--surface-canvas)]/55',
                              )}
                            />
                          );
                        })}
                      </div>

                      {/* Segmented Task Bar */}
                      {span && (
                        <button
                          type="button"
                          onClick={() => setSelectedTaskId(item.task.id)}
                          data-gantt-task={item.task.id}
                          style={{
                            left: `${span.startCol * pxPerDay + 2}px`,
                            width: `${Math.max(span.spanCols * pxPerDay - 4, 16)}px`,
                          }}
                          title={`${item.task.title} (${item.start_date} - ${item.original_due_date})`}
                          className="relative z-20 h-6 overflow-hidden rounded-[var(--radius-sm)] text-left hover:brightness-105 focus-visible:outline-2 focus-visible:outline-[var(--border-focus)]"
                        >
                          {span.segments.map((seg, idx) => {
                            const leftPct =
                              ((seg.startCol - span.startCol) / span.spanCols) * 100;
                            const widthPct = (seg.spanCols / span.spanCols) * 100;
                            return (
                              <span
                                key={idx}
                                data-segment-color={seg.color}
                                style={{
                                  left: `${leftPct}%`,
                                  width: `${widthPct}%`,
                                }}
                                className={cn(
                                  'absolute inset-y-0',
                                  segmentBgClass(seg.color),
                                )}
                              />
                            );
                          })}

                          {/* Original DDL dashed tick marker when overdue */}
                          {span.ddlMarkerCol !== null && (
                            <span
                              data-ddl-marker={item.original_due_date}
                              title={t('tasks.calendar.originalDdl', {
                                date: item.original_due_date,
                              })}
                              style={{
                                left: `calc(${((span.ddlMarkerCol - span.startCol + 1) / span.spanCols) * 100}% - 1px)`,
                              }}
                              className="pointer-events-none absolute inset-y-0 z-10 w-0 border-r-2 border-dashed border-[var(--schedule-overdue-marker)]"
                            />
                          )}

                          <span className="relative z-20 flex h-full items-center justify-between gap-1.5 px-2 text-[11px] font-medium text-white drop-shadow-[0_1px_1px_rgba(0,0,0,0.45)]">
                            <span className="truncate">{item.task.title}</span>
                            {item.is_overdue && (
                              <span className="shrink-0 tabular-nums rounded bg-black/25 px-1 text-[10px] font-semibold leading-4">
                                +{item.overdue_days}d
                              </span>
                            )}
                          </span>
                        </button>
                      )}
                    </div>
                  );
                })}
              </div>
            </div>
          </div>
        </div>
      )}

      <p className="text-[12px] text-[var(--ink-muted)]">{t('tasks.calendar.hiddenNotice')}</p>
    </div>
  );
}
