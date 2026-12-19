import { useMemo } from 'react';
import { useQuery } from '@tanstack/react-query';
import { ChevronLeft, ChevronRight, Loader2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { TimelineTasksParams } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Button } from '@/components/ui/Button';
import {
  clipTaskToDateRange,
  formatCivilDate,
  getLocalTodayCivilDate,
  getMonthGridWeeks,
  parseCivilDate,
  stepMonthKey,
} from '@/features/tasks/scheduleMath';
import { cn } from '@/lib/cn';
import { usePreferencesStore } from '@/stores/usePreferencesStore';
import { useTaskViewStore } from '@/stores/useTaskViewStore';

function segmentBgClass(color: 'blue' | 'gray' | 'red'): string {
  if (color === 'gray') return 'bg-schedule-paused-hatch';
  if (color === 'red') return 'bg-[var(--schedule-overdue-fill)]';
  return 'bg-[var(--schedule-normal-fill)]';
}

export function TaskCalendarView() {
  const { t } = useTranslation();
  const locale = usePreferencesStore((s) => s.locale);

  const calendarMonth = useTaskViewStore((s) => s.calendarMonth);
  const setCalendarMonth = useTaskViewStore((s) => s.setCalendarMonth);
  const teamId = useTaskViewStore((s) => s.teamId);
  const projectId = useTaskViewStore((s) => s.projectId);
  const myRole = useTaskViewStore((s) => s.myRole);
  const due = useTaskViewStore((s) => s.due);
  const priority = useTaskViewStore((s) => s.priority);
  const memberId = useTaskViewStore((s) => s.memberId);
  const setSelectedTaskId = useTaskViewStore((s) => s.setSelectedTaskId);

  const weeks = useMemo(() => getMonthGridWeeks(calendarMonth), [calendarMonth]);
  const gridStartStr = formatCivilDate(weeks[0]![0]!);
  const gridEndStr = formatCivilDate(weeks[weeks.length - 1]![6]!);
  const todayStr = getLocalTodayCivilDate();

  const params: TimelineTasksParams = {
    team_id: teamId || undefined,
    project_id: projectId || undefined,
    my_role: myRole || undefined,
    due: due || undefined,
    priority: priority || undefined,
    member_id: memberId || undefined,
    from: gridStartStr,
    to: gridEndStr,
  };

  const timelineQuery = useQuery({
    queryKey: queryKeys.taskTimeline(params),
    queryFn: () => api.listTimelineTasks(params),
    placeholderData: (prev) => prev,
  });

  const monthTitle = new Intl.DateTimeFormat(locale, {
    year: 'numeric',
    month: 'long',
  }).format(parseCivilDate(`${calendarMonth}-01`));

  const weekdays = t('tasks.calendar.weekdays', { returnObjects: true }) as string[];
  const items = timelineQuery.data?.items ?? [];

  return (
    <div className="p-4 md:p-6 space-y-4">
      {/* Calendar Controls & Legend */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-2">
          <div className="inline-flex items-center rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)]">
            <Button
              variant="ghost"
              size="icon"
              aria-label={t('tasks.calendar.prevMonth')}
              onClick={() => setCalendarMonth(stepMonthKey(calendarMonth, -1))}
              className="rounded-r-none"
            >
              <ChevronLeft className="h-4 w-4" />
            </Button>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setCalendarMonth(todayStr.slice(0, 7))}
              className="rounded-none border-x border-[var(--border-subtle)] px-3"
            >
              {t('tasks.calendar.today')}
            </Button>
            <Button
              variant="ghost"
              size="icon"
              aria-label={t('tasks.calendar.nextMonth')}
              onClick={() => setCalendarMonth(stepMonthKey(calendarMonth, 1))}
              className="rounded-l-none"
            >
              <ChevronRight className="h-4 w-4" />
            </Button>
          </div>
          <h2 className="text-[16px] font-semibold text-[var(--ink-primary)]">{monthTitle}</h2>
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
      ) : (
        <div className="overflow-x-auto rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)]">
          <div className="min-w-[680px]">
            {/* Weekday Header */}
            <div className="grid grid-cols-7 border-b border-[var(--border-subtle)] bg-[var(--surface-subtle)]">
              {weekdays.map((dayLabel) => (
                <div
                  key={dayLabel}
                  className="px-2.5 py-2 text-[12px] font-medium text-[var(--ink-secondary)] border-r last:border-r-0 border-[var(--border-subtle)]"
                >
                  {dayLabel}
                </div>
              ))}
            </div>

            {/* Week Rows */}
            <div className="divide-y divide-[var(--border-subtle)]">
              {weeks.map((week) => {
                const weekStartStr = formatCivilDate(week[0]!);
                const weekEndStr = formatCivilDate(week[6]!);
                const weekSpans = items
                  .map((item) => clipTaskToDateRange(item, weekStartStr, weekEndStr))
                  .filter((span): span is NonNullable<typeof span> => span !== null);

                return (
                  <div key={weekStartStr} className="relative min-h-[108px]">
                    {/* Background Day Columns */}
                    <div className="grid grid-cols-7">
                      {week.map((day) => {
                        const iso = formatCivilDate(day);
                        const inMonth = iso.startsWith(calendarMonth);
                        const isToday = iso === todayStr;
                        return (
                          <div
                            key={iso}
                            className={cn(
                              'px-2 pt-1.5 pb-1 border-r last:border-r-0 border-[var(--border-subtle)]',
                              !inMonth && 'bg-[var(--surface-canvas)]/70',
                            )}
                          >
                            <span
                              className={cn(
                                'inline-flex h-6 w-6 items-center justify-center rounded-full text-[12px] tabular-nums',
                                isToday
                                  ? 'bg-[var(--accent-brand)] font-semibold text-[var(--ink-inverse)]'
                                  : inMonth
                                    ? 'font-medium text-[var(--ink-primary)]'
                                    : 'text-[var(--ink-muted)]',
                              )}
                            >
                              {day.getDate()}
                            </span>
                          </div>
                        );
                      })}
                    </div>

                    {/* Spanning Multi-Segment Task Bars */}
                    {weekSpans.length > 0 && (
                      <div className="space-y-1 px-0.5 pb-2">
                        {weekSpans.map((span) => {
                          const { item } = span;
                          const ddlLeftPct =
                            span.ddlMarkerCol !== null
                              ? ((span.ddlMarkerCol - span.startCol + 1) / span.spanCols) * 100
                              : null;

                          return (
                            <div
                              key={`${weekStartStr}-${item.task.id}`}
                              className="grid grid-cols-7 gap-0"
                            >
                              <button
                                type="button"
                                onClick={() => setSelectedTaskId(item.task.id)}
                                data-calendar-task={item.task.id}
                                style={{
                                  gridColumn: `${span.startCol + 1} / span ${span.spanCols}`,
                                }}
                                title={`${item.task.title} (${item.start_date} - ${item.original_due_date})`}
                                className={cn(
                                  'relative mx-0.5 h-6 overflow-hidden text-left focus-visible:outline-2 focus-visible:outline-[var(--border-focus)] hover:brightness-105 transition-[filter]',
                                  span.continuesLeft ? 'rounded-l-none' : 'rounded-l-[var(--radius-sm)]',
                                  span.continuesRight ? 'rounded-r-none' : 'rounded-r-[var(--radius-sm)]',
                                )}
                              >
                                {/* Segment Background Track */}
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

                                {/* Original DDL dashed tick marker for overdue tasks */}
                                {ddlLeftPct !== null && (
                                  <span
                                    data-ddl-marker={item.original_due_date}
                                    title={t('tasks.calendar.originalDdl', {
                                      date: item.original_due_date,
                                    })}
                                    style={{ left: `calc(${ddlLeftPct}% - 1px)` }}
                                    className="pointer-events-none absolute inset-y-0 z-10 w-0 border-r-2 border-dashed border-[var(--schedule-overdue-marker)]"
                                  />
                                )}

                                {/* Label Overlay */}
                                <span className="relative z-20 flex h-full items-center justify-between gap-1.5 px-2 text-[11.5px] font-medium text-white drop-shadow-[0_1px_1px_rgba(0,0,0,0.45)]">
                                  <span className="truncate">
                                    {item.task.priority} {item.task.title}
                                  </span>
                                  {item.is_overdue && !span.continuesRight && (
                                    <span className="shrink-0 tabular-nums rounded bg-black/25 px-1 text-[10.5px] font-semibold leading-4">
                                      +{item.overdue_days}d
                                    </span>
                                  )}
                                </span>
                              </button>
                            </div>
                          );
                        })}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          </div>
        </div>
      )}

      <p className="text-[12px] text-[var(--ink-muted)]">{t('tasks.calendar.hiddenNotice')}</p>
    </div>
  );
}
