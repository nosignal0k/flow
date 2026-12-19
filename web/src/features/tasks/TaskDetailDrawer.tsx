import { useEffect, useState } from 'react';
import * as RadixDialog from '@radix-ui/react-dialog';
import { useQuery } from '@tanstack/react-query';
import { FileText, History, MessageSquare, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { queryKeys } from '@/api/queries';
import type { AuthMeResponse, TaskDetailDTO } from '@/api/types';
import { Badge, RolePill } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { SessionMessageCard } from '@/features/inbox/SessionMessageCard';
import { SessionPanel } from '@/features/inbox/SessionPanel';
import { TaskDetailContent } from '@/features/tasks/TaskDetailContent';
import { cn } from '@/lib/cn';
import { usePreferencesStore } from '@/stores/usePreferencesStore';

interface TaskDetailDrawerProps {
  taskId: string | null;
  me?: AuthMeResponse;
  onClose: () => void;
}

export function TaskDetailDrawer({ taskId, me, onClose }: TaskDetailDrawerProps) {
  const { t } = useTranslation();
  const locale = usePreferencesStore((s) => s.locale);
  const [activeTab, setActiveTab] = useState<'details' | 'session'>('details');

  const open = Boolean(taskId);

  useEffect(() => {
    setActiveTab('details');
  }, [taskId]);

  const taskQuery = useQuery({
    queryKey: queryKeys.taskDetail(taskId ?? ''),
    queryFn: () => api.getTask(taskId!),
    enabled: open,
  });

  const messagesQuery = useQuery({
    queryKey: queryKeys.taskMessages(taskId ?? ''),
    queryFn: () => api.listTaskMessages(taskId!, { after_seq: 0, limit: 100 }),
    enabled: open,
  });

  const task: TaskDetailDTO | undefined = taskQuery.data?.task;
  const messages = messagesQuery.data?.messages ?? [];
  const pendingCount = messagesQuery.data?.my_pending_items?.length ?? 0;

  return (
    <RadixDialog.Root open={open} onOpenChange={(isOpen) => !isOpen && onClose()}>
      <RadixDialog.Portal>
        <RadixDialog.Overlay className="fixed inset-0 z-50 bg-[var(--surface-overlay)] backdrop-blur-[1px]" />
        <RadixDialog.Content
          aria-describedby={undefined}
          className="fixed inset-y-0 right-0 z-50 flex w-full max-w-[680px] flex-col border-l border-[var(--border-default)] bg-[var(--surface-primary)] shadow-[var(--shadow-dialog)] focus:outline-none"
        >
          {/* Drawer Header */}
          <div className="shrink-0 border-b border-[var(--border-subtle)] px-5 pt-4 pb-3 space-y-3">
            <div className="flex items-start justify-between gap-3">
              <div className="min-w-0 space-y-1.5">
                {task ? (
                  <>
                    <div className="flex flex-wrap items-center gap-1.5">
                      <RolePill
                        role={task.viewer_role}
                        label={
                          task.dual_badge && task.viewer_role === 'owner'
                            ? t('roles.creator_owner')
                            : t(`roles.${task.viewer_role}`)
                        }
                      />
                      <Badge tone="neutral">
                        {task.team_name} / {task.project_name}
                      </Badge>
                      <Badge
                        tone={
                          task.status === 'completed'
                            ? 'success'
                            : task.status === 'cancelled'
                              ? 'danger'
                              : task.status === 'paused'
                                ? 'warning'
                                : 'brand'
                        }
                      >
                        {t(`taskStatus.${task.status}`)}
                      </Badge>
                      <Badge tone="neutral" className="tabular-nums font-semibold">
                        {task.priority}
                      </Badge>
                    </div>
                    <RadixDialog.Title className="text-[17px] font-semibold leading-6 text-[var(--ink-primary)] break-words">
                      {task.title}
                    </RadixDialog.Title>
                  </>
                ) : (
                  <RadixDialog.Title className="text-[16px] font-semibold text-[var(--ink-primary)]">
                    {t('app.loading')}
                  </RadixDialog.Title>
                )}
              </div>

              <RadixDialog.Close asChild>
                <Button variant="ghost" size="icon" aria-label={t('common.close')}>
                  <X className="h-4 w-4" />
                </Button>
              </RadixDialog.Close>
            </div>

            {/* PRD §6.2: Task drawer opens on Details with 1-click toggle into full Session */}
            {me && (
              <div
                role="tablist"
                aria-label={t('inbox.paneDetailTitle')}
                className="inline-flex rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-subtle)] p-0.5 text-[12.5px]"
              >
                <button
                  type="button"
                  role="tab"
                  aria-selected={activeTab === 'details'}
                  onClick={() => setActiveTab('details')}
                  className={cn(
                    'inline-flex items-center gap-1.5 rounded-[var(--radius-sm)] px-3 py-1 font-medium transition-colors',
                    activeTab === 'details'
                      ? 'bg-[var(--surface-primary)] text-[var(--ink-primary)] shadow-2xs'
                      : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]',
                  )}
                >
                  <FileText className="h-3.5 w-3.5" />
                  {t('inbox.viewDetails')}
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={activeTab === 'session'}
                  onClick={() => setActiveTab('session')}
                  className={cn(
                    'inline-flex items-center gap-1.5 rounded-[var(--radius-sm)] px-3 py-1 font-medium transition-colors',
                    activeTab === 'session'
                      ? 'bg-[var(--surface-primary)] text-[var(--ink-primary)] shadow-2xs'
                      : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]',
                  )}
                >
                  <MessageSquare className="h-3.5 w-3.5" />
                  {t('inbox.viewSession')}
                  {pendingCount > 0 && (
                    <span className="tabular-nums rounded-full bg-[var(--accent-brand)] px-1.5 py-0.2 text-[10.5px] font-semibold text-[var(--ink-inverse)]">
                      {pendingCount}
                    </span>
                  )}
                </button>
              </div>
            )}
          </div>

          {/* Drawer Body */}
          {taskId && (
            activeTab === 'session' && me ? (
              <div className="flex-1 min-h-0">
                <SessionPanel taskId={taskId} me={me} />
              </div>
            ) : (
              <div className="flex-1 overflow-y-auto px-5 py-4 space-y-6">
                <TaskDetailContent taskId={taskId} />

                {/* Audit Timeline Section */}
                <section className="space-y-3 pt-3 border-t border-[var(--border-subtle)] pb-4">
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <History className="h-4 w-4 text-[var(--ink-muted)]" />
                      <h3 className="text-[13.5px] font-semibold text-[var(--ink-primary)]">
                        {t('tasks.detail.timelineHeading')}
                      </h3>
                    </div>
                    {me && (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => setActiveTab('session')}
                      >
                        <MessageSquare className="h-3.5 w-3.5" />
                        {t('inbox.viewSession')}
                      </Button>
                    )}
                  </div>

                  {messages.length === 0 ? (
                    <p className="text-[12.5px] text-[var(--ink-muted)]">
                      {t('tasks.detail.timelineEmpty')}
                    </p>
                  ) : (
                    <ol className="space-y-2.5">
                      {messages.map((msg) => (
                        <SessionMessageCard
                          key={msg.id}
                          msg={msg}
                          currentAccountId={me?.account.id ?? ''}
                          locale={locale}
                        />
                      ))}
                    </ol>
                  )}
                </section>
              </div>
            )
          )}
        </RadixDialog.Content>
      </RadixDialog.Portal>
    </RadixDialog.Root>
  );
}
