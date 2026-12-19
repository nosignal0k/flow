import { useQuery } from '@tanstack/react-query';
import { RotateCcw, Search, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { queryKeys } from '@/api/queries';
import { Button } from '@/components/ui/Button';
import { Input, Select } from '@/components/ui/Input';
import {
  type TaskDueFilter,
  type TaskPriorityFilter,
  type TaskRoleFilter,
  useTaskViewStore,
} from '@/stores/useTaskViewStore';

export function TaskFilterBar() {
  const { t } = useTranslation();
  const teamId = useTaskViewStore((s) => s.teamId);
  const projectId = useTaskViewStore((s) => s.projectId);
  const myRole = useTaskViewStore((s) => s.myRole);
  const due = useTaskViewStore((s) => s.due);
  const priority = useTaskViewStore((s) => s.priority);
  const memberId = useTaskViewStore((s) => s.memberId);
  const searchQuery = useTaskViewStore((s) => s.searchQuery);

  const setTeamId = useTaskViewStore((s) => s.setTeamId);
  const setProjectId = useTaskViewStore((s) => s.setProjectId);
  const setMyRole = useTaskViewStore((s) => s.setMyRole);
  const setDue = useTaskViewStore((s) => s.setDue);
  const setPriority = useTaskViewStore((s) => s.setPriority);
  const setMemberId = useTaskViewStore((s) => s.setMemberId);
  const setSearchQuery = useTaskViewStore((s) => s.setSearchQuery);
  const resetFilters = useTaskViewStore((s) => s.resetFilters);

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

  const accountsQuery = useQuery({
    queryKey: queryKeys.accounts({ status: 'active' }),
    queryFn: () => api.listAccounts({ status: 'active' }),
    staleTime: 60_000,
  });

  const teams = teamsQuery.data?.teams ?? [];
  const projects = projectsQuery.data?.projects ?? [];
  const accounts = accountsQuery.data?.accounts ?? [];

  const hasActiveFilters = Boolean(
    teamId || projectId || myRole || due || priority || memberId,
  );

  return (
    <div className="border-b border-[var(--border-subtle)] bg-[var(--surface-canvas)] px-4 py-2.5 md:px-6">
      <div className="flex flex-wrap items-center gap-2">
        {/* Independent Fuzzy Title Search */}
        <div className="relative w-full sm:w-[260px] lg:w-[280px]">
          <Search
            className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--ink-muted)]"
            aria-hidden="true"
          />
          <Input
            value={searchQuery}
            onChange={(e) => setSearchQuery(e.target.value)}
            placeholder={t('tasks.searchPlaceholder')}
            aria-label={t('tasks.searchPlaceholder')}
            className="h-8 pl-8 pr-7 text-[12.5px]"
          />
          {searchQuery && (
            <button
              type="button"
              onClick={() => setSearchQuery('')}
              aria-label={t('tasks.clearSearch')}
              className="absolute right-2 top-1/2 -translate-y-1/2 text-[var(--ink-muted)] hover:text-[var(--ink-primary)]"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </div>

        {/* Cascading Team -> Project */}
        <Select
          aria-label={t('tasks.filters.team')}
          value={teamId}
          onChange={(e) => setTeamId(e.target.value)}
          className="h-8 w-auto min-w-[132px] max-w-[180px] text-[12.5px]"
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
          className="h-8 w-auto min-w-[140px] max-w-[200px] text-[12.5px]"
        >
          <option value="">{t('tasks.filters.allProjects')}</option>
          {projects.map((project) => (
            <option key={project.id} value={project.id}>
              {project.name}
            </option>
          ))}
        </Select>

        {/* My Role */}
        <Select
          aria-label={t('tasks.filters.myRole')}
          value={myRole}
          onChange={(e) => setMyRole(e.target.value as TaskRoleFilter)}
          className="h-8 w-auto min-w-[126px] text-[12.5px]"
        >
          <option value="">{t('tasks.filters.allRoles')}</option>
          <option value="owner">{t('roles.owner')}</option>
          <option value="creator">{t('roles.creator')}</option>
          <option value="participant">{t('roles.participant')}</option>
          <option value="observer">{t('roles.observer')}</option>
          <option value="admin_readonly">{t('roles.admin_readonly')}</option>
        </Select>

        {/* Due */}
        <Select
          aria-label={t('tasks.filters.due')}
          value={due}
          onChange={(e) => setDue(e.target.value as TaskDueFilter)}
          className="h-8 w-auto min-w-[124px] text-[12.5px]"
        >
          <option value="">{t('tasks.filters.allDue')}</option>
          <option value="overdue">{t('tasks.filters.dueOverdue')}</option>
          <option value="today">{t('tasks.filters.dueToday')}</option>
          <option value="this_week">{t('tasks.filters.dueThisWeek')}</option>
          <option value="future">{t('tasks.filters.dueFuture')}</option>
        </Select>

        {/* Priority */}
        <Select
          aria-label={t('tasks.filters.priority')}
          value={priority}
          onChange={(e) => setPriority(e.target.value as TaskPriorityFilter)}
          className="h-8 w-auto min-w-[112px] text-[12.5px]"
        >
          <option value="">{t('tasks.filters.allPriorities')}</option>
          <option value="P0">P0</option>
          <option value="P1">P1</option>
          <option value="P2">P2</option>
          <option value="P3">P3</option>
        </Select>

        {/* Member / Agent */}
        <Select
          aria-label={t('tasks.filters.member')}
          value={memberId}
          onChange={(e) => setMemberId(e.target.value)}
          className="h-8 w-auto min-w-[144px] max-w-[190px] text-[12.5px]"
        >
          <option value="">{t('tasks.filters.allMembers')}</option>
          {accounts.map((acc) => (
            <option key={acc.id} value={acc.id}>
              {acc.display_name} ({t(`common.${acc.kind}`)})
            </option>
          ))}
        </Select>

        {hasActiveFilters && (
          <Button variant="ghost" size="sm" onClick={resetFilters}>
            <RotateCcw className="h-3.5 w-3.5" />
            {t('tasks.filters.reset')}
          </Button>
        )}
      </div>
    </div>
  );
}
