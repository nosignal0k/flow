import { type FormEvent, useState } from 'react';
import * as Switch from '@radix-ui/react-switch';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  Activity,
  Bot,
  ChevronDown,
  ChevronRight,
  KeyRound,
  Pencil,
  Plus,
  RefreshCw,
  Send,
  Trash2,
  User,
  Webhook,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { AuthMeResponse, WebhookDTO, WebhookDeliveryDTO } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { CopyField } from '@/components/ui/CopyField';
import { ConfirmDialog, Dialog } from '@/components/ui/Dialog';
import { Field, Input, Select } from '@/components/ui/Input';
import { cn } from '@/lib/cn';
import { formatDateTime } from '@/lib/format';
import { usePreferencesStore } from '@/stores/usePreferencesStore';

const DEFAULT_SUPPORTED_EVENTS: readonly string[] = [
  'inbox.item_created',
  'session.message_created',
  'session.message_recalled',
  'task.created',
  'task.status_changed',
  'task.member_changed',
  'task.review_requested',
  'task.review_rejected',
  'task.handover_requested',
  'task.offboarding_succession',
];

const INBOX_CHAT_PRESET = new Set([
  'inbox.item_created',
  'session.message_created',
  'session.message_recalled',
]);

const TASK_LIFECYCLE_PRESET = new Set([
  'task.created',
  'task.status_changed',
  'task.member_changed',
  'task.review_requested',
  'task.review_rejected',
  'task.handover_requested',
  'task.offboarding_succession',
]);

function isValidWebhookUrl(raw: string): boolean {
  try {
    const parsed = new URL(raw.trim());
    return parsed.protocol === 'https:' || parsed.protocol === 'http:';
  } catch {
    return false;
  }
}

function deliveryTone(status: WebhookDeliveryDTO['status']): BadgeTone {
  if (status === 'delivered') return 'success';
  if (status === 'failed') return 'danger';
  return 'warning';
}

interface WebhooksSectionProps {
  me: AuthMeResponse;
}

