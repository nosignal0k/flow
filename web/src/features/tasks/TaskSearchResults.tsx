import { useEffect, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Loader2, SearchX, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import { Alert } from '@/components/ui/Alert';
import { Button } from '@/components/ui/Button';
import { TaskCard } from '@/features/tasks/TaskCard';
import { useTaskViewStore } from '@/stores/useTaskViewStore';

interface TaskSearchResultsProps {
  query: string;
}

export function TaskSearchResults({ query }: TaskSearchResultsProps) {
  const { t } = useTranslation();
  const teamId = useTaskViewStore((s) => s.teamId);
  const projectId = useTaskViewStore((s) => s.projectId);
  const setSearchQuery = useTaskViewStore((s) => s.setSearchQuery);
  const setSelectedTaskId = useTaskViewStore((s) => s.setSelectedTaskId);

  const [debouncedQuery, setDebouncedQuery] = useState(query);
  useEffect(() => {
    const timer = window.setTimeout(() => setDebouncedQuery(query), 150);
    return () => window.clearTimeout(timer);
  }, [query]);

  const searchParams = {
    q: debouncedQuery,
    team_id: teamId || undefined,
    project_id: projectId || undefined,
    limit: 50,
  };

  const searchQuery = useQuery({
    queryKey: queryKeys.taskSearch(searchParams),
    queryFn: () => api.searchTasks(searchParams),
    enabled: debouncedQuery.length > 0,
  });

  const items = searchQuery.data?.items ?? [];

  return (
    <div className="mx-auto w-full max-w-[1180px] p-4 md:p-6 space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border-subtle)] pb-3">
        <div>
          <h2 className="text-[15px] font-semibold text-[var(--ink-primary)]">
            {t('tasks.searchResultsTitle')}
          </h2>
          <p className="text-[12.5px] text-[var(--ink-secondary)]">
            {t('tasks.searchResultsCount', { count: searchQuery.data?.total ?? items.length })}
          </p>
        </div>
        <Button variant="secondary" size="sm" onClick={() => setSearchQuery('')}>
          <X className="h-3.5 w-3.5" />
          {t('tasks.clearSearch')}
        </Button>
      </div>

      {searchQuery.isError && (
        <Alert tone="error">{formatApiError(searchQuery.error, t)}</Alert>
      )}

      {searchQuery.isLoading ? (
        <div className="flex items-center justify-center py-12 text-[13px] text-[var(--ink-muted)] gap-2">
          <Loader2 className="h-4 w-4 animate-spin" />
          <span>{t('app.loading')}</span>
        </div>
      ) : items.length === 0 ? (
        <div className="flex flex-col items-center justify-center py-14 text-center text-[var(--ink-muted)] gap-2">
          <SearchX className="h-6 w-6 opacity-60" aria-hidden="true" />
          <p className="text-[13.5px]">{t('tasks.searchEmpty', { query })}</p>
        </div>
      ) : (
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 gap-3">
          {items.map((task) => (
            <TaskCard
              key={task.id}
              task={task}
              onClick={setSelectedTaskId}
              showArchiveHint
            />
          ))}
        </div>
      )}
    </div>
  );
}
