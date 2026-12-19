import { type FormEvent, useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Plus, Trash2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { AuthMeResponse, CustomFieldDTO, TaskPriority } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Button } from '@/components/ui/Button';
import { Dialog } from '@/components/ui/Dialog';
import { Field, Input, Select, Textarea } from '@/components/ui/Input';
import { getLocalTodayCivilDate } from '@/features/tasks/scheduleMath';
import { useTaskViewStore } from '@/stores/useTaskViewStore';

interface CreateTaskDialogProps {
  me: AuthMeResponse;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  defaultProjectId?: string;
}

export function CreateTaskDialog({
  me,
  open,
  onOpenChange,
  defaultProjectId = '',
}: CreateTaskDialogProps) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const setSelectedTaskId = useTaskViewStore((s) => s.setSelectedTaskId);

  const today = getLocalTodayCivilDate();
  const [projectId, setProjectId] = useState(defaultProjectId);
  const [title, setTitle] = useState('');
  const [priority, setPriority] = useState<TaskPriority>('P2');
  const [ownerId, setOwnerId] = useState(me.account.id);
  const [plannedStartDate, setPlannedStartDate] = useState(today);
  const [plannedDueDate, setPlannedDueDate] = useState(today);
  const [goal, setGoal] = useState('');
  const [acceptanceCriteria, setAcceptanceCriteria] = useState('');
  const [participantIds, setParticipantIds] = useState<string[]>([]);
  const [observerIds, setObserverIds] = useState<string[]>([]);
  const [checklistItems, setChecklistItems] = useState<string[]>([]);
  const [newStepText, setNewStepText] = useState('');
  const [customFields, setCustomFields] = useState<CustomFieldDTO[]>([]);
  const [formError, setFormError] = useState<string | null>(null);

  const projectsQuery = useQuery({
    queryKey: queryKeys.projects(),
    queryFn: () => api.listProjects(),
    enabled: open,
  });

  const projects = projectsQuery.data?.projects ?? [];

  useEffect(() => {
    if (!open) return;
    if (defaultProjectId && projects.some((p) => p.id === defaultProjectId)) {
      setProjectId(defaultProjectId);
    } else if (!projectId && projects.length > 0) {
      setProjectId(projects[0]!.id);
    }
  }, [open, defaultProjectId, projects, projectId]);

  const membersQuery = useQuery({
    queryKey: queryKeys.projectMembers(projectId),
    queryFn: () => api.listProjectMembers(projectId),
    enabled: open && Boolean(projectId),
  });

  const activeMembers = (membersQuery.data?.members ?? []).filter((m) => m.status === 'active');

  useEffect(() => {
    if (!open || activeMembers.length === 0) return;
    const ownerExists = activeMembers.some((m) => m.account_id === ownerId);
    if (!ownerExists) {
      const selfMember = activeMembers.find((m) => m.account_id === me.account.id);
      setOwnerId(selfMember?.account_id ?? activeMembers[0]!.account_id);
    }
  }, [open, activeMembers, ownerId, me.account.id]);

  const createMutation = useMutation({
    mutationFn: api.createTask,
    onSuccess: async (res) => {
      await queryClient.invalidateQueries({ queryKey: ['tasks'] });
      resetForm();
      onOpenChange(false);
      setSelectedTaskId(res.task.id);
    },
    onError: (err) => setFormError(formatApiError(err, t)),
  });

  function resetForm() {
    setTitle('');
    setPriority('P2');
    setPlannedStartDate(today);
    setPlannedDueDate(today);
    setGoal('');
    setAcceptanceCriteria('');
    setParticipantIds([]);
    setObserverIds([]);
    setChecklistItems([]);
    setNewStepText('');
    setCustomFields([]);
    setFormError(null);
  }

  function toggleRoleMember(accountId: string, role: 'participant' | 'observer') {
    if (role === 'participant') {
      setParticipantIds((prev) =>
        prev.includes(accountId) ? prev.filter((id) => id !== accountId) : [...prev, accountId],
      );
      setObserverIds((prev) => prev.filter((id) => id !== accountId));
    } else {
      setObserverIds((prev) =>
        prev.includes(accountId) ? prev.filter((id) => id !== accountId) : [...prev, accountId],
      );
      setParticipantIds((prev) => prev.filter((id) => id !== accountId));
    }
  }

  function handleAddStep() {
    const trimmed = newStepText.trim();
    if (!trimmed) return;
    setChecklistItems((prev) => [...prev, trimmed]);
    setNewStepText('');
  }

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError(null);

    if (!projectId) {
      setFormError(t('tasks.create.noProjectsHint'));
      return;
    }
    if (plannedDueDate < plannedStartDate) {
      setFormError(t('tasks.create.dueBeforeStartError'));
      return;
    }

    const cleanedFields = customFields
      .map((f) => ({ key: f.key.trim(), value: f.value.trim() }))
      .filter((f) => f.key.length > 0);

    createMutation.mutate({
      project_id: projectId,
      title: title.trim(),
      priority,
      owner_id: ownerId || undefined,
      participant_ids: participantIds.length > 0 ? participantIds : undefined,
      observer_ids: observerIds.length > 0 ? observerIds : undefined,
      planned_start_date: plannedStartDate || undefined,
      planned_due_date: plannedDueDate,
      goal: goal.trim(),
      acceptance_criteria: acceptanceCriteria.trim() || undefined,
      checklist: checklistItems.length > 0 ? checklistItems : undefined,
      custom_fields: cleanedFields.length > 0 ? cleanedFields : undefined,
    });
  }

  const nonOwnerMembers = activeMembers.filter(
    (m) => m.account_id !== ownerId && m.account_id !== me.account.id,
  );

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        onOpenChange(next);
        if (!next) setFormError(null);
      }}
      title={t('tasks.create.title')}
      maxWidthClassName="max-w-2xl"
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        {formError && <Alert tone="error">{formError}</Alert>}

        {projects.length === 0 && !projectsQuery.isLoading ? (
          <Alert tone="info">{t('tasks.create.noProjectsHint')}</Alert>
        ) : null}

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
          <Field label={t('tasks.create.projectLabel')} htmlFor="create-task-project" required>
            <Select
              id="create-task-project"
              value={projectId}
              onChange={(e) => {
                setProjectId(e.target.value);
                setParticipantIds([]);
                setObserverIds([]);
              }}
              required
            >
              <option value="">{t('tasks.create.selectProject')}</option>
              {projects.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.team_name} / {p.name}
                </option>
              ))}
            </Select>
          </Field>

          <Field label={t('tasks.create.ownerLabel')} htmlFor="create-task-owner" required>
            <Select
              id="create-task-owner"
              value={ownerId}
              onChange={(e) => {
                const nextOwner = e.target.value;
                setOwnerId(nextOwner);
                setParticipantIds((prev) => prev.filter((id) => id !== nextOwner));
                setObserverIds((prev) => prev.filter((id) => id !== nextOwner));
              }}
              required
            >
              {activeMembers.map((m) => (
                <option key={m.account_id} value={m.account_id}>
                  {m.display_name} (@{m.username}) — {t(`common.${m.kind}`)}
                </option>
              ))}
            </Select>
          </Field>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-[1fr_110px] gap-3.5">
          <Field label={t('tasks.create.titleLabel')} htmlFor="create-task-title" required>
            <Input
              id="create-task-title"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder={t('tasks.create.titlePlaceholder')}
              required
            />
          </Field>

          <Field label={t('tasks.create.priorityLabel')} htmlFor="create-task-priority" required>
            <Select
              id="create-task-priority"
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

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
          <Field
            label={t('tasks.create.plannedStartLabel')}
            htmlFor="create-task-start"
            hint={t('tasks.create.plannedStartHint')}
            required
          >
            <Input
              id="create-task-start"
              type="date"
              value={plannedStartDate}
              onChange={(e) => {
                setPlannedStartDate(e.target.value);
                if (plannedDueDate < e.target.value) {
                  setPlannedDueDate(e.target.value);
                }
              }}
              required
            />
          </Field>

          <Field label={t('tasks.create.plannedDueLabel')} htmlFor="create-task-due" required>
            <Input
              id="create-task-due"
              type="date"
              min={plannedStartDate}
              value={plannedDueDate}
              onChange={(e) => setPlannedDueDate(e.target.value)}
              required
            />
          </Field>
        </div>

        <Field label={t('tasks.create.goalLabel')} htmlFor="create-task-goal" required>
          <Textarea
            id="create-task-goal"
            value={goal}
            onChange={(e) => setGoal(e.target.value)}
            placeholder={t('tasks.create.goalPlaceholder')}
            required
          />
        </Field>

        <Field
          label={t('tasks.create.acceptanceLabel')}
          htmlFor="create-task-ac"
          optionalLabel={t('common.optional')}
        >
          <Textarea
            id="create-task-ac"
            value={acceptanceCriteria}
            onChange={(e) => setAcceptanceCriteria(e.target.value)}
            placeholder={t('tasks.create.acceptancePlaceholder')}
          />
        </Field>

        {/* Optional Participants & Observers from active project members */}
        {nonOwnerMembers.length > 0 && (
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <div className="space-y-1.5">
              <p className="text-[13px] font-medium text-[var(--ink-primary)]">
                {t('tasks.create.participantsLabel')}
              </p>
              <div className="max-h-28 overflow-y-auto rounded-[var(--radius-md)] border border-[var(--border-default)] p-2 space-y-1">
                {nonOwnerMembers.map((m) => (
                  <label
                    key={m.account_id}
                    className="flex items-center gap-2 text-[12.5px] cursor-pointer"
                  >
                    <input
                      type="checkbox"
                      checked={participantIds.includes(m.account_id)}
                      onChange={() => toggleRoleMember(m.account_id, 'participant')}
                    />
                    <span className="truncate">{m.display_name}</span>
                  </label>
                ))}
              </div>
            </div>

            <div className="space-y-1.5">
              <p className="text-[13px] font-medium text-[var(--ink-primary)]">
                {t('tasks.create.observersLabel')}
              </p>
              <div className="max-h-28 overflow-y-auto rounded-[var(--radius-md)] border border-[var(--border-default)] p-2 space-y-1">
                {nonOwnerMembers.map((m) => (
                  <label
                    key={m.account_id}
                    className="flex items-center gap-2 text-[12.5px] cursor-pointer"
                  >
                    <input
                      type="checkbox"
                      checked={observerIds.includes(m.account_id)}
                      onChange={() => toggleRoleMember(m.account_id, 'observer')}
                    />
                    <span className="truncate">{m.display_name}</span>
                  </label>
                ))}
              </div>
            </div>
          </div>
        )}

        {/* Initial Checklist Steps */}
        <div className="space-y-2">
          <p className="text-[13px] font-medium text-[var(--ink-primary)]">
            {t('tasks.create.checklistLabel')}
          </p>
          <div className="flex gap-2">
            <Input
              value={newStepText}
              onChange={(e) => setNewStepText(e.target.value)}
              placeholder={t('tasks.create.checklistPlaceholder')}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault();
                  handleAddStep();
                }
              }}
            />
            <Button variant="secondary" size="sm" onClick={handleAddStep}>
              <Plus className="h-3.5 w-3.5" />
              {t('tasks.create.addStep')}
            </Button>
          </div>
          {checklistItems.length > 0 && (
            <ul className="space-y-1">
              {checklistItems.map((step, idx) => (
                <li
                  key={idx}
                  className="flex items-center justify-between gap-2 rounded-[var(--radius-sm)] border border-[var(--border-subtle)] bg-[var(--surface-subtle)] px-2.5 py-1.5 text-[12.5px]"
                >
                  <span className="truncate">{step}</span>
                  <button
                    type="button"
                    aria-label={t('common.remove')}
                    onClick={() =>
                      setChecklistItems((prev) => prev.filter((_, i) => i !== idx))
                    }
                    className="text-[var(--ink-muted)] hover:text-[var(--status-danger)]"
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>

        {/* Initial Custom KV Fields */}
        <div className="space-y-2">
          <div className="flex items-center justify-between">
            <p className="text-[13px] font-medium text-[var(--ink-primary)]">
              {t('tasks.create.customFieldsLabel')}
            </p>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => setCustomFields((prev) => [...prev, { key: '', value: '' }])}
            >
              <Plus className="h-3.5 w-3.5" />
              {t('tasks.create.addField')}
            </Button>
          </div>
          {customFields.map((field, idx) => (
            <div key={idx} className="flex items-center gap-2">
              <Input
                value={field.key}
                onChange={(e) =>
                  setCustomFields((prev) =>
                    prev.map((f, i) => (i === idx ? { ...f, key: e.target.value } : f)),
                  )
                }
                placeholder={t('tasks.create.fieldKeyPlaceholder')}
                className="flex-1"
              />
              <Input
                value={field.value}
                onChange={(e) =>
                  setCustomFields((prev) =>
                    prev.map((f, i) => (i === idx ? { ...f, value: e.target.value } : f)),
                  )
                }
                placeholder={t('tasks.create.fieldValuePlaceholder')}
                className="flex-1"
              />
              <Button
                variant="ghost"
                size="icon"
                aria-label={t('common.remove')}
                onClick={() => setCustomFields((prev) => prev.filter((_, i) => i !== idx))}
              >
                <Trash2 className="h-3.5 w-3.5" />
              </Button>
            </div>
          ))}
        </div>

        <div className="flex justify-end gap-2 pt-2 border-t border-[var(--border-subtle)]">
          <Button variant="secondary" onClick={() => onOpenChange(false)}>
            {t('common.cancel')}
          </Button>
          <Button
            type="submit"
            variant="primary"
            disabled={!projectId || projects.length === 0}
            loading={createMutation.isPending}
          >
            {createMutation.isPending ? t('common.creating') : t('tasks.create.submitButton')}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