export function WebhooksSection({ me }: WebhooksSectionProps) {
  const { t } = useTranslation();
  const locale = usePreferencesStore((s) => s.locale);
  const queryClient = useQueryClient();
  const isGlobalAdmin = me.account.is_global_admin;

  const [filterAccountId, setFilterAccountId] = useState('');
  const [expandedIds, setExpandedIds] = useState<Record<string, boolean>>({});
  const [createOpen, setCreateOpen] = useState(false);
  const [editTarget, setEditTarget] = useState<WebhookDTO | null>(null);
  const [rotateTarget, setRotateTarget] = useState<WebhookDTO | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<WebhookDTO | null>(null);
  const [revealedSecret, setRevealedSecret] = useState<string | null>(null);

  // Modal form fields
  const [accountId, setAccountId] = useState(me.account.id);
  const [url, setUrl] = useState('');
  const [selectedEvents, setSelectedEvents] = useState<string[]>([...DEFAULT_SUPPORTED_EVENTS]);
  const [enabled, setEnabled] = useState(true);
  const [formError, setFormError] = useState<string | null>(null);
  const [feedbackMsg, setFeedbackMsg] = useState<string | null>(null);
  const [actionError, setActionError] = useState<string | null>(null);

  const webhooksQuery = useQuery({
    queryKey: queryKeys.webhooks(filterAccountId || undefined),
    queryFn: () => api.listWebhooks(filterAccountId || undefined),
  });

  const myAgentsQuery = useQuery({
    queryKey: queryKeys.agents(true),
    queryFn: () => api.listAgents(true),
  });

  const allAccountsQuery = useQuery({
    queryKey: queryKeys.accounts({ status: 'active' }),
    queryFn: () => api.listAccounts({ status: 'active' }),
    enabled: isGlobalAdmin,
  });

  const supportedEvents =
    webhooksQuery.data?.supported_events && webhooksQuery.data.supported_events.length > 0
      ? webhooksQuery.data.supported_events
      : [...DEFAULT_SUPPORTED_EVENTS];

  const webhooks = webhooksQuery.data?.webhooks ?? [];
  const ownedAgents = myAgentsQuery.data?.agents ?? [];

  const ownerOptions: Array<{ id: string; label: string }> = isGlobalAdmin
    ? (allAccountsQuery.data?.accounts ?? [me.account]).map((acc) => ({
        id: acc.id,
        label:
          acc.id === me.account.id
            ? t('settings.tokens.personalAccount', { name: acc.display_name })
            : `${acc.display_name} (@${acc.username}) — ${t(`common.${acc.kind}`)}`,
      }))
    : [
        {
          id: me.account.id,
          label: t('settings.tokens.personalAccount', { name: me.account.display_name }),
        },
        ...ownedAgents.map((agt) => ({
          id: agt.id,
          label: t('settings.tokens.agentAccount', { name: agt.display_name }),
        })),
      ];

  const createMutation = useMutation({
    mutationFn: api.createWebhook,
    onSuccess: async (res) => {
      setCreateOpen(false);
      setFormError(null);
      setRevealedSecret(res.secret);
      await queryClient.invalidateQueries({ queryKey: ['webhooks'] });
    },
    onError: (err) => setFormError(formatApiError(err, t)),
  });

  const updateMutation = useMutation({
    mutationFn: ({ id, data }: { id: string; data: Parameters<typeof api.updateWebhook>[1] }) =>
      api.updateWebhook(id, data),
    onSuccess: async (res) => {
      setEditTarget(null);
      setRotateTarget(null);
      setFormError(null);
      setActionError(null);
      if (res.secret) {
        setRevealedSecret(res.secret);
      }
      await queryClient.invalidateQueries({ queryKey: ['webhooks'] });
    },
    onError: (err) => {
      const msg = formatApiError(err, t);
      if (editTarget) {
        setFormError(msg);
      } else {
        setRotateTarget(null);
        setActionError(msg);
      }
    },
  });

  const deleteMutation = useMutation({
    mutationFn: api.deleteWebhook,
    onSuccess: async () => {
      setDeleteTarget(null);
      setActionError(null);
      await queryClient.invalidateQueries({ queryKey: ['webhooks'] });
    },
    onError: (err) => {
      setDeleteTarget(null);
      setActionError(formatApiError(err, t));
    },
  });

  const testMutation = useMutation({
    mutationFn: api.testWebhook,
    onSuccess: async (_, webhookId) => {
      setActionError(null);
      setFeedbackMsg(t('settings.webhooks.testSentSuccess'));
      setExpandedIds((prev) => ({ ...prev, [webhookId]: true }));
      await queryClient.invalidateQueries({
        queryKey: queryKeys.webhookDeliveries(webhookId),
      });
    },
    onError: (err) => {
      setFeedbackMsg(null);
      setActionError(formatApiError(err, t));
    },
  });

  function openCreateDialog() {
    setAccountId(filterAccountId || me.account.id);
    setUrl('');
    setSelectedEvents([...supportedEvents]);
    setEnabled(true);
    setFormError(null);
    setCreateOpen(true);
  }

  function openEditDialog(webhook: WebhookDTO) {
    setUrl(webhook.url);
    setSelectedEvents([...webhook.events]);
    setEnabled(webhook.enabled);
    setFormError(null);
    setEditTarget(webhook);
  }

  function toggleEvent(evt: string) {
    setSelectedEvents((prev) =>
      prev.includes(evt) ? prev.filter((item) => item !== evt) : [...prev, evt],
    );
  }

  function applyPreset(preset: 'all' | 'inbox' | 'tasks' | 'clear') {
    if (preset === 'all') setSelectedEvents([...supportedEvents]);
    else if (preset === 'inbox')
      setSelectedEvents(supportedEvents.filter((e) => INBOX_CHAT_PRESET.has(e)));
    else if (preset === 'tasks')
      setSelectedEvents(supportedEvents.filter((e) => TASK_LIFECYCLE_PRESET.has(e)));
    else setSelectedEvents([]);
  }

  function handleFormSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError(null);

    if (!isValidWebhookUrl(url)) {
      setFormError(t('settings.webhooks.urlInvalidError'));
      return;
    }
    if (selectedEvents.length === 0) {
      setFormError(t('settings.webhooks.eventsRequiredError'));
      return;
    }

    if (editTarget) {
      updateMutation.mutate({
        id: editTarget.id,
        data: {
          url: url.trim(),
          events: selectedEvents,
          enabled,
        },
      });
    } else {
      createMutation.mutate({
        account_id: accountId || undefined,
        url: url.trim(),
        events: selectedEvents,
        enabled,
      });
    }
  }

  const formDialogOpen = createOpen || Boolean(editTarget);

  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h2 className="text-[16px] font-semibold text-[var(--ink-primary)]">
            {t('settings.webhooks.title')}
          </h2>
          <p className="text-[13px] text-[var(--ink-secondary)]">
            {t('settings.webhooks.subtitle')}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Select
            aria-label={t('settings.webhooks.ownerFilter')}
            value={filterAccountId}
            onChange={(e) => setFilterAccountId(e.target.value)}
            className="h-8 w-[220px] text-[12.5px]"
          >
            <option value="">{t('settings.webhooks.allVisibleOwners')}</option>
            {ownerOptions.map((opt) => (
              <option key={opt.id} value={opt.id}>
                {opt.label}
              </option>
            ))}
          </Select>

          <Button variant="primary" size="sm" onClick={openCreateDialog}>
            <Plus className="h-3.5 w-3.5" />
            {t('settings.webhooks.createButton')}
          </Button>
        </div>
      </div>

      {feedbackMsg && <Alert tone="success">{feedbackMsg}</Alert>}
      {webhooksQuery.isError && (
        <Alert tone="error">{formatApiError(webhooksQuery.error, t)}</Alert>
      )}
      {actionError && <Alert tone="error">{actionError}</Alert>}

      <div className="space-y-3">
        {webhooksQuery.isLoading ? (
          <div className="rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-8 text-center text-[13px] text-[var(--ink-muted)]">
            {t('app.loading')}
          </div>
        ) : webhooks.length === 0 ? (
          <div className="rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-10 text-center text-[13px] text-[var(--ink-muted)]">
            <div className="flex flex-col items-center gap-2">
              <Webhook className="h-5 w-5 opacity-60" aria-hidden="true" />
              <span>{t('settings.webhooks.empty')}</span>
            </div>
          </div>
        ) : (
          webhooks.map((wh) => {
            const expanded = Boolean(expandedIds[wh.id]);
            return (
              <div
                key={wh.id}
                data-webhook-id={wh.id}
                className="rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] overflow-hidden"
              >
                <div className="p-4 space-y-3">
                  {/* Top Row: URL + Owner + Enabled Switch */}
                  <div className="flex flex-wrap items-start justify-between gap-3">
                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <code className="font-mono-code text-[13px] font-medium text-[var(--ink-primary)] break-all">
                          {wh.url}
                        </code>
                        <Badge tone={wh.enabled ? 'success' : 'neutral'}>
                          {wh.enabled
                            ? t('settings.webhooks.enabledBadge')
                            : t('settings.webhooks.disabledBadge')}
                        </Badge>
                      </div>

                      <div className="flex flex-wrap items-center gap-3 text-[12px] text-[var(--ink-muted)]">
                        <span className="inline-flex items-center gap-1">
                          {wh.account_kind === 'agent' ? (
                            <Bot className="h-3.5 w-3.5 text-[var(--accent-brand)]" />
                          ) : (
                            <User className="h-3.5 w-3.5" />
                          )}
                          <span className="font-medium text-[var(--ink-secondary)]">
                            {wh.account_display_name}
                          </span>
                          <span className="font-mono-code">@{wh.account_username}</span>
                        </span>

                        <span className="inline-flex items-center gap-1">
                          <KeyRound className="h-3 w-3" />
                          <span className="font-mono-code">{wh.secret_masked}</span>
                        </span>

                        <span className="tabular-nums">{formatDateTime(wh.created_at, locale)}</span>
                      </div>
                    </div>

                    <div className="flex items-center gap-2 shrink-0">
                      <Switch.Root
                        checked={wh.enabled}
                        aria-label={t('settings.webhooks.enabledLabel')}
                        onCheckedChange={(checked) =>
                          updateMutation.mutate({ id: wh.id, data: { enabled: checked } })
                        }
                        className={cn(
                          'relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border border-transparent transition-colors',
                          wh.enabled ? 'bg-[var(--accent-brand)]' : 'bg-[var(--border-strong)]',
                        )}
                      >
                        <Switch.Thumb
                          className={cn(
                            'pointer-events-none block h-4 w-4 rounded-full bg-white shadow-xs transition-transform',
                            wh.enabled ? 'translate-x-4' : 'translate-x-0.5',
                          )}
                        />
                      </Switch.Root>
                    </div>
                  </div>

                  {/* Event Chips */}
                  <div className="flex flex-wrap gap-1.5">
                    {wh.events.map((evt) => (
                      <Badge key={evt} tone="neutral" className="font-mono-code text-[11px]">
                        {evt}
                      </Badge>
                    ))}
                  </div>

                  {/* Action Bar */}
                  <div className="flex flex-wrap items-center justify-between gap-2 pt-2 border-t border-[var(--border-subtle)]">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() =>
                        setExpandedIds((prev) => ({ ...prev, [wh.id]: !prev[wh.id] }))
                      }
                    >
                      {expanded ? (
                        <ChevronDown className="h-3.5 w-3.5" />
                      ) : (
                        <ChevronRight className="h-3.5 w-3.5" />
                      )}
                      <Activity className="h-3.5 w-3.5" />
                      {t('settings.webhooks.deliveriesButton')}
                    </Button>

                    <div className="flex flex-wrap items-center gap-1.5">
                      <Button
                        variant="secondary"
                        size="sm"
                        loading={testMutation.isPending && testMutation.variables === wh.id}
                        onClick={() => {
                          setFeedbackMsg(null);
                          setActionError(null);
                          testMutation.mutate(wh.id);
                        }}
                      >
                        <Send className="h-3.5 w-3.5" />
                        {t('settings.webhooks.testButton')}
                      </Button>
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => setRotateTarget(wh)}
                      >
                        <KeyRound className="h-3.5 w-3.5" />
                        {t('settings.webhooks.rotateSecretButton')}
                      </Button>
                      <Button variant="ghost" size="sm" onClick={() => openEditDialog(wh)}>
                        <Pencil className="h-3.5 w-3.5" />
                        {t('common.edit')}
                      </Button>
                      <Button
                        variant="danger-subtle"
                        size="sm"
                        onClick={() => setDeleteTarget(wh)}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                        {t('common.delete')}
                      </Button>
                    </div>
                  </div>
                </div>

                {/* Expandable Delivery Logs Panel */}
                {expanded && <WebhookDeliveriesPanel webhookId={wh.id} locale={locale} />}
              </div>
            );
          })
        )}
      </div>

      {/* Create / Edit Webhook Modal */}
      <Dialog
        open={formDialogOpen}
        onOpenChange={(open) => {
          if (!open) {
            setCreateOpen(false);
            setEditTarget(null);
            setFormError(null);
          }
        }}
        title={
          editTarget ? t('settings.webhooks.editButton') : t('settings.webhooks.createButton')
        }
        maxWidthClassName="max-w-xl"
      >
        <form onSubmit={handleFormSubmit} className="space-y-4">
          {formError && <Alert tone="error">{formError}</Alert>}

          {!editTarget && (
            <Field label={t('settings.webhooks.ownerLabel')} htmlFor="wh-owner" required>
              <Select
                id="wh-owner"
                value={accountId}
                onChange={(e) => setAccountId(e.target.value)}
              >
                {ownerOptions.map((opt) => (
                  <option key={opt.id} value={opt.id}>
                    {opt.label}
                  </option>
                ))}
              </Select>
            </Field>
          )}

          <Field
            label={t('settings.webhooks.urlLabel')}
            htmlFor="wh-url"
            hint={t('settings.webhooks.urlHint')}
            required
          >
            <Input
              id="wh-url"
              type="url"
              value={url}
              onChange={(e) => setUrl(e.target.value)}
              placeholder={t('settings.webhooks.urlPlaceholder')}
              required
            />
          </Field>

          <div className="space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-[13px] font-medium text-[var(--ink-primary)]">
                {t('settings.webhooks.eventsLabel')}
                <span className="ml-0.5 text-[var(--status-danger)]">*</span>
              </p>
              <div className="flex flex-wrap items-center gap-1">
                <Button variant="ghost" size="sm" onClick={() => applyPreset('all')}>
                  {t('settings.webhooks.presetAll')}
                </Button>
                <Button variant="ghost" size="sm" onClick={() => applyPreset('inbox')}>
                  {t('settings.webhooks.presetInboxChat')}
                </Button>
                <Button variant="ghost" size="sm" onClick={() => applyPreset('tasks')}>
                  {t('settings.webhooks.presetTasks')}
                </Button>
                <Button variant="ghost" size="sm" onClick={() => applyPreset('clear')}>
                  {t('settings.webhooks.presetClear')}
                </Button>
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-1.5 rounded-[var(--radius-md)] border border-[var(--border-default)] p-3">
              {supportedEvents.map((evt) => (
                <label
                  key={evt}
                  className="flex items-center gap-2 text-[12.5px] text-[var(--ink-primary)] cursor-pointer py-0.5"
                >
                  <input
                    type="checkbox"
                    checked={selectedEvents.includes(evt)}
                    onChange={() => toggleEvent(evt)}
                    className="rounded border-[var(--border-strong)]"
                  />
                  <span className="font-mono-code text-[12px] truncate">{evt}</span>
                </label>
              ))}
            </div>
          </div>

          <label className="flex items-center gap-2.5 text-[13px] font-medium text-[var(--ink-primary)] cursor-pointer">
            <input
              type="checkbox"
              checked={enabled}
              onChange={(e) => setEnabled(e.target.checked)}
              className="rounded border-[var(--border-strong)]"
            />
            <span>{t('settings.webhooks.enabledLabel')}</span>
          </label>

          <div className="flex justify-end gap-2 pt-2">
            <Button
              variant="secondary"
              onClick={() => {
                setCreateOpen(false);
                setEditTarget(null);
              }}
            >
              {t('common.cancel')}
            </Button>
            <Button
              type="submit"
              variant="primary"
              loading={createMutation.isPending || updateMutation.isPending}
            >
              {editTarget ? t('common.save') : t('common.create')}
            </Button>
          </div>
        </form>
      </Dialog>

      {/* One-time Signing Secret Reveal Dialog */}
      <Dialog
        open={Boolean(revealedSecret)}
        onOpenChange={(open) => {
          if (!open) setRevealedSecret(null);
        }}
        title={t('settings.webhooks.secretDialogTitle')}
        description={t('settings.webhooks.secretDialogDesc')}
      >
        {revealedSecret && (
          <div className="space-y-4">
            <CopyField value={revealedSecret} />
            <div className="flex justify-end">
              <Button variant="primary" onClick={() => setRevealedSecret(null)}>
                {t('common.close')}
              </Button>
            </div>
          </div>
        )}
      </Dialog>

      {/* Rotate Secret Confirmation */}
      <ConfirmDialog
        open={Boolean(rotateTarget)}
        onOpenChange={(open) => {
          if (!open) setRotateTarget(null);
        }}
        title={t('settings.webhooks.rotateSecretButton')}
        description={
          rotateTarget
            ? t('settings.webhooks.rotateSecretConfirm', { url: rotateTarget.url })
            : ''
        }
        confirmLabel={t('settings.webhooks.rotateSecretButton')}
        cancelLabel={t('common.cancel')}
        loading={updateMutation.isPending}
        onConfirm={() => {
          if (rotateTarget) {
            updateMutation.mutate({ id: rotateTarget.id, data: { rotate_secret: true } });
          }
        }}
      />

      {/* Delete Webhook Confirmation */}
      <ConfirmDialog
        open={Boolean(deleteTarget)}
        onOpenChange={(open) => {
          if (!open) setDeleteTarget(null);
        }}
        title={t('common.delete')}
        description={
          deleteTarget ? t('settings.webhooks.deleteConfirm', { url: deleteTarget.url }) : ''
        }
        confirmLabel={t('common.delete')}
        cancelLabel={t('common.cancel')}
        destructive
        loading={deleteMutation.isPending}
        onConfirm={() => {
          if (deleteTarget) {
            deleteMutation.mutate(deleteTarget.id);
          }
        }}
      />
    </section>
  );
}

