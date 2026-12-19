import {
  addDays,
  addMonths,
  differenceInCalendarDays,
  eachDayOfInterval,
  endOfMonth,
  endOfWeek,
  format,
  parseISO,
  startOfMonth,
  startOfWeek,
  subMonths,
} from 'date-fns';
import type { TimelineSegmentDTO, TimelineTaskDTO } from '@/api/types';

export function parseCivilDate(dateStr: string): Date {
  return parseISO(dateStr);
}

export function formatCivilDate(date: Date): string {
  return format(date, 'yyyy-MM-dd');
}

export function getLocalTodayCivilDate(): string {
  return formatCivilDate(new Date());
}

export function getMonthGridWeeks(monthKey: string): Date[][] {
  const firstOfMonth = parseISO(`${monthKey}-01`);
  const monthStart = startOfMonth(firstOfMonth);
  const monthEnd = endOfMonth(firstOfMonth);
  const gridStart = startOfWeek(monthStart, { weekStartsOn: 1 }); // Monday start
  const gridEnd = endOfWeek(monthEnd, { weekStartsOn: 1 });
  const days = eachDayOfInterval({ start: gridStart, end: gridEnd });

  const weeks: Date[][] = [];
  for (let i = 0; i < days.length; i += 7) {
    weeks.push(days.slice(i, i + 7));
  }
  return weeks;
}

export function stepMonthKey(monthKey: string, delta: number): string {
  const base = parseISO(`${monthKey}-01`);
  const next = delta >= 0 ? addMonths(base, delta) : subMonths(base, -delta);
  return format(next, 'yyyy-MM');
}

export interface ClippedSegment {
  startCol: number; // 0-based inclusive day offset within range
  spanCols: number; // number of days spanned
  color: TimelineSegmentDTO['color'];
  startDate: string;
  endDate: string;
}

export interface ClippedTaskSpan {
  item: TimelineTaskDTO;
  startCol: number;
  spanCols: number;
  continuesLeft: boolean;
  continuesRight: boolean;
  segments: ClippedSegment[];
  ddlMarkerCol: number | null; // 0-based day column where original_due_date ends (when overdue & visible)
}

/**
 * Clips a TimelineTaskDTO and its blue/gray/red segments to an arbitrary inclusive civil date window [rangeStart, rangeEnd].
 */
export function clipTaskToDateRange(
  item: TimelineTaskDTO,
  rangeStartStr: string,
  rangeEndStr: string,
): ClippedTaskSpan | null {
  const rangeStart = parseCivilDate(rangeStartStr);
  const rangeEnd = parseCivilDate(rangeEndStr);
  const totalCols = differenceInCalendarDays(rangeEnd, rangeStart) + 1;

  const taskStart = parseCivilDate(item.start_date);
  const taskEnd = parseCivilDate(item.end_date);

  if (taskEnd < rangeStart || taskStart > rangeEnd) {
    return null;
  }

  const clampedStart = taskStart < rangeStart ? rangeStart : taskStart;
  const clampedEnd = taskEnd > rangeEnd ? rangeEnd : taskEnd;
  const startCol = differenceInCalendarDays(clampedStart, rangeStart);
  const spanCols = differenceInCalendarDays(clampedEnd, clampedStart) + 1;

  const clippedSegments: ClippedSegment[] = [];
  for (const seg of item.segments) {
    const segStart = parseCivilDate(seg.start);
    const segEnd = parseCivilDate(seg.end);
    if (segEnd < rangeStart || segStart > rangeEnd) {
      continue;
    }
    const cs = segStart < rangeStart ? rangeStart : segStart;
    const ce = segEnd > rangeEnd ? rangeEnd : segEnd;
    clippedSegments.push({
      startCol: differenceInCalendarDays(cs, rangeStart),
      spanCols: differenceInCalendarDays(ce, cs) + 1,
      color: seg.color,
      startDate: seg.start,
      endDate: seg.end,
    });
  }

  let ddlMarkerCol: number | null = null;
  if (item.is_overdue && item.original_due_date) {
    const ddlDate = parseCivilDate(item.original_due_date);
    const offset = differenceInCalendarDays(ddlDate, rangeStart);
    if (offset >= 0 && offset < totalCols) {
      ddlMarkerCol = offset;
    }
  }

  return {
    item,
    startCol,
    spanCols,
    continuesLeft: taskStart < rangeStart,
    continuesRight: taskEnd > rangeEnd,
    segments: clippedSegments,
    ddlMarkerCol,
  };
}

export interface GanttViewport {
  startDate: string;
  endDate: string;
  days: Date[];
  todayIndex: number | null;
}

/**
 * Computes a clean padded civil-day viewport for the Gantt chart covering all active tasks + today.
 */
export function computeGanttViewport(items: TimelineTaskDTO[], todayStr: string): GanttViewport {
  const today = parseCivilDate(todayStr);
  let earliest = addDays(today, -5);
  let latest = addDays(today, 25);

  for (const item of items) {
    const s = parseCivilDate(item.start_date);
    const e = parseCivilDate(item.end_date);
    if (s < earliest) earliest = addDays(s, -3);
    if (e > latest) latest = addDays(e, 7);
  }

  // Cap unreasonable multi-year spread gracefully while always containing earliest..latest within 366d
  const totalSpan = differenceInCalendarDays(latest, earliest);
  if (totalSpan < 28) {
    latest = addDays(earliest, 28);
  }

  const days = eachDayOfInterval({ start: earliest, end: latest });
  const todayOffset = differenceInCalendarDays(today, earliest);
  const todayIndex = todayOffset >= 0 && todayOffset < days.length ? todayOffset : null;

  return {
    startDate: formatCivilDate(earliest),
    endDate: formatCivilDate(latest),
    days,
    todayIndex,
  };
}
