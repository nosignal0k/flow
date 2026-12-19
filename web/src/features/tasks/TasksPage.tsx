import { useState } from 'react';
import { Calendar, Columns3, GanttChart, Search } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Input } from '@/components/ui/Input';
import { cn } from '@/lib/cn';
import { type CardRoleVisual, ROLE_TOKEN_VARS } from '@/theme/theme';

const ROLE_PREVIEW_LIST: CardRoleVisual[] = [
  'owner',
  'creator',
  'participant',
  'observer',
  'admin_readonly',
];

export function TasksPage() {
  const { t } = useTranslation();
  const [view, setView] = useState<'kanban' | 'calendar' | 'gantt'>('kanban');
  const [search, setSearch] = useState('');

  const views = [
    { id: 'kanban' as const, label: t('tasks.viewKanban'), icon: Columns3 },
    { id: 'calendar' as const, label: t('tasks.viewCalendar'), icon: Calendar },
    { id: 'gantt' as const, label: t('tasks.viewGantt'), icon: GanttChart },
  ];

  return (
    <div className="flex flex-col min-h-full bg-[var(--surface-canvas)]">
      {/* View Toolbar */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] bg-[var(--surface-primary)] px-4 py-3 md:px-6">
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

        <div className="relative w-full sm:w-[300px]">
          <Search
            className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--ink-muted)]"
            aria-hidden="true"
          />
          <Input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t('tasks.searchPlaceholder')}
            className="pl-8 h-8 text-[13px]"
          />
        </div>
      </div>

      {/* Main Content */}
      <div className="mx-auto w-full max-w-[960px] p-4 md:p-6 space-y-6">
        <div className="space-y-1.5">
          <h2 className="text-[18px] font-semibold text-[var(--ink-primary)]">
            {t('tasks.placeholderTitle')}
          </h2>
          <p className="text-[13.5px] leading-6 text-[var(--ink-secondary)] max-w-[70ch]">
            {t('tasks.placeholderDesc')}
          </p>
        </div>

        {/* Dual-theme Role Token Preview (4px left stripe Kanban specification) */}
        <section className="space-y-3">
          <h3 className="text-[13px] font-semibold text-[var(--ink-primary)]">
            {t('tasks.rolePaletteTitle')}
          </h3>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-5 gap-2.5">
            {ROLE_PREVIEW_LIST.map((role) => {
              const vars = ROLE_TOKEN_VARS[role];
              return (
                <div
                  key={role}
                  style={{
                    backgroundColor: vars.bg,
                    borderColor: vars.border,
                    borderLeftColor: vars.bar,
                    color: vars.text,
                  }}
                  className="rounded-[var(--radius-md)] border border-l-[4px] px-3 py-2.5 space-y-1"
                >
                  <p className="text-[13px] font-semibold leading-5">{t(`roles.${role}`)}</p>
                  <div className="flex items-center justify-between text-[11.5px] opacity-85">
                    <span>{t('priority.P1')}</span>
                    <span className="tabular-nums">{t('taskStatus.in_progress')}</span>
                  </div>
                </div>
              );
            })}
          </div>
        </section>

        {/* Dual-theme Schedule Token Preview (Calendar / Gantt specification) */}
        <section className="space-y-3">
          <h3 className="text-[13px] font-semibold text-[var(--ink-primary)]">
            {t('tasks.schedulePaletteTitle')}
          </h3>
          <div className="rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-4 space-y-3">
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
              <div className="space-y-1.5">
                <div className="h-6 rounded-[var(--radius-sm)] bg-[var(--schedule-normal-fill)] px-2.5 flex items-center text-[12px] font-medium text-[var(--schedule-normal-text)]">
                  {t('schedule.normal')}
                </div>
              </div>
              <div className="space-y-1.5">
                <div className="h-6 rounded-[var(--radius-sm)] bg-schedule-paused-hatch px-2.5 flex items-center text-[12px] font-medium text-[var(--schedule-paused-text)]">
                  {t('schedule.paused')}
                </div>
              </div>
              <div className="space-y-1.5">
                <div className="relative h-6 rounded-[var(--radius-sm)] bg-[var(--schedule-overdue-fill)] px-2.5 flex items-center justify-between text-[12px] font-medium text-[var(--schedule-overdue-text)]">
                  <span>{t('schedule.overdue')}</span>
                  <span
                    className="h-full border-r-2 border-dashed border-[var(--schedule-overdue-marker)] pr-1.5 flex items-center tabular-nums text-[11px]"
                    title="DDL"
                  >
                    +3d
                  </span>
                </div>
              </div>
            </div>
          </div>
        </section>
      </div>
    </div>
  );
}