function WebhookDeliveriesPanel({ webhookId, locale }: { webhookId: string; locale: string }) {
  const { t } = useTranslation();

  const deliveriesQuery = useQuery({
    queryKey: queryKeys.webhookDeliveries(webhookId),
    queryFn: () => api.listWebhookDeliveries(webhookId, 50),
  });

  const deliveries = deliveriesQuery.data?.deliveries ?? [];

  return (
    <div className="border-t border-[var(--border-subtle)] bg-[var(--surface-canvas)] p-3.5 space-y-2.5">
      <div className="flex items-center justify-between gap-2">
        <p className="text-[12.5px] font-semibold text-[var(--ink-primary)]">
          {t('settings.webhooks.deliveriesTitle')}
        </p>
        <Button
          variant="ghost"
          size="sm"
          loading={deliveriesQuery.isFetching}
          onClick={() => void deliveriesQuery.refetch()}
        >
          <RefreshCw className="h-3 w-3" />
          {t('common.refresh')}
        </Button>
      </div>

      {deliveriesQuery.isError && (
        <Alert tone="error">{formatApiError(deliveriesQuery.error, t)}</Alert>
      )}

      {deliveriesQuery.isLoading ? (
        <p className="py-4 text-center text-[12.5px] text-[var(--ink-muted)]">
          {t('app.loading')}
        </p>
      ) : deliveries.length === 0 ? (
        <p className="py-4 text-center text-[12.5px] text-[var(--ink-muted)]">
          {t('settings.webhooks.deliveriesEmpty')}
        </p>
      ) : (
        <div className="overflow-x-auto rounded-[var(--radius-sm)] border border-[var(--border-subtle)] bg-[var(--surface-primary)]">
          <table className="w-full border-collapse text-left text-[12px]">
            <thead>
              <tr className="border-b border-[var(--border-subtle)] bg-[var(--surface-subtle)] text-[11.5px] font-medium text-[var(--ink-secondary)]">
                <th className="px-3 py-2">{t('common.status')}</th>
                <th className="px-3 py-2">{t('settings.webhooks.deliveryEvent')}</th>
                <th className="px-3 py-2">{t('settings.webhooks.deliveryHttpStatus')}</th>
                <th className="px-3 py-2">{t('settings.webhooks.deliveryAttempts')}</th>
                <th className="px-3 py-2">{t('common.createdAt')}</th>
                <th className="px-3 py-2">{t('settings.webhooks.deliveryError')}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[var(--border-subtle)]">
              {deliveries.map((d) => (
                <tr key={d.id}>
                  <td className="px-3 py-2">
                    <Badge tone={deliveryTone(d.status)}>
                      {t(`settings.webhooks.deliveryStatus.${d.status}`)}
                    </Badge>
                  </td>
                  <td className="px-3 py-2 font-mono-code text-[var(--ink-primary)]">
                    {d.event_type}
                  </td>
                  <td className="px-3 py-2 font-mono-code tabular-nums text-[var(--ink-secondary)]">
                    {d.last_http_status ?? '—'}
                  </td>
                  <td className="px-3 py-2 tabular-nums text-[var(--ink-secondary)]">
                    {d.attempt_count}
                  </td>
                  <td className="px-3 py-2 tabular-nums text-[var(--ink-secondary)] whitespace-nowrap">
                    <div>{formatDateTime(d.delivered_at ?? d.created_at, locale)}</div>
                    {d.status === 'pending' && d.next_retry_at && (
                      <div className="text-[11px] text-[var(--ink-muted)]">
                        {t('settings.webhooks.deliveryNextRetry')}:{' '}
                        {formatDateTime(d.next_retry_at, locale)}
                      </div>
                    )}
                  </td>
                  <td className="px-3 py-2 text-[var(--status-danger)] max-w-[260px] break-words">
                    {d.last_error || '—'}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
