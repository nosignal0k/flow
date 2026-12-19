import { type FormEvent, useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  ArrowRightLeft,
  Bot,
  Calendar,
  Check,
  CheckCircle2,
  Clock,
  Link2,
  Lock,
  Pause,
  Pencil,
  Play,
  Plus,
  Send,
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
import type { CustomFieldDTO, TaskDetailDTO, TaskMemberDTO, TaskPriority } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge, RolePill } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { ConfirmDialog, Dialog } from '@/components/ui/Dialog';
import { Field, Input, Select, Textarea } from '@/components/ui/Input';
import { SafeMarkdown, sanitizeLinkHref } from '@/components/ui/SafeMarkdown';
import { cn } from '@/lib/cn';

type StateActionKind = 'complete' | 'pause' | 'resume' | 'cancel';

interface TaskDetailContentProps {
  taskId: string;
}

export function TaskDetailContent({ taskId }: TaskDetailContentProps) {
  const { t } = useTranslation();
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

  // M3 dialogs: Request Review, Approve/Reject Review, Request Handover
  const [requestReviewOpen, setRequestReviewOpen] = useState(false);
  const [deliverySummary, setDeliverySummary] = useState('');
  const [reviewLinks, setReviewLinks] = useState<string[]>([]);
  const [reviewLinkInput, setReviewLinkInput] = useState('');
  const [reviewLinkErr, setReviewLinkErr] = useState<string | null>(null);

  const [approveOpen, setApproveOpen] = useState(false);
  const [approveComment, setApproveComment] = useState('');
  const [rejectOpen, setRejectOpen] = useState(false);
  const [rejectReason, setRejectReason] = useState('');

  const [handoverOpen, setHandoverOpen] = useState(false);
  const [handoverTargetId, setHandoverTargetId] = useState('');
  const [handoverNote, setHandoverNote] = useState('');

  const [actionError, setActionError] = useState<string | null>(null);

  const taskQuery = useQuery({
    queryKey: queryKeys.taskDetail(taskId),
    queryFn: () => api.getTask(taskId),
  });

  const task: TaskDetailDTO | undefined = taskQuery.data?.task;

  const projectMembersQuery = useQuery({
    queryKey: queryKeys.projectMembers(task?.project_id ?? ''),
    queryFn: () => api.listProjectMembers(task!.project_id),
    enabled: Boolean(task?.project_id && task.allowed_actions.manage_members),
  });

  useEffect(() => {
    setEditingCore(false);
    setAdvancingStart(false);
    setEditingCustomFields(false);
    setEditingStepId(null);
    setNewStepTitle('');
    setNewMemberId('');
    setActionError(null);
  }, [taskId]);

  async function invalidateAll() {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: queryKeys.taskDetail(taskId) }),
      queryClient.invalidateQueries({ queryKey: queryKeys.taskMessages(taskId) }),
      queryClient.invalidateQueries({ queryKey: ['tasks'] }),
      queryClient.invalidateQueries({ queryKey: ['inbox'] }),
    ]);
  }

  const updateTaskMutation = useMutation({
    mutationFn: (payload: Parameters<typeof api.updateTask>[1]) => api.updateTask(taskId, payload),
    onSuccess: async () => {
      setEditingCore(false);
      setAdvancingStart(false);
      setEditingCustomFields(false);
      setActionError(null);
      await invalidateAll();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const addChecklistMutation = useMutation({
    mutationFn: (stepTitle: string) => api.addChecklistItem(taskId, stepTitle),
    onSuccess: async () => {
      setNewStepTitle('');
      setActionError(null);
      await invalidateAll();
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
    }) => api.updateChecklistItem(taskId, itemId, data),
    onSuccess: async () => {
      setEditingStepId(null);
      setActionError(null);
      await invalidateAll();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const deleteChecklistMutation = useMutation({
    mutationFn: (itemId: string) => api.deleteChecklistItem(taskId, itemId),
    onSuccess: async () => {
      setActionError(null);
      await invalidateAll();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const addMemberMutation = useMutation({
    mutationFn: ({ accountId, role }: { accountId: string; role: 'participant' | 'observer' }) =>
      api.addTaskMember(taskId, accountId, role),
    onSuccess: async () => {
      setNewMemberId('');
      setActionError(null);
      await invalidateAll();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const removeMemberMutation = useMutation({
    mutationFn: (accountId: string) => api.removeTaskMember(taskId, accountId),
    onSuccess: async () => {
      setRemoveMemberTarget(null);
      setActionError(null);
      await invalidateAll();
    },
    onError: (err) => {
      setRemoveMemberTarget(null);
      setActionError(formatApiError(err, t));
    },
  });

  const stateMutation = useMutation({
    mutationFn: (kind: StateActionKind) => {
      if (kind === 'complete') return api.completeTask(taskId);
      if (kind === 'pause') return api.pauseTask(taskId);
      if (kind === 'resume') return api.resumeTask(taskId);
      return api.cancelTask(taskId);
    },
    onSuccess: async () => {
      setStateConfirm(null);
      setActionError(null);
      await invalidateAll();
    },
    onError: (err) => {
      setStateConfirm(null);
      setActionError(formatApiError(err, t));
    },
  });

  const requestReviewMutation = useMutation({
    mutationFn: (data: { delivery_summary: string; links?: string[] }) =>
      api.requestTaskReview(taskId, data),
    onSuccess: async () => {
      setRequestReviewOpen(false);
      setDeliverySummary('');
      setReviewLinks([]);
      setReviewLinkInput('');
      setActionError(null);
      await invalidateAll();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const approveReviewMutation = useMutation({
    mutationFn: (comment?: string) => api.approveTaskReview(taskId, comment),
    onSuccess: async () => {
      setApproveOpen(false);
      setApproveComment('');
      setActionError(null);
      await invalidateAll();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const rejectReviewMutation = useMutation({
    mutationFn: (reason: string) => api.rejectTaskReview(taskId, reason),
    onSuccess: async () => {
      setRejectOpen(false);
      setRejectReason('');
      setActionError(null);
      await invalidateAll();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const requestHandoverMutation = useMutation({
    mutationFn: (data: { target_account_id: string; note?: string }) =>
      api.requestTaskHandover(taskId, data),
    onSuccess: async () => {
      setHandoverOpen(false);
      setHandoverTargetId('');
      setHandoverNote('');
      setActionError(null);
      await invalidateAll();
    },
    onError: (err) => setActionError(formatApiError(err, t)),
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

  if (taskQuery.isError) {
    return <Alert tone="error">{formatApiError(taskQuery.error, t)}</Alert>;
  }

  if (!task) {
    return <p className="py-8 text-center text-[13px] text-[var(--ink-muted)]">{t('app.loading')}</p>;
  }

  const existingMemberIds = new Set(task.members.map((m) => m.account_id));
  const candidateProjectMembers = (projectMembersQuery.data?.members ?? []).filter(
    (m) => m.status === 'active' && !existingMemberIds.has(m.account_id),
  );
  const handoverCandidates = task.members.filter(
    (m) => m.status === 'active' && m.roles.includes('participant') && !m.roles.includes('owner'),
  );
  const checkedCount = task.checklist.filter((c) => c.checked).length;

  const hasAnyLifecycleAction =
    task.allowed_actions.request_review ||
    task.allowed_actions.review ||
    task.allowed_actions.request_handover ||
    task.allowed_actions.direct_complete ||
    task.allowed_actions.pause ||
    task.allowed_actions.resume ||
    task.allowed_actions.cancel;

  return (
    <div className="space-y-5">
      {actionError && <Alert tone="error">{actionError}</Alert>}

      {task.viewer_role === 'admin_readonly' && (
        <Alert tone="info">{t('tasks.detail.adminReadOnlyBanner')}</Alert>
      )}

      {/* Lifecycle, Review & Handover Action Bar */}
      {hasAnyLifecycleAction && (
        <div className="flex flex-wrap items-center gap-2 rounded-[var(--radius-md)] border border-[var(--border-subtle)] bg-[var(--surface-canvas)] p-2.5">
          {task.allowed_actions.request_review && (
            <Button
              variant="primary"
              size="sm"
              onClick={() => {
                setDeliverySummary('');
                setReviewLinks([]);
                setReviewLinkInput('');
                setReviewLinkErr(null);
                setRequestReviewOpen(true);
              }}
            >
              <Send className="h-3.5 w-3.5" />
              {t('inbox.reviewDialog.requestButton')}
            </Button>
          )}
          {task.allowed_actions.review && (
            <>
              <Button
                variant="primary"
                size="sm"
                onClick={() => {
                  setApproveComment('');
                  setApproveOpen(true);
                }}
              >
                <CheckCircle2 className="h-3.5 w-3.5" />
                {t('inbox.pendingStrip.approveButton')}
              </Button>
              <Button
                variant="danger-subtle"
                size="sm"
                onClick={() => {
                  setRejectReason('');
                  setRejectOpen(true);
                }}
              >
                <XCircle className="h-3.5 w-3.5" />
                {t('inbox.pendingStrip.rejectButton')}
              </Button>
            </>
          )}
          {task.allowed_actions.request_handover && (
            <Button
              variant="secondary"
              size="sm"
              onClick={() => {
                setHandoverTargetId(handoverCandidates[0]?.account_id ?? '');
                setHandoverNote('');
                setHandoverOpen(true);
              }}
            >
              <ArrowRightLeft className="h-3.5 w-3.5" />
              {t('inbox.handoverDialog.button')}
            </Button>
          )}
          {task.allowed_actions.direct_complete && (
            <Button variant="primary" size="sm" onClick={() => setStateConfirm('complete')}>
              <CheckCircle2 className="h-3.5 w-3.5" />
              {t('tasks.detail.actions.complete')}
            </Button>
          )}
          {task.allowed_actions.pause && (
            <Button variant="secondary" size="sm" onClick={() => setStateConfirm('pause')}>
              <Pause className="h-3.5 w-3.5" />
              {t('tasks.detail.actions.pause')}
            </Button>
          )}
          {task.allowed_actions.resume && (
            <Button variant="primary" size="sm" onClick={() => setStateConfirm('resume')}>
              <Play className="h-3.5 w-3.5" />
              {t('tasks.detail.actions.resume')}
            </Button>
          )}
          {task.allowed_actions.cancel && (
            <Button variant="danger-subtle" size="sm" onClick={() => setStateConfirm('cancel')}>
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
          className="space-y-3.5 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-canvas)] p-3.5"
        >
          <div className="grid grid-cols-1 sm:grid-cols-[1fr_104px] gap-3">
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
          {/* Schedule Strip */}
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 rounded-[var(--radius-md)] border border-[var(--border-subtle)] bg-[var(--surface-canvas)] p-3">
            <div className="space-y-1">
              <div className="flex items-center justify-between gap-2">
                <span className="inline-flex items-center gap-1.5 text-[12px] text-[var(--ink-muted)]">
                  <Calendar className="h-3.5 w-3.5" />
                  {t('tasks.detail.plannedStart')}
                </span>
                {task.start_locked ? (
                  <span className="inline-flex items-center gap-1 text-[11px] text-[var(--ink-muted)]">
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
              <p className="font-mono-code tabular-nums text-[13px] font-medium text-[var(--ink-primary)]">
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
              <p className="font-mono-code tabular-nums text-[13px] font-medium text-[var(--ink-primary)]">
                {task.planned_due_date}
              </p>
            </div>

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
                  <Button variant="ghost" size="sm" onClick={() => setAdvancingStart(false)}>
                    {t('common.cancel')}
                  </Button>
                </div>
              </form>
            )}
          </div>

          {/* Goal & Acceptance Criteria */}
          <div className="space-y-3.5">
            <div className="space-y-1.5">
              <div className="flex items-center justify-between">
                <h3 className="text-[13px] font-semibold text-[var(--ink-primary)]">
                  {t('tasks.detail.goalHeading')}
                </h3>
                {task.allowed_actions.edit_core && (
                  <Button variant="ghost" size="sm" onClick={() => beginEditCore(task)}>
                    <Pencil className="h-3.5 w-3.5" />
                    {t('tasks.detail.editCore')}
                  </Button>
                )}
              </div>
              <div className="rounded-[var(--radius-md)] border border-[var(--border-subtle)] bg-[var(--surface-canvas)]/60 p-3">
                <SafeMarkdown content={task.goal} />
              </div>
            </div>

            <div className="space-y-1.5">
              <h3 className="text-[13px] font-semibold text-[var(--ink-primary)]">
                {t('tasks.detail.acceptanceHeading')}
              </h3>
              <div className="rounded-[var(--radius-md)] border border-[var(--border-subtle)] bg-[var(--surface-canvas)]/60 p-3">
                <SafeMarkdown
                  content={task.acceptance_criteria}
                  emptyPlaceholder={t('tasks.detail.acceptanceEmpty')}
                />
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Checklist */}
      <section className="space-y-2.5 pt-2 border-t border-[var(--border-subtle)]">
        <div className="flex items-baseline justify-between gap-2">
          <div className="flex items-center gap-2">
            <h3 className="text-[13px] font-semibold text-[var(--ink-primary)]">
              {t('tasks.detail.checklistHeading')}
            </h3>
            {task.checklist.length > 0 && (
              <span className="tabular-nums text-[12px] text-[var(--ink-muted)]">
                {checkedCount}/{task.checklist.length}
              </span>
            )}
          </div>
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
                <li key={item.id} className="flex items-center justify-between gap-2 px-3 py-2">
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
              className="h-8 text-[12.5px]"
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

      {/* Custom Fields */}
      <section className="space-y-2.5 pt-2 border-t border-[var(--border-subtle)]">
        <div className="flex items-center justify-between gap-2">
          <h3 className="text-[13px] font-semibold text-[var(--ink-primary)]">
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
          <form onSubmit={handleSaveCustomFields} className="space-y-2">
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
                      prev.map((f, i) => (i === idx ? { ...f, value: e.target.value } : f)),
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
                onClick={() => setCustomFieldsDraft((prev) => [...prev, { key: '', value: '' }])}
              >
                <Plus className="h-3.5 w-3.5" />
                {t('tasks.create.addField')}
              </Button>
              <div className="flex gap-2">
                <Button variant="secondary" size="sm" onClick={() => setEditingCustomFields(false)}>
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
          <dl className="divide-y divide-[var(--border-subtle)] rounded-[var(--radius-md)] border border-[var(--border-subtle)] text-[12.5px]">
            {task.custom_fields.map((field, idx) => (
              <div key={`${field.key}-${idx}`} className="grid grid-cols-[110px_1fr] gap-2 px-3 py-2">
                <dt className="font-medium text-[var(--ink-secondary)] truncate">{field.key}</dt>
                <dd className="text-[var(--ink-primary)] break-words">{field.value || '—'}</dd>
              </div>
            ))}
          </dl>
        )}
      </section>

      {/* Card Members */}
      <section className="space-y-2.5 pt-2 border-t border-[var(--border-subtle)]">
        <h3 className="text-[13px] font-semibold text-[var(--ink-primary)]">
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
                className="flex items-center justify-between gap-2 px-3 py-2"
              >
                <div className="flex items-center gap-2 min-w-0">
                  {member.kind === 'agent' ? (
                    <Bot className="h-3.5 w-3.5 shrink-0 text-[var(--accent-brand)]" />
                  ) : (
                    <User className="h-3.5 w-3.5 shrink-0 text-[var(--ink-muted)]" />
                  )}
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-1">
                      <span className="text-[13px] font-medium text-[var(--ink-primary)] truncate">
                        {member.display_name}
                      </span>
                      {member.roles.map((r) => (
                        <RolePill key={r} role={r} label={t(`roles.${r}`)} />
                      ))}
                    </div>
                    <p className="font-mono-code text-[11px] text-[var(--ink-muted)]">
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
                addMemberMutation.mutate({ accountId: newMemberId, role: newMemberRole });
              }
            }}
            className="flex flex-wrap items-center gap-1.5"
          >
            <Select
              value={newMemberId}
              onChange={(e) => setNewMemberId(e.target.value)}
              aria-label={t('tasks.detail.addMemberPlaceholder')}
              className="h-8 flex-1 min-w-[140px] text-[12px]"
            >
              <option value="">{t('tasks.detail.addMemberPlaceholder')}</option>
              {candidateProjectMembers.map((m) => (
                <option key={m.account_id} value={m.account_id}>
                  {m.display_name} (@{m.username})
                </option>
              ))}
            </Select>
            <Select
              value={newMemberRole}
              onChange={(e) => setNewMemberRole(e.target.value as 'participant' | 'observer')}
              aria-label={t('common.role')}
              className="h-8 w-[108px] text-[12px]"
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

      {/* Request Review Dialog */}
      <Dialog
        open={requestReviewOpen}
        onOpenChange={setRequestReviewOpen}
        title={t('inbox.reviewDialog.requestTitle')}
      >
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (!deliverySummary.trim() || !task.acceptance_criteria.trim()) return;
            requestReviewMutation.mutate({
              delivery_summary: deliverySummary.trim(),
              links: reviewLinks.length > 0 ? reviewLinks : undefined,
            });
          }}
          className="space-y-4"
        >
          {!task.acceptance_criteria.trim() && (
            <Alert tone="warning">{t('inbox.reviewDialog.acMissingWarning')}</Alert>
          )}
          <Field
            label={t('inbox.reviewDialog.deliverySummaryLabel')}
            htmlFor="req-review-summary"
            required
          >
            <Textarea
              id="req-review-summary"
              value={deliverySummary}
              onChange={(e) => setDeliverySummary(e.target.value)}
              placeholder={t('inbox.reviewDialog.deliverySummaryPlaceholder')}
              required
            />
          </Field>

          <div className="space-y-1.5">
            <p className="text-[13px] font-medium text-[var(--ink-primary)]">
              {t('inbox.reviewDialog.linksLabel')}
            </p>
            <div className="flex gap-2">
              <Input
                value={reviewLinkInput}
                onChange={(e) => {
                  setReviewLinkInput(e.target.value);
                  setReviewLinkErr(null);
                }}
                placeholder={t('inbox.composer.addLinkPlaceholder')}
              />
              <Button
                variant="secondary"
                size="sm"
                onClick={() => {
                  const trimmed = reviewLinkInput.trim();
                  if (!trimmed) return;
                  if (!sanitizeLinkHref(trimmed)) {
                    setReviewLinkErr(t('inbox.composer.invalidLinkError'));
                    return;
                  }
                  setReviewLinks((prev) => [...prev, trimmed]);
                  setReviewLinkInput('');
                }}
              >
                <Link2 className="h-3.5 w-3.5" />
                {t('inbox.composer.addLinkButton')}
              </Button>
            </div>
            {reviewLinkErr && (
              <p className="text-[12px] text-[var(--status-danger)]">{reviewLinkErr}</p>
            )}
            {reviewLinks.length > 0 && (
              <ul className="space-y-1">
                {reviewLinks.map((l, idx) => (
                  <li
                    key={idx}
                    className="flex items-center justify-between rounded-[var(--radius-sm)] bg-[var(--surface-subtle)] px-2.5 py-1 text-[12px]"
                  >
                    <span className="truncate">{l}</span>
                    <button
                      type="button"
                      onClick={() => setReviewLinks((prev) => prev.filter((_, i) => i !== idx))}
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>

          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setRequestReviewOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              type="submit"
              variant="primary"
              disabled={!deliverySummary.trim() || !task.acceptance_criteria.trim()}
              loading={requestReviewMutation.isPending}
            >
              {t('inbox.reviewDialog.submitRequest')}
            </Button>
          </div>
        </form>
      </Dialog>

      {/* Direct Approve Review Dialog */}
      <Dialog
        open={approveOpen}
        onOpenChange={setApproveOpen}
        title={t('inbox.reviewDialog.approveTitle')}
      >
        <form
          onSubmit={(e) => {
            e.preventDefault();
            approveReviewMutation.mutate(approveComment.trim() || undefined);
          }}
          className="space-y-4"
        >
          <Field
            label={t('inbox.reviewDialog.approveCommentLabel')}
            htmlFor="detail-approve-comment"
            optionalLabel={t('common.optional')}
          >
            <Textarea
              id="detail-approve-comment"
              value={approveComment}
              onChange={(e) => setApproveComment(e.target.value)}
              placeholder={t('inbox.reviewDialog.approveCommentPlaceholder')}
            />
          </Field>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setApproveOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" variant="primary" loading={approveReviewMutation.isPending}>
              {t('inbox.pendingStrip.approveButton')}
            </Button>
          </div>
        </form>
      </Dialog>

      {/* Direct Reject Review Dialog */}
      <Dialog
        open={rejectOpen}
        onOpenChange={setRejectOpen}
        title={t('inbox.reviewDialog.rejectTitle')}
      >
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (rejectReason.trim()) {
              rejectReviewMutation.mutate(rejectReason.trim());
            }
          }}
          className="space-y-4"
        >
          <Field
            label={t('inbox.reviewDialog.rejectReasonLabel')}
            htmlFor="detail-reject-reason"
            required
          >
            <Textarea
              id="detail-reject-reason"
              value={rejectReason}
              onChange={(e) => setRejectReason(e.target.value)}
              placeholder={t('inbox.reviewDialog.rejectReasonPlaceholder')}
              required
            />
          </Field>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setRejectOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              type="submit"
              variant="danger"
              disabled={!rejectReason.trim()}
              loading={rejectReviewMutation.isPending}
            >
              {t('inbox.pendingStrip.rejectButton')}
            </Button>
          </div>
        </form>
      </Dialog>

      {/* Request Owner Handover Dialog */}
      <Dialog
        open={handoverOpen}
        onOpenChange={setHandoverOpen}
        title={t('inbox.handoverDialog.title')}
      >
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (!handoverTargetId) return;
            requestHandoverMutation.mutate({
              target_account_id: handoverTargetId,
              note: handoverNote.trim() || undefined,
            });
          }}
          className="space-y-4"
        >
          {handoverCandidates.length === 0 ? (
            <Alert tone="info">{t('inbox.handoverDialog.noParticipantsHint')}</Alert>
          ) : (
            <Field label={t('inbox.handoverDialog.targetLabel')} htmlFor="handover-target" required>
              <Select
                id="handover-target"
                value={handoverTargetId}
                onChange={(e) => setHandoverTargetId(e.target.value)}
                required
              >
                {handoverCandidates.map((m) => (
                  <option key={m.account_id} value={m.account_id}>
                    {m.display_name} (@{m.username})
                  </option>
                ))}
              </Select>
            </Field>
          )}
          <Field
            label={t('inbox.handoverDialog.noteLabel')}
            htmlFor="handover-note"
            optionalLabel={t('common.optional')}
          >
            <Textarea
              id="handover-note"
              value={handoverNote}
              onChange={(e) => setHandoverNote(e.target.value)}
              placeholder={t('inbox.handoverDialog.notePlaceholder')}
            />
          </Field>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setHandoverOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              type="submit"
              variant="primary"
              disabled={!handoverTargetId || handoverCandidates.length === 0}
              loading={requestHandoverMutation.isPending}
            >
              {t('inbox.handoverDialog.submitButton')}
            </Button>
          </div>
        </form>
      </Dialog>

      {/* Member Removal Confirmation */}
      <ConfirmDialog
        open={Boolean(removeMemberTarget)}
        onOpenChange={(isOpen) => !isOpen && setRemoveMemberTarget(null)}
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
        onOpenChange={(isOpen) => !isOpen && setStateConfirm(null)}
        title={stateConfirm ? t(`tasks.detail.actions.${stateConfirm}`) : ''}
        description={stateConfirm ? t(`tasks.detail.actions.${stateConfirm}Confirm`) : ''}
        confirmLabel={
          stateConfirm ? t(`tasks.detail.actions.${stateConfirm}`) : t('common.confirm')
        }
        cancelLabel={t('common.cancel')}
        destructive={stateConfirm === 'cancel'}
        loading={stateMutation.isPending}
        onConfirm={() => {
          if (stateConfirm) {
            stateMutation.mutate(stateConfirm);
          }
        }}
      />
    </div>
  );
}
