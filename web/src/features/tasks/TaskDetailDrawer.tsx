import { type FormEvent, useEffect, useState } from 'react';
import * as RadixDialog from '@radix-ui/react-dialog';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Bot,
  Calendar,
  Check,
  CheckCircle2,
  Clock,
  Cpu,
  History,
  Lock,
  Pause,
  Pencil,
  Play,
  Plus,
  Trash2,
  User,
  UserPlus,
  X,
  XCircle,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type {
  CustomFieldDTO,
  SessionMessageDTO,
  TaskDetailDTO,
  TaskMemberDTO,
  TaskPriority,
} from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge, RolePill } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { ConfirmDialog } from '@/components/ui/Dialog';
import { Field, Input, Select, Textarea } from '@/components/ui/Input';
import { SafeMarkdown } from '@/components/ui/SafeMarkdown';
import { formatSystemEvent } from '@/i18n/systemEvents';
import { cn } from '@/lib/cn';
import { formatDateTime } from '@/lib/format';
import { usePreferencesStore } from '@/stores/usePreferencesStore';

interface TaskDetailDrawerProps {
  taskId: string | null;
  onClose: () => void;
}

type StateActionKind = 'complete' | 'pause' | 'resume' | 'cancel';

export function TaskDetailDrawer({ taskId, onClose }: TaskDetailDrawerProps) {
  const { t } = useTranslation();
  const locale = usePreferencesStore((s) => s.locale);
  const queryClient = useQueryClient();

  const [editingCore, setEditingCore] = useState(false);
  const [title, setTitle] = useState('');
  const [priority, setPriority] = useState<TaskPriority>('P2');
  const [plannedStartDate, setPlannedStartDate] = useState('');
  const [plannedDueDate, setPlannedDueDate] = useState('');
  const [goal, setGoal] = useState('');
  const [acceptanceCriteria, setAcceptanceCriteria] = useState('');

  const [advancingStart, setAdvancingStart] = useState(false);
  const [earlierStartDate, setEarlierStartDate] = useState('');

  const [newStepTitle, setNewStepTitle] = useState('');
  const [editingStepId, setEditingStepId] = useState<string | null>(null);
  const [editingStepTitle, setEditingStepTitle] = useState('');

  const [editingCustomFields, setEditingCustomFields] = useState(false);
  const [customFieldsDraft, setCustomFieldsDraft] = useState<CustomFieldDTO[]>([]);

  const [newMemberId, setNewMemberId] = useState('');
  const [newMemberRole, setNewMemberRole] = useState<'participant' | 'observer'>('participant');
  const [removeMemberTarget, setRemoveMemberTarget] = useState<TaskMemberDTO | null>(null);

  const [stateConfirm, setStateConfirm] = useState<StateActionKind | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const open = Boolean(taskId);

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

  const projectMembersQuery = useQuery({
    queryKey: queryKeys.projectMembers(task?.project_id ?? ''),
    queryFn: () => api.listProjectMembers(task!.project_id),
    enabled: Boolean(open && task?.project_id && task.allowed_actions.manage_members),
  });

  // Reset local editor states when switching selected task
  useEffect(() => {
    setEditingCore(false);
    setAdvancingStart(false);
    setEditingCustomFields(false);
    setEditingStepId(null);
    setNewStepTitle('');
    setNewMemberId('');
    setActionError(null);
  }, [taskId]);

  async function invalidateAllTaskQueries() {
    if (!taskId) return;
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: queryKeys.taskDetail(taskId) }),
      queryClient.invalidateQueries({ queryKey: queryKeys.taskMessages(taskId) }),
      queryClient.invalidateQueries({ queryKey: ['tasks', 'list'] }),
      queryClient.invalidateQueries({ queryKey: ['tasks', 'timeline'] }),
      queryClient.invalidateQueries({ queryKey: ['tasks', 'search'] }),
    ]);
  }

  const updateTaskMutation = useMutation({
    mutationFn: (payload: Parameters<typeof api.updateTask>[1]) => api.updateTask(taskId!, payload),
    onSuccess: async () => {
      setEditingCore(false);
      setAdvancingStart(false);
      setEditingCustomFields(false);
      setActionError(null);
      await invalidateAllTaskQueries();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const addChecklistMutation = useMutation({
    mutationFn: (stepTitle: string) => api.addChecklistItem(taskId!, stepTitle),
    onSuccess: async () => {
      setNewStepTitle('');
      setActionError(null);
      await invalidateAllTaskQueries();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const updateChecklistMutation = useMutation({
    mutationFn: ({
      itemId,
      data,
    }: {
      itemId: string;
      data: { title?: string; checked?: boolean };
    }) => api.updateChecklistItem(taskId!, itemId, data),
    onSuccess: async () => {
      setEditingStepId(null);
      setActionError(null);
      await invalidateAllTaskQueries();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const deleteChecklistMutation = useMutation({
    mutationFn: (itemId: string) => api.deleteChecklistItem(taskId!, itemId),
    onSuccess: async () => {
      setActionError(null);
      await invalidateAllTaskQueries();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const addMemberMutation = useMutation({
    mutationFn: ({ accountId, role }: { accountId: string; role: 'participant' | 'observer' }) =>
      api.addTaskMember(taskId!, accountId, role),
    onSuccess: async () => {
      setNewMemberId('');
      setActionError(null);
      await invalidateAllTaskQueries();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const removeMemberMutation = useMutation({
    mutationFn: (accountId: string) => api.removeTaskMember(taskId!, accountId),
    onSuccess: async () => {
      setRemoveMemberTarget(null);
      setActionError(null);
      await invalidateAllTaskQueries();
    },
    onError: (err) => {
      setRemoveMemberTarget(null);
      setActionError(formatApiError(err, t));
    },
  });

  const stateMutation = useMutation({
    mutationFn: (kind: StateActionKind) => {
      if (kind === 'complete') return api.completeTask(taskId!);
      if (kind === 'pause') return api.pauseTask(taskId!);
      if (kind === 'resume') return api.resumeTask(taskId!);
      return api.cancelTask(taskId!);
    },
    onSuccess: async () => {
      setStateConfirm(null);
      setActionError(null);
      await invalidateAllTaskQueries();
    },
    onError: (err) => {
      setStateConfirm(null);
      setActionError(formatApiError(err, t));
    },
  });

  function beginEditCore(current: TaskDetailDTO) {
    setTitle(current.title);
    setPriority(current.priority);
    setPlannedStartDate(current.planned_start_date);
    setPlannedDueDate(current.planned_due_date);
    setGoal(current.goal);
    setAcceptanceCriteria(current.acceptance_criteria);
    setActionError(null);
    setEditingCore(true);
  }

  function handleSaveCore(e: FormEvent) {
    e.preventDefault();
    if (!task) return;
    if (plannedDueDate < plannedStartDate) {
      setActionError(t('tasks.create.dueBeforeStartError'));
      return;
    }

    const payload: Parameters<typeof api.updateTask>[1] = {};
    if (title.trim() !== task.title) payload.title = title.trim();
    if (priority !== task.priority) payload.priority = priority;
    if (task.allowed_actions.edit_start_date_any && plannedStartDate !== task.planned_start_date) {
      payload.planned_start_date = plannedStartDate;
    }
    if (plannedDueDate !== task.planned_due_date) payload.planned_due_date = plannedDueDate;
    if (goal !== task.goal) payload.goal = goal;
    if (acceptanceCriteria !== task.acceptance_criteria) {
      payload.acceptance_criteria = acceptanceCriteria;
    }

    if (Object.keys(payload).length === 0) {
      setEditingCore(false);
      return;
    }
    updateTaskMutation.mutate(payload);
  }

  function handleSaveEarlierStart(e: FormEvent) {
    e.preventDefault();
    if (!task || !earlierStartDate) return;
    if (earlierStartDate === task.planned_start_date) {
      setAdvancingStart(false);
      return;
    }
    updateTaskMutation.mutate({ planned_start_date: earlierStartDate });
  }

  function handleSaveCustomFields(e: FormEvent) {
    e.preventDefault();
    const cleaned = customFieldsDraft
      .map((f) => ({ key: f.key.trim(), value: f.value.trim() }))
      .filter((f) => f.key.length > 0);
    updateTaskMutation.mutate({ custom_fields: cleaned });
  }

  const existingMemberIds = new Set((task?.members ?? []).map((m) => m.account_id));
  const candidateProjectMembers = (projectMembersQuery.data?.members ?? []).filter(
    (m) => m.status === 'active' && !existingMemberIds.has(m.account_id),
  );

  const messages = messagesQuery.data?.messages ?? [];
  const checkedCount = (task?.checklist ?? []).filter((c) => c.checked).length;

  return (
    <>
      <RadixDialog.Root open={open} onOpenChange={(isOpen) => !isOpen && onClose()}>
        <RadixDialog.Portal>
          <RadixDialog.Overlay className="fixed inset-0 z-50 bg-[var(--surface-overlay)] backdrop-blur-[1px]" />
          <RadixDialog.Content
            aria-describedby={undefined}
            className="fixed inset-y-0 right-0 z-50 flex w-full max-w-[680px] flex-col border-l border-[var(--border-default)] bg-[var(--surface-primary)] shadow-[var(--shadow-dialog)] focus:outline-none"
          >
            {/* Top Drawer Header */}
            <div className="flex items-start justify-between gap-3 border-b border-[var(--border-subtle)] px-5 py-4">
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

            {/* Scrollable Drawer Body */}
            <div className="flex-1 overflow-y-auto px-5 py-4 space-y-6">
              {taskQuery.isError && (
                <Alert tone="error">{formatApiError(taskQuery.error, t)}</Alert>
              )}
              {actionError && <Alert tone="error">{actionError}</Alert>}

              {task && (
                <>
                  {/* Admin Grey-Card Read-Only Banner */}
                  {task.viewer_role === 'admin_readonly' && (
                    <Alert tone="info">{t('tasks.detail.adminReadOnlyBanner')}</Alert>
                  )}

                  {/* Creator Lifecycle Action Bar */}
                  {(task.allowed_actions.direct_complete ||
                    task.allowed_actions.pause ||
                    task.allowed_actions.resume ||
                    task.allowed_actions.cancel) && (
                    <div className="flex flex-wrap items-center gap-2 rounded-[var(--radius-md)] border border-[var(--border-subtle)] bg-[var(--surface-canvas)] p-2.5">
                      {task.allowed_actions.direct_complete && (
                        <Button
                          variant="primary"
                          size="sm"
                          onClick={() => setStateConfirm('complete')}
                        >
                          <CheckCircle2 className="h-3.5 w-3.5" />
                          {t('tasks.detail.actions.complete')}
                        </Button>
                      )}
                      {task.allowed_actions.pause && (
                        <Button
                          variant="secondary"
                          size="sm"
                          onClick={() => setStateConfirm('pause')}
                        >
                          <Pause className="h-3.5 w-3.5" />
                          {t('tasks.detail.actions.pause')}
                        </Button>
                      )}
                      {task.allowed_actions.resume && (
                        <Button
                          variant="primary"
                          size="sm"
                          onClick={() => setStateConfirm('resume')}
                        >
                          <Play className="h-3.5 w-3.5" />
                          {t('tasks.detail.actions.resume')}
                        </Button>
                      )}
                      {task.allowed_actions.cancel && (
                        <Button
                          variant="danger-subtle"
                          size="sm"
                          onClick={() => setStateConfirm('cancel')}
                        >
                          <XCircle className="h-3.5 w-3.5" />
                          {t('tasks.detail.actions.cancel')}
                        </Button>
                      )}
                    </div>
                  )}

                  {/* Core Fields & Schedule */}
                  {editingCore ? (
                    <form
                      onSubmit={handleSaveCore}
                      className="space-y-3.5 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-canvas)] p-4"
                    >
                      <div className="grid grid-cols-1 sm:grid-cols-[1fr_108px] gap-3">
                        <Field label={t('tasks.create.titleLabel')} htmlFor="edit-task-title" required>
                          <Input
                            id="edit-task-title"
                            value={title}
                            onChange={(e) => setTitle(e.target.value)}
                            required
                          />
                        </Field>
                        <Field label={t('tasks.create.priorityLabel')} htmlFor="edit-task-priority">
                          <Select
                            id="edit-task-priority"
                            value={priority}
                            onChange={(e) => setPriority(e.target.value as TaskPriority)}
                          >
                            <option value="P0">P0</option>
                            <option value="P1">P1</option>
                            <option value="P2">P2</option>
                            <option value="P3">P3</option>
                          </Select>
                        </Field>
                      </div>

                      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                        <Field
                          label={t('tasks.detail.plannedStart')}
                          htmlFor="edit-task-start"
                          hint={task.start_locked ? t('tasks.detail.startLockedHint') : undefined}
                        >
                          <Input
                            id="edit-task-start"
                            type="date"
                            value={plannedStartDate}
                            disabled={!task.allowed_actions.edit_start_date_any}
                            onChange={(e) => setPlannedStartDate(e.target.value)}
                          />
                        </Field>
                        <Field label={t('tasks.detail.plannedDue')} htmlFor="edit-task-due" required>
                          <Input
                            id="edit-task-due"
                            type="date"
                            min={plannedStartDate}
                            value={plannedDueDate}
                            onChange={(e) => setPlannedDueDate(e.target.value)}
                            required
                          />
                        </Field>
                      </div>

                      <Field label={t('tasks.detail.goalHeading')} htmlFor="edit-task-goal" required>
                        <Textarea
                          id="edit-task-goal"
                          value={goal}
                          onChange={(e) => setGoal(e.target.value)}
                          required
                        />
                      </Field>

                      <Field label={t('tasks.detail.acceptanceHeading')} htmlFor="edit-task-ac">
                        <Textarea
                          id="edit-task-ac"
                          value={acceptanceCriteria}
                          onChange={(e) => setAcceptanceCriteria(e.target.value)}
                        />
                      </Field>

                      <div className="flex justify-end gap-2">
                        <Button variant="secondary" size="sm" onClick={() => setEditingCore(false)}>
                          {t('common.cancel')}
                        </Button>
                        <Button
                          type="submit"
                          variant="primary"
                          size="sm"
                          loading={updateTaskMutation.isPending}
                        >
                          {t('tasks.detail.saveCore')}
                        </Button>
                      </div>
                    </form>
                  ) : (
                    <div className="space-y-4">
                      {/* Schedule Summary Strip */}
                      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 rounded-[var(--radius-md)] border border-[var(--border-subtle)] bg-[var(--surface-canvas)] p-3.5">
                        <div className="space-y-1">
                          <div className="flex items-center justify-between gap-2">
                            <span className="inline-flex items-center gap-1.5 text-[12px] text-[var(--ink-muted)]">
                              <Calendar className="h-3.5 w-3.5" />
                              {t('tasks.detail.plannedStart')}
                            </span>
                            {task.start_locked ? (
                              <span className="inline-flex items-center gap-1 text-[11.5px] text-[var(--ink-muted)]">
                                <Lock className="h-3 w-3" />
                                {t('tasks.detail.startLockedHint')}
                              </span>
                            ) : !task.allowed_actions.edit_core &&
                              task.allowed_actions.edit_start_date_earlier ? (
                              <button
                                type="button"
                                onClick={() => {
                                  setEarlierStartDate(task.planned_start_date);
                                  setAdvancingStart((v) => !v);
                                }}
                                className="text-[12px] font-medium text-[var(--accent-brand-ink)] hover:underline"
                              >
                                {t('tasks.detail.advanceStartOnly')}
                              </button>
                            ) : null}
                          </div>
                          <p className="font-mono-code tabular-nums text-[13.5px] font-medium text-[var(--ink-primary)]">
                            {task.planned_start_date}
                          </p>
                        </div>

                        <div className="space-y-1">
                          <div className="flex items-center justify-between gap-2">
                            <span className="inline-flex items-center gap-1.5 text-[12px] text-[var(--ink-muted)]">
                              <Clock className="h-3.5 w-3.5" />
                              {t('tasks.detail.plannedDue')}
                            </span>
                            {task.overdue_days > 0 &&
                              task.status !== 'completed' &&
                              task.status !== 'cancelled' && (
                                <Badge tone="danger" className="tabular-nums">
                                  {t('tasks.card.overdueDays', { count: task.overdue_days })}
                                </Badge>
                              )}
                          </div>
                          <p className="font-mono-code tabular-nums text-[13.5px] font-medium text-[var(--ink-primary)]">
                            {task.planned_due_date}
                          </p>
                        </div>

                        {/* Owner/Participant Advance-Only Start Date Editor */}
                        {advancingStart && task.allowed_actions.edit_start_date_earlier && (
                          <form
                            onSubmit={handleSaveEarlierStart}
                            className="sm:col-span-2 pt-2 border-t border-[var(--border-subtle)] space-y-2"
                          >
                            <p className="text-[12px] text-[var(--ink-muted)]">
                              {t('tasks.detail.advanceStartHint')}
                            </p>
                            <div className="flex items-center gap-2">
                              <Input
                                type="date"
                                max={task.planned_start_date}
                                value={earlierStartDate}
                                onChange={(e) => setEarlierStartDate(e.target.value)}
                                className="h-8 max-w-[180px]"
                                required
                              />
                              <Button
                                type="submit"
                                variant="primary"
                                size="sm"
                                loading={updateTaskMutation.isPending}
                              >
                                {t('common.save')}
                              </Button>
                              <Button
                                variant="ghost"
                                size="sm"
                                onClick={() => setAdvancingStart(false)}
                              >
                                {t('common.cancel')}
                              </Button>
                            </div>
                          </form>
                        )}
                      </div>

                      {/* Goal & Acceptance Criteria (SafeMarkdown) */}
                      <div className="space-y-4">
                        <div className="space-y-1.5">
                          <div className="flex items-center justify-between">
                            <h3 className="text-[13px] font-semibold text-[var(--ink-primary)]">
                              {t('tasks.detail.goalHeading')}
                            </h3>
                            {task.allowed_actions.edit_core && (
                              <Button
                                variant="ghost"
                                size="sm"
                                onClick={() => beginEditCore(task)}
                              >
                                <Pencil className="h-3.5 w-3.5" />
                                {t('tasks.detail.editCore')}
                              </Button>
                            )}
                          </div>
                          <div className="rounded-[var(--radius-md)] border border-[var(--border-subtle)] bg-[var(--surface-canvas)]/60 p-3.5">
                            <SafeMarkdown content={task.goal} />
                          </div>
                        </div>

                        <div className="space-y-1.5">
                          <h3 className="text-[13px] font-semibold text-[var(--ink-primary)]">
                            {t('tasks.detail.acceptanceHeading')}
                          </h3>
                          <div className="rounded-[var(--radius-md)] border border-[var(--border-subtle)] bg-[var(--surface-canvas)]/60 p-3.5">
                            <SafeMarkdown
                              content={task.acceptance_criteria}
                              emptyPlaceholder={t('tasks.detail.acceptanceEmpty')}
                            />
                          </div>
                        </div>
                      </div>
                    </div>
                  )}

                  {/* Checklist Section */}
                  <section className="space-y-2.5 pt-2 border-t border-[var(--border-subtle)]">
                    <div className="flex items-baseline justify-between gap-2">
                      <div className="flex items-center gap-2">
                        <h3 className="text-[13.5px] font-semibold text-[var(--ink-primary)]">
                          {t('tasks.detail.checklistHeading')}
                        </h3>
                        {task.checklist.length > 0 && (
                          <span className="tabular-nums text-[12px] text-[var(--ink-muted)]">
                            {checkedCount}/{task.checklist.length}
                          </span>
                        )}
                      </div>
                      <span className="text-[11.5px] text-[var(--ink-muted)]">
                        {t('tasks.detail.checklistHint')}
                      </span>
                    </div>

                    {task.checklist.length === 0 ? (
                      <p className="text-[12.5px] text-[var(--ink-muted)]">
                        {t('tasks.detail.checklistEmpty')}
                      </p>
                    ) : (
                      <ul className="divide-y divide-[var(--border-subtle)] rounded-[var(--radius-md)] border border-[var(--border-subtle)]">
                        {task.checklist.map((item) => {
                          const isEditing = editingStepId === item.id;
                          return (
                            <li
                              key={item.id}
                              className="flex items-center justify-between gap-2 px-3 py-2"
                            >
                              <div className="flex items-center gap-2.5 min-w-0 flex-1">
                                <input
                                  type="checkbox"
                                  checked={item.checked}
                                  disabled={!task.allowed_actions.manage_checklist}
                                  onChange={() =>
                                    updateChecklistMutation.mutate({
                                      itemId: item.id,
                                      data: { checked: !item.checked },
                                    })
                                  }
                                  aria-label={item.title}
                                  className="h-4 w-4 rounded border-[var(--border-strong)]"
                                />
                                {isEditing ? (
                                  <form
                                    onSubmit={(e) => {
                                      e.preventDefault();
                                      if (editingStepTitle.trim()) {
                                        updateChecklistMutation.mutate({
                                          itemId: item.id,
                                          data: { title: editingStepTitle.trim() },
                                        });
                                      }
                                    }}
                                    className="flex flex-1 items-center gap-1.5"
                                  >
                                    <Input
                                      value={editingStepTitle}
                                      onChange={(e) => setEditingStepTitle(e.target.value)}
                                      className="h-7 text-[12.5px]"
                                      autoFocus
                                    />
                                    <Button type="submit" variant="primary" size="icon" className="h-7 w-7">
                                      <Check className="h-3.5 w-3.5" />
                                    </Button>
                                    <Button
                                      variant="ghost"
                                      size="icon"
                                      className="h-7 w-7"
                                      onClick={() => setEditingStepId(null)}
                                    >
                                      <X className="h-3.5 w-3.5" />
                                    </Button>
                                  </form>
                                ) : (
                                  <span
                                    className={cn(
                                      'text-[13px] truncate',
                                      item.checked
                                        ? 'line-through text-[var(--ink-muted)]'
                                        : 'text-[var(--ink-primary)]',
                                    )}
                                  >
                                    {item.title}
                                  </span>
                                )}
                              </div>

                              {task.allowed_actions.manage_checklist && !isEditing && (
                                <div className="flex items-center gap-1 shrink-0">
                                  <Button
                                    variant="ghost"
                                    size="icon"
                                    aria-label={t('common.edit')}
                                    className="h-7 w-7"
                                    onClick={() => {
                                      setEditingStepId(item.id);
                                      setEditingStepTitle(item.title);
                                    }}
                                  >
                                    <Pencil className="h-3 w-3" />
                                  </Button>
                                  <Button
                                    variant="ghost"
                                    size="icon"
                                    aria-label={t('common.delete')}
                                    className="h-7 w-7 text-[var(--status-danger)]"
                                    onClick={() => deleteChecklistMutation.mutate(item.id)}
                                  >
                                    <Trash2 className="h-3 w-3" />
                                  </Button>
                                </div>
                              )}
                            </li>
                          );
                        })}
                      </ul>
                    )}

                    {task.allowed_actions.manage_checklist && (
                      <form
                        onSubmit={(e) => {
                          e.preventDefault();
                          if (newStepTitle.trim()) {
                            addChecklistMutation.mutate(newStepTitle.trim());
                          }
                        }}
                        className="flex items-center gap-2"
                      >
                        <Input
                          value={newStepTitle}
                          onChange={(e) => setNewStepTitle(e.target.value)}
                          placeholder={t('tasks.detail.checklistAddPlaceholder')}
                          className="h-8 text-[13px]"
                        />
                        <Button
                          type="submit"
                          variant="secondary"
                          size="sm"
                          disabled={!newStepTitle.trim()}
                          loading={addChecklistMutation.isPending}
                        >
                          <Plus className="h-3.5 w-3.5" />
                          {t('tasks.create.addStep')}
                        </Button>
                      </form>
                    )}
                  </section>

                  {/* Custom KV Fields Section */}
                  <section className="space-y-2.5 pt-2 border-t border-[var(--border-subtle)]">
                    <div className="flex items-center justify-between gap-2">
                      <h3 className="text-[13.5px] font-semibold text-[var(--ink-primary)]">
                        {t('tasks.detail.customFieldsHeading')}
                      </h3>
                      {task.allowed_actions.edit_custom_fields && !editingCustomFields && (
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => {
                            setCustomFieldsDraft(
                              task.custom_fields.length > 0
                                ? task.custom_fields.map((f) => ({ ...f }))
                                : [{ key: '', value: '' }],
                            );
                            setEditingCustomFields(true);
                          }}
                        >
                          <Pencil className="h-3.5 w-3.5" />
                          {t('tasks.detail.editCustomFields')}
                        </Button>
                      )}
                    </div>

                    {editingCustomFields ? (
                      <form onSubmit={handleSaveCustomFields} className="space-y-2.5">
                        {customFieldsDraft.map((field, idx) => (
                          <div key={idx} className="flex items-center gap-2">
                            <Input
                              value={field.key}
                              onChange={(e) =>
                                setCustomFieldsDraft((prev) =>
                                  prev.map((f, i) => (i === idx ? { ...f, key: e.target.value } : f)),
                                )
                              }
                              placeholder={t('tasks.create.fieldKeyPlaceholder')}
                              className="h-8 flex-1 text-[12.5px]"
                            />
                            <Input
                              value={field.value}
                              onChange={(e) =>
                                setCustomFieldsDraft((prev) =>
                                  prev.map((f, i) =>
                                    i === idx ? { ...f, value: e.target.value } : f,
                                  ),
                                )
                              }
                              placeholder={t('tasks.create.fieldValuePlaceholder')}
                              className="h-8 flex-1 text-[12.5px]"
                            />
                            <Button
                              variant="ghost"
                              size="icon"
                              aria-label={t('common.remove')}
                              className="h-8 w-8"
                              onClick={() =>
                                setCustomFieldsDraft((prev) => prev.filter((_, i) => i !== idx))
                              }
                            >
                              <Trash2 className="h-3.5 w-3.5" />
                            </Button>
                          </div>
                        ))}
                        <div className="flex items-center justify-between pt-1">
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() =>
                              setCustomFieldsDraft((prev) => [...prev, { key: '', value: '' }])
                            }
                          >
                            <Plus className="h-3.5 w-3.5" />
                            {t('tasks.create.addField')}
                          </Button>
                          <div className="flex gap-2">
                            <Button
                              variant="secondary"
                              size="sm"
                              onClick={() => setEditingCustomFields(false)}
                            >
                              {t('common.cancel')}
                            </Button>
                            <Button
                              type="submit"
                              variant="primary"
                              size="sm"
                              loading={updateTaskMutation.isPending}
                            >
                              {t('common.save')}
                            </Button>
                          </div>
                        </div>
                      </form>
                    ) : task.custom_fields.length === 0 ? (
                      <p className="text-[12.5px] text-[var(--ink-muted)]">
                        {t('tasks.detail.customFieldsEmpty')}
                      </p>
                    ) : (
                      <dl className="divide-y divide-[var(--border-subtle)] rounded-[var(--radius-md)] border border-[var(--border-subtle)] text-[13px]">
                        {task.custom_fields.map((field, idx) => (
                          <div
                            key={`${field.key}-${idx}`}
                            className="grid grid-cols-[140px_1fr] gap-3 px-3 py-2"
                          >
                            <dt className="font-medium text-[var(--ink-secondary)] truncate">
                              {field.key}
                            </dt>
                            <dd className="text-[var(--ink-primary)] break-words">
                              {field.value || '—'}
                            </dd>
                          </div>
                        ))}
                      </dl>
                    )}
                  </section>

                  {/* Card Members Section */}
                  <section className="space-y-3 pt-2 border-t border-[var(--border-subtle)]">
                    <h3 className="text-[13.5px] font-semibold text-[var(--ink-primary)]">
                      {t('tasks.detail.membersHeading')}
                    </h3>

                    <div className="divide-y divide-[var(--border-subtle)] rounded-[var(--radius-md)] border border-[var(--border-subtle)]">
                      {task.members.map((member) => {
                        const isRemovable =
                          task.allowed_actions.manage_members &&
                          !member.roles.includes('creator') &&
                          !member.roles.includes('owner');

                        return (
                          <div
                            key={member.account_id}
                            className="flex items-center justify-between gap-2 px-3 py-2.5"
                          >
                            <div className="flex items-center gap-2.5 min-w-0">
                              {member.kind === 'agent' ? (
                                <Bot className="h-4 w-4 shrink-0 text-[var(--accent-brand)]" />
                              ) : (
                                <User className="h-4 w-4 shrink-0 text-[var(--ink-muted)]" />
                              )}
                              <div className="min-w-0">
                                <div className="flex flex-wrap items-center gap-1.5">
                                  <span className="text-[13px] font-medium text-[var(--ink-primary)] truncate">
                                    {member.display_name}
                                  </span>
                                  {member.roles.map((r) => (
                                    <RolePill key={r} role={r} label={t(`roles.${r}`)} />
                                  ))}
                                </div>
                                <p className="font-mono-code text-[11.5px] text-[var(--ink-muted)]">
                                  @{member.username}
                                </p>
                              </div>
                            </div>

                            {isRemovable && (
                              <Button
                                variant="ghost"
                                size="sm"
                                onClick={() => setRemoveMemberTarget(member)}
                                className="text-[var(--status-danger)] hover:bg-[var(--status-danger-subtle)]"
                              >
                                <Trash2 className="h-3.5 w-3.5" />
                                {t('common.remove')}
                              </Button>
                            )}
                          </div>
                        );
                      })}
                    </div>

                    {task.allowed_actions.manage_members && (
                      <form
                        onSubmit={(e) => {
                          e.preventDefault();
                          if (newMemberId) {
                            addMemberMutation.mutate({
                              accountId: newMemberId,
                              role: newMemberRole,
                            });
                          }
                        }}
                        className="flex flex-wrap sm:flex-nowrap items-center gap-2"
                      >
                        <Select
                          value={newMemberId}
                          onChange={(e) => setNewMemberId(e.target.value)}
                          aria-label={t('tasks.detail.addMemberPlaceholder')}
                          className="h-8 flex-1 min-w-[160px] text-[12.5px]"
                        >
                          <option value="">{t('tasks.detail.addMemberPlaceholder')}</option>
                          {candidateProjectMembers.map((m) => (
                            <option key={m.account_id} value={m.account_id}>
                              {m.display_name} (@{m.username}) — {t(`common.${m.kind}`)}
                            </option>
                          ))}
                        </Select>
                        <Select
                          value={newMemberRole}
                          onChange={(e) =>
                            setNewMemberRole(e.target.value as 'participant' | 'observer')
                          }
                          aria-label={t('common.role')}
                          className="h-8 w-[124px] text-[12.5px]"
                        >
                          <option value="participant">{t('tasks.detail.addAsParticipant')}</option>
                          <option value="observer">{t('tasks.detail.addAsObserver')}</option>
                        </Select>
                        <Button
                          type="submit"
                          variant="secondary"
                          size="sm"
                          disabled={!newMemberId}
                          loading={addMemberMutation.isPending}
                        >
                          <UserPlus className="h-3.5 w-3.5" />
                          {t('tasks.detail.addMemberButton')}
                        </Button>
                      </form>
                    )}
                  </section>

                  {/* Audit Timeline / Session Messages (Frozen Historical Snapshots) */}
                  <section className="space-y-3 pt-2 border-t border-[var(--border-subtle)] pb-4">
                    <div className="flex items-center gap-2">
                      <History className="h-4 w-4 text-[var(--ink-muted)]" />
                      <h3 className="text-[13.5px] font-semibold text-[var(--ink-primary)]">
                        {t('tasks.detail.timelineHeading')}
                      </h3>
                    </div>

                    {messages.length === 0 ? (
                      <p className="text-[12.5px] text-[var(--ink-muted)]">
                        {t('tasks.detail.timelineEmpty')}
                      </p>
                    ) : (
                      <ol className="space-y-2.5">
                        {messages.map((msg) => (
                          <TimelineEntry key={msg.id} msg={msg} locale={locale} />
                        ))}
                      </ol>
                    )}
                  </section>
                </>
              )}
            </div>
          </RadixDialog.Content>
        </RadixDialog.Portal>
      </RadixDialog.Root>

      {/* Member Removal Confirmation */}
      <ConfirmDialog
        open={Boolean(removeMemberTarget)}
        onOpenChange={(isOpen) => {
          if (!isOpen) setRemoveMemberTarget(null);
        }}
        title={t('common.remove')}
        description={
          removeMemberTarget
            ? t('tasks.detail.removeMemberConfirm', { name: removeMemberTarget.display_name })
            : ''
        }
        confirmLabel={t('common.remove')}
        cancelLabel={t('common.cancel')}
        destructive
        loading={removeMemberMutation.isPending}
        onConfirm={() => {
          if (removeMemberTarget) {
            removeMemberMutation.mutate(removeMemberTarget.account_id);
          }
        }}
      />

      {/* State Transition Confirmation */}
      <ConfirmDialog
        open={Boolean(stateConfirm)}
        onOpenChange={(isOpen) => {
          if (!isOpen) setStateConfirm(null);
        }}
        title={stateConfirm ? t(`tasks.detail.actions.${stateConfirm}`) : ''}
        description={stateConfirm ? t(`tasks.detail.actions.${stateConfirm}Confirm`) : ''}
        confirmLabel={stateConfirm ? t(`tasks.detail.actions.${stateConfirm}`) : t('common.confirm')}
        cancelLabel={t('common.cancel')}
        destructive={stateConfirm === 'cancel'}
        loading={stateMutation.isPending}
        onConfirm={() => {
          if (stateConfirm) {
            stateMutation.mutate(stateConfirm);
          }
        }}
      />
    </>
  );
}

function TimelineEntry({ msg, locale }: { msg: SessionMessageDTO; locale: string }) {
  const { t } = useTranslation();

  const KindIcon =
    msg.sender_kind_snapshot === 'agent'
      ? Bot
      : msg.sender_kind_snapshot === 'system'
        ? Cpu
        : User;

  const roleText =
    msg.sender_role_snapshot === 'system'
      ? t('tasks.detail.snapshotKindSystem')
      : t(`roles.${msg.sender_role_snapshot}`);

  const isSystemEvent = msg.kind === 'system_event' && Boolean(msg.event_type);
  const mentionTargets = msg.mentions
    .map((m) => (m.name_snapshot ? `@${m.name_snapshot}` : ''))
    .filter(Boolean)
    .join(', ');

  return (
    <li className="rounded-[var(--radius-md)] border border-[var(--border-subtle)] bg-[var(--surface-canvas)]/70 px-3.5 py-2.5 space-y-1.5">
      <div className="flex flex-wrap items-center justify-between gap-2 text-[12px]">
        <div className="flex flex-wrap items-center gap-1.5">
          <KindIcon className="h-3.5 w-3.5 text-[var(--ink-muted)] shrink-0" aria-hidden="true" />
          <span className="font-medium text-[var(--ink-primary)]">
            {msg.sender_name_snapshot}
          </span>
          <Badge tone={msg.sender_kind_snapshot === 'agent' ? 'brand' : 'neutral'}>
            {t(`common.${msg.sender_kind_snapshot}`)}
          </Badge>
          <span className="text-[11.5px] text-[var(--ink-muted)]">{roleText}</span>
        </div>
        <time className="tabular-nums text-[11.5px] text-[var(--ink-muted)]">
          {formatDateTime(msg.created_at, locale)}
        </time>
      </div>

      {msg.recalled_at ? (
        <p className="text-[13px] italic text-[var(--ink-muted)]">
          {t('tasks.detail.messageRecalled')}
        </p>
      ) : isSystemEvent ? (
        <p className="text-[13px] text-[var(--ink-secondary)]">
          {formatSystemEvent(
            {
              eventType: msg.event_type!,
              payload: msg.event_payload,
              actorName: msg.sender_name_snapshot,
            },
            t,
          )}
        </p>
      ) : msg.kind === 'assignment_notice' ? (
        <div className="space-y-1">
          <p className="text-[13px] text-[var(--ink-secondary)]">
            {mentionTargets
              ? t('tasks.detail.assignmentNotice', { target: mentionTargets })
              : t('tasks.detail.assignmentNoticeFallback')}
          </p>
          {msg.content.trim() && <SafeMarkdown content={msg.content} className="text-[13px]" />}
        </div>
      ) : (
        <SafeMarkdown content={msg.content} className="text-[13px]" />
      )}
    </li>
  );
}
