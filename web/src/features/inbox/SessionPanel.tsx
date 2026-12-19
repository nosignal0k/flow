import { type FormEvent, type KeyboardEvent, useEffect, useMemo, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  AlertTriangle,
  AtSign,
  Check,
  CheckCircle2,
  ExternalLink,
  Link2,
  Loader2,
  Send,
  X,
  XCircle,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { AuthMeResponse, InboxItemDTO, TaskDetailDTO } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { Dialog } from '@/components/ui/Dialog';
import { Field, Input, Textarea } from '@/components/ui/Input';
import { SafeMarkdown, sanitizeLinkHref } from '@/components/ui/SafeMarkdown';
import { SessionMessageCard } from '@/features/inbox/SessionMessageCard';
import { cn } from '@/lib/cn';
import {
  EMPTY_COMPOSER_DRAFT,
  type ReplyDraftEntry,
  useDraftStore,
} from '@/stores/useDraftStore';
import { usePreferencesStore } from '@/stores/usePreferencesStore';

interface SessionPanelProps {
  taskId: string;
  me: AuthMeResponse;
  onInboxItemsResolved?: (completedTaskId: string) => void;
}

export function SessionPanel({ taskId, me, onInboxItemsResolved }: SessionPanelProps) {
  const { t } = useTranslation();
  const locale = usePreferencesStore((s) => s.locale);
  const queryClient = useQueryClient();

  const [actionError, setActionError] = useState<string | null>(null);
  const [downgradeBanner, setDowngradeBanner] = useState<string | null>(null);
  const [mentionPickerOpen, setMentionPickerOpen] = useState(false);
  const [linkInput, setLinkInput] = useState('');
  const [linkError, setLinkError] = useState<string | null>(null);

  // Review & Handover dialogs from Pending Action Strip
  const [approveItem, setApproveItem] = useState<InboxItemDTO | null>(null);
  const [approveComment, setApproveComment] = useState('');
  const [rejectItem, setRejectItem] = useState<InboxItemDTO | null>(null);
  const [rejectReason, setRejectReason] = useState('');
  const [rejectHandoverItem, setRejectHandoverItem] = useState<InboxItemDTO | null>(null);
  const [rejectHandoverReason, setRejectHandoverReason] = useState('');

  const streamEndRef = useRef<HTMLDivElement>(null);

  const allDrafts = useDraftStore((s) => s.drafts);
  const composerDraft = useDraftStore((s) => s.composerDrafts[taskId]) ?? EMPTY_COMPOSER_DRAFT;
  const setDraft = useDraftStore((s) => s.setDraft);
  const clearDraft = useDraftStore((s) => s.clearDraft);
  const setComposerDraft = useDraftStore((s) => s.setComposerDraft);
  const clearComposerDraft = useDraftStore((s) => s.clearComposerDraft);

  const taskQuery = useQuery({
    queryKey: queryKeys.taskDetail(taskId),
    queryFn: () => api.getTask(taskId),
  });

  const messagesQuery = useQuery({
    queryKey: queryKeys.taskMessages(taskId),
    queryFn: () => api.listTaskMessages(taskId, { after_seq: 0, limit: 100 }),
  });

  const task: TaskDetailDTO | undefined = taskQuery.data?.task;
  const messages = messagesQuery.data?.messages ?? [];
  const pendingItems = messagesQuery.data?.my_pending_items ?? [];

  const isCreatorOrOwner =
    task?.viewer_role === 'creator' ||
    task?.viewer_role === 'owner' ||
    Boolean(task?.viewer_roles.includes('creator') || task?.viewer_roles.includes('owner'));

  const canPostMessage =
    task !== undefined &&
    task.status !== 'completed' &&
    task.status !== 'cancelled' &&
    (isCreatorOrOwner || task.viewer_role === 'participant');

  const canMention = canPostMessage && task?.status !== 'paused';

  const projectMembersQuery = useQuery({
    queryKey: queryKeys.projectMembers(task?.project_id ?? ''),
    queryFn: () => api.listProjectMembers(task!.project_id),
    enabled: Boolean(task?.project_id && isCreatorOrOwner && mentionPickerOpen),
  });

  // Collect superseded drafts for this task (even after backend removed item from my_pending_items)
  const supersededDrafts: ReplyDraftEntry[] = useMemo(() => {
    const prefix = `${taskId}:`;
    return Object.entries(allDrafts)
      .filter(([key, entry]) => key.startsWith(prefix) && Boolean(entry.supersededByName))
      .map(([, entry]) => entry);
  }, [allDrafts, taskId]);

  useEffect(() => {
    setActionError(null);
    setDowngradeBanner(null);
    setMentionPickerOpen(false);
    setLinkInput('');
    setLinkError(null);
  }, [taskId]);

  async function refreshAll(checkAutoAdvance = false) {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: queryKeys.taskMessages(taskId) }),
      queryClient.invalidateQueries({ queryKey: queryKeys.taskDetail(taskId) }),
      queryClient.invalidateQueries({ queryKey: ['inbox'] }),
      queryClient.invalidateQueries({ queryKey: ['tasks'] }),
    ]);
    if (checkAutoAdvance) {
      onInboxItemsResolved?.(taskId);
    }
  }

  const sendMessageMutation = useMutation({
    mutationFn: (payload: Parameters<typeof api.sendSessionMessage>[1]) =>
      api.sendSessionMessage(taskId, payload),
    onSuccess: async () => {
      clearComposerDraft(taskId);
      setMentionPickerOpen(false);
      setLinkInput('');
      setLinkError(null);
      setActionError(null);
      await refreshAll(false);
      streamEndRef.current?.scrollIntoView({ behavior: 'smooth' });
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const sendArchivedPlainMutation = useMutation({
    mutationFn: async ({
      parentMessageId,
      itemId,
      content,
      links,
    }: {
      parentMessageId: string;
      itemId?: string;
      content: string;
      links: string[];
    }) => {
      const cleanLinks = links.length > 0 ? links : undefined;
      // PRD §5.3: reply to the superseded item so backend persists an attributed `archived_late_reply`
      // carrying `resolved_by_name` (no @, no new todo). Fall back to plain message only if itemId absent.
      if (itemId) {
        await api.replyInboxItem(itemId, { content, links: cleanLinks });
      } else {
        await api.sendSessionMessage(taskId, { content, links: cleanLinks });
      }
      return parentMessageId;
    },
    onSuccess: async (parentMessageId) => {
      clearDraft(taskId, parentMessageId);
      setActionError(null);
      await refreshAll(true);
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const recallMutation = useMutation({
    mutationFn: (messageId: string) => api.recallMessage(messageId),
    onSuccess: async () => {
      setActionError(null);
      await refreshAll(false);
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const replyItemMutation = useMutation({
    mutationFn: ({
      itemId,
      parentMessageId,
      content,
      links,
    }: {
      itemId: string;
      parentMessageId: string;
      content: string;
      links: string[];
    }) =>
      api
        .replyInboxItem(itemId, { content, links: links.length > 0 ? links : undefined })
        .then((res) => ({ res, parentMessageId })),
    onSuccess: async ({ res, parentMessageId }) => {
      clearDraft(taskId, parentMessageId);
      setActionError(null);
      if (res.downgraded_from_race && res.resolved_by_name) {
        setDowngradeBanner(
          t('inbox.pendingStrip.downgradedToast', { name: res.resolved_by_name }),
        );
      }
      await refreshAll(true);
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const ackItemMutation = useMutation({
    mutationFn: (itemId: string) => api.acknowledgeInboxItem(itemId),
    onSuccess: async () => {
      setActionError(null);
      await refreshAll(true);
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const approveItemMutation = useMutation({
    mutationFn: ({ itemId, comment }: { itemId: string; comment?: string }) =>
      api.approveInboxItem(itemId, comment),
    onSuccess: async () => {
      setApproveItem(null);
      setApproveComment('');
      setActionError(null);
      await refreshAll(true);
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const rejectItemMutation = useMutation({
    mutationFn: ({ itemId, reason }: { itemId: string; reason: string }) =>
      api.rejectInboxItem(itemId, reason),
    onSuccess: async () => {
      setRejectItem(null);
      setRejectReason('');
      setActionError(null);
      await refreshAll(true);
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const acceptHandoverMutation = useMutation({
    mutationFn: (itemId: string) => api.acceptHandoverItem(itemId),
    onSuccess: async () => {
      setActionError(null);
      await refreshAll(true);
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  const rejectHandoverMutation = useMutation({
    mutationFn: ({ itemId, reason }: { itemId: string; reason?: string }) =>
      api.rejectHandoverItem(itemId, reason),
    onSuccess: async () => {
      setRejectHandoverItem(null);
      setRejectHandoverReason('');
      setActionError(null);
      await refreshAll(true);
    },
    onError: (err) => setActionError(formatApiError(err, t)),
  });

  // Build mention candidates strictly enforcing PRD role rules
  const mentionCandidates = useMemo(() => {
    if (!task) return [];
    const list: Array<{
      account_id: string;
      display_name: string;
      username: string;
      tag?: 'observer' | 'project_member';
    }> = [];
    const seen = new Set<string>();

    for (const m of task.members) {
      if (m.status !== 'active' || m.account_id === me.account.id) continue;
      const isOnlyObserver = m.roles.length === 1 && m.roles[0] === 'observer';
      if (isOnlyObserver && !isCreatorOrOwner) {
        continue; // Participants cannot @ Observers
      }
      seen.add(m.account_id);
      list.push({
        account_id: m.account_id,
        display_name: m.display_name,
        username: m.username,
        tag: isOnlyObserver ? 'observer' : undefined,
      });
    }

    if (isCreatorOrOwner) {
      for (const pm of projectMembersQuery.data?.members ?? []) {
        if (pm.status !== 'active' || pm.account_id === me.account.id || seen.has(pm.account_id)) {
          continue;
        }
        seen.add(pm.account_id);
        list.push({
          account_id: pm.account_id,
          display_name: pm.display_name,
          username: pm.username,
          tag: 'project_member',
        });
      }
    }

    return list;
  }, [task, me.account.id, isCreatorOrOwner, projectMembersQuery.data?.members]);

  function toggleMention(accountId: string) {
    const next = composerDraft.mentionIds.includes(accountId)
      ? composerDraft.mentionIds.filter((id) => id !== accountId)
      : [...composerDraft.mentionIds, accountId];
    setComposerDraft(taskId, { mentionIds: next });
  }

  function handleAddLink() {
    setLinkError(null);
    const trimmed = linkInput.trim();
    if (!trimmed) return;
    if (!sanitizeLinkHref(trimmed)) {
      setLinkError(t('inbox.composer.invalidLinkError'));
      return;
    }
    setComposerDraft(taskId, { links: [...composerDraft.links, trimmed] });
    setLinkInput('');
  }

  function handleSendComposer() {
    const content = composerDraft.content.trim();
    if (!content || !canPostMessage || sendMessageMutation.isPending) return;
    setActionError(null);

    const mentionIds = canMention ? composerDraft.mentionIds : [];
    sendMessageMutation.mutate({
      content,
      links: composerDraft.links.length > 0 ? composerDraft.links : undefined,
      mention_ids: mentionIds.length > 0 ? mentionIds : undefined,
      reply_mode: mentionIds.length > 0 ? composerDraft.replyMode : undefined,
    });
  }

  function handleComposerKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
      e.preventDefault();
      handleSendComposer();
    }
  }

  if (messagesQuery.isLoading && !messagesQuery.data) {
    return (
      <div className="flex flex-1 items-center justify-center p-8 text-[13px] text-[var(--ink-muted)] gap-2">
        <Loader2 className="h-4 w-4 animate-spin" />
        <span>{t('app.loading')}</span>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 flex-col bg-[var(--surface-primary)]">
      {/* Scrollable Message Stream + Per-Item Pending Action Strip */}
      <div className="flex-1 overflow-y-auto px-4 py-4 space-y-4">
        {messagesQuery.isError && (
          <Alert tone="error">{formatApiError(messagesQuery.error, t)}</Alert>
        )}
        {actionError && <Alert tone="error">{actionError}</Alert>}
        {downgradeBanner && <Alert tone="info">{downgradeBanner}</Alert>}

        {/* Live Session Messages */}
        {messages.length === 0 ? (
          <p className="py-10 text-center text-[13px] text-[var(--ink-muted)]">
            {t('tasks.detail.timelineEmpty')}
          </p>
        ) : (
          <ol className="space-y-2.5">
            {messages.map((msg) => (
              <SessionMessageCard
                key={msg.id}
                msg={msg}
                currentAccountId={me.account.id}
                locale={locale}
                onRecall={(id) => recallMutation.mutate(id)}
                recalling={recallMutation.isPending}
              />
            ))}
          </ol>
        )}

        {/* Superseded Draft Protection Cards (never auto-jumped away!) */}
        {supersededDrafts.map((entry) => (
          <div
            key={`superseded-${entry.parentMessageId}`}
            data-superseded-draft={entry.parentMessageId}
            className="rounded-[var(--radius-md)] border border-[var(--status-warning-border)] bg-[var(--status-warning-subtle)] p-3.5 space-y-3"
          >
            <div className="flex items-start gap-2 text-[13px] text-[var(--status-warning)]">
              <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0" />
              <p className="font-medium text-[var(--ink-primary)]">
                {t('inbox.pendingStrip.supersededBanner', {
                  name: entry.supersededByName ?? '',
                })}
              </p>
            </div>
            <Textarea
              value={entry.content}
              onChange={(e) =>
                setDraft(taskId, entry.parentMessageId, e.target.value, undefined, entry.itemId)
              }
              className="min-h-[68px] bg-[var(--surface-primary)]"
            />
            <div className="flex flex-wrap items-center justify-end gap-2">
              <Button
                variant="secondary"
                size="sm"
                onClick={() => {
                  clearDraft(taskId, entry.parentMessageId);
                  onInboxItemsResolved?.(taskId);
                }}
              >
                {t('inbox.pendingStrip.discardAndLeaveButton')}
              </Button>
              <Button
                variant="primary"
                size="sm"
                loading={sendArchivedPlainMutation.isPending}
                disabled={!entry.content.trim()}
                onClick={() =>
                  sendArchivedPlainMutation.mutate({
                    parentMessageId: entry.parentMessageId,
                    itemId: entry.itemId,
                    content: entry.content.trim(),
                    links: entry.links,
                  })
                }
              >
                {t('inbox.pendingStrip.sendAsPlainButton')}
              </Button>
            </div>
          </div>
        ))}

        {/* Per-Item Pending Inbox Action Strip */}
        {pendingItems.length > 0 && (
          <section
            aria-label={t('inbox.pendingStrip.title', { count: pendingItems.length })}
            className="space-y-2.5 pt-2 border-t border-[var(--border-subtle)]"
          >
            <p className="text-[12.5px] font-semibold text-[var(--accent-brand-ink)]">
              {t('inbox.pendingStrip.title', { count: pendingItems.length })}
            </p>

            {pendingItems.map((item) => {
              const draft = allDrafts[`${taskId}:${item.message_id}`];
              const replyText = draft?.content ?? '';
              const safeLinks = (item.message.links ?? [])
                .map((raw) => ({ raw, href: sanitizeLinkHref(raw) }))
                .filter((l): l is { raw: string; href: string } => l.href !== null);

              return (
                <div
                  key={item.id}
                  data-pending-item={item.id}
                  data-action-type={item.action_type}
                  className="rounded-[var(--radius-md)] border border-[var(--accent-brand-border)] bg-[var(--accent-brand-subtle)]/35 p-3 space-y-2.5"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2 text-[12px]">
                    <div className="flex items-center gap-1.5">
                      <Badge tone="brand">
                        {t(`inbox.actionSummary.${item.action_type}`)}
                      </Badge>
                      <span className="font-medium text-[var(--ink-primary)]">
                        @{item.requester_name_snapshot}
                      </span>
                    </div>
                  </div>

                  {item.message.content.trim() && (
                    <div className="rounded-[var(--radius-sm)] bg-[var(--surface-primary)]/80 px-2.5 py-2 border border-[var(--border-subtle)]">
                      <SafeMarkdown content={item.message.content} className="text-[13px]" />
                      {safeLinks.length > 0 && (
                        <ul className="mt-1.5 flex flex-wrap gap-1.5">
                          {safeLinks.map((l, idx) => (
                            <li key={idx}>
                              <a
                                href={l.href}
                                target={l.href.startsWith('mailto:') ? undefined : '_blank'}
                                rel={l.href.startsWith('mailto:') ? undefined : 'noopener noreferrer'}
                                className="inline-flex items-center gap-1 text-[12px] text-[var(--accent-brand-ink)] underline"
                              >
                                <ExternalLink className="h-3 w-3" />
                                {l.raw}
                              </a>
                            </li>
                          ))}
                        </ul>
                      )}
                    </div>
                  )}

                  {/* Action Controls per action_type */}
                  {item.action_type === 'reply' && (
                    <form
                      onSubmit={(e: FormEvent) => {
                        e.preventDefault();
                        if (!replyText.trim()) return;
                        replyItemMutation.mutate({
                          itemId: item.id,
                          parentMessageId: item.message_id,
                          content: replyText.trim(),
                          links: draft?.links ?? [],
                        });
                      }}
                      className="space-y-2"
                    >
                      <Textarea
                        value={replyText}
                        onChange={(e) =>
                          setDraft(taskId, item.message_id, e.target.value, undefined, item.id)
                        }
                        placeholder={t('inbox.pendingStrip.replyPlaceholder', {
                          name: item.requester_name_snapshot,
                        })}
                        className="min-h-[64px] bg-[var(--surface-primary)]"
                      />
                      <div className="flex justify-end">
                        <Button
                          type="submit"
                          variant="primary"
                          size="sm"
                          disabled={!replyText.trim()}
                          loading={replyItemMutation.isPending}
                        >
                          <Send className="h-3.5 w-3.5" />
                          {t('inbox.pendingStrip.sendReply')}
                        </Button>
                      </div>
                    </form>
                  )}

                  {item.action_type === 'acknowledge' && (
                    <div className="flex justify-end">
                      <Button
                        variant="primary"
                        size="sm"
                        loading={ackItemMutation.isPending}
                        onClick={() => ackItemMutation.mutate(item.id)}
                      >
                        <Check className="h-3.5 w-3.5" />
                        {t('inbox.pendingStrip.acknowledgeButton')}
                      </Button>
                    </div>
                  )}

                  {item.action_type === 'review' && (
                    <div className="flex flex-wrap justify-end gap-2">
                      <Button
                        variant="danger-subtle"
                        size="sm"
                        onClick={() => {
                          setRejectReason('');
                          setRejectItem(item);
                        }}
                      >
                        <XCircle className="h-3.5 w-3.5" />
                        {t('inbox.pendingStrip.rejectButton')}
                      </Button>
                      <Button
                        variant="primary"
                        size="sm"
                        onClick={() => {
                          setApproveComment('');
                          setApproveItem(item);
                        }}
                      >
                        <CheckCircle2 className="h-3.5 w-3.5" />
                        {t('inbox.pendingStrip.approveButton')}
                      </Button>
                    </div>
                  )}

                  {item.action_type === 'accept_handover' && (
                    <div className="flex flex-wrap justify-end gap-2">
                      <Button
                        variant="secondary"
                        size="sm"
                        onClick={() => {
                          setRejectHandoverReason('');
                          setRejectHandoverItem(item);
                        }}
                      >
                        {t('inbox.pendingStrip.rejectHandoverButton')}
                      </Button>
                      <Button
                        variant="primary"
                        size="sm"
                        loading={acceptHandoverMutation.isPending}
                        onClick={() => acceptHandoverMutation.mutate(item.id)}
                      >
                        <Check className="h-3.5 w-3.5" />
                        {t('inbox.pendingStrip.acceptHandoverButton')}
                      </Button>
                    </div>
                  )}
                </div>
              );
            })}
          </section>
        )}

        <div ref={streamEndRef} />
      </div>

      {/* Bottom Minimalist Composer */}
      <div className="shrink-0 border-t border-[var(--border-subtle)] bg-[var(--surface-canvas)] p-3 space-y-2">
        {task && (task.status === 'completed' || task.status === 'cancelled') ? (
          <p className="text-[12.5px] text-[var(--ink-muted)] py-1">
            {t('inbox.composer.terminalNotice')}
          </p>
        ) : !canPostMessage ? (
          <p className="text-[12.5px] text-[var(--ink-muted)] py-1">
            {t('inbox.composer.readOnlyNotice')}
          </p>
        ) : (
          <>
            {task?.status === 'paused' && (
              <p className="text-[12px] text-[var(--status-warning)]">
                {t('inbox.composer.pausedMentionHint')}
              </p>
            )}

            {/* Selected Mentions + All/Any Mode Toggle */}
            {composerDraft.mentionIds.length > 0 && canMention && (
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex flex-wrap items-center gap-1">
                  {composerDraft.mentionIds.map((id) => {
                    const target = mentionCandidates.find((c) => c.account_id === id);
                    return (
                      <span
                        key={id}
                        className="inline-flex items-center gap-1 rounded-full bg-[var(--accent-brand-subtle)] border border-[var(--accent-brand-border)] px-2 py-0.5 text-[11.5px] font-medium text-[var(--accent-brand-ink)]"
                      >
                        @{target?.display_name ?? id.slice(0, 6)}
                        <button
                          type="button"
                          aria-label={t('common.remove')}
                          onClick={() => toggleMention(id)}
                          className="hover:opacity-75"
                        >
                          <X className="h-3 w-3" />
                        </button>
                      </span>
                    );
                  })}
                </div>

                {composerDraft.mentionIds.length >= 2 && (
                  <div className="inline-flex rounded-[var(--radius-sm)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-0.5 text-[11.5px]">
                    <button
                      type="button"
                      onClick={() => setComposerDraft(taskId, { replyMode: 'all' })}
                      className={cn(
                        'rounded-[3px] px-2 py-0.5 font-medium',
                        composerDraft.replyMode === 'all'
                          ? 'bg-[var(--accent-brand-subtle)] text-[var(--accent-brand-ink)]'
                          : 'text-[var(--ink-secondary)]',
                      )}
                    >
                      {t('inbox.composer.replyModeAll')}
                    </button>
                    <button
                      type="button"
                      onClick={() => setComposerDraft(taskId, { replyMode: 'any' })}
                      className={cn(
                        'rounded-[3px] px-2 py-0.5 font-medium',
                        composerDraft.replyMode === 'any'
                          ? 'bg-[var(--accent-brand-subtle)] text-[var(--accent-brand-ink)]'
                          : 'text-[var(--ink-secondary)]',
                      )}
                    >
                      {t('inbox.composer.replyModeAny')}
                    </button>
                  </div>
                )}
              </div>
            )}

            {/* Mention Candidate Picker Panel */}
            {mentionPickerOpen && canMention && (
              <div className="rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] p-2 space-y-1 max-h-40 overflow-y-auto">
                <div className="flex items-center justify-between px-1 pb-1 border-b border-[var(--border-subtle)] text-[11.5px] font-medium text-[var(--ink-muted)]">
                  <span>{t('inbox.composer.mentionPickerTitle')}</span>
                  <button
                    type="button"
                    onClick={() => setMentionPickerOpen(false)}
                    className="hover:text-[var(--ink-primary)]"
                  >
                    <X className="h-3.5 w-3.5" />
                  </button>
                </div>
                {mentionCandidates.length === 0 ? (
                  <p className="px-2 py-2 text-[12px] text-[var(--ink-muted)]">
                    {t('common.noData')}
                  </p>
                ) : (
                  mentionCandidates.map((cand) => {
                    const selected = composerDraft.mentionIds.includes(cand.account_id);
                    return (
                      <button
                        key={cand.account_id}
                        type="button"
                        onClick={() => toggleMention(cand.account_id)}
                        className={cn(
                          'flex w-full items-center justify-between gap-2 rounded-[var(--radius-sm)] px-2 py-1.5 text-left text-[12.5px] transition-colors',
                          selected
                            ? 'bg-[var(--accent-brand-subtle)] text-[var(--accent-brand-ink)] font-medium'
                            : 'hover:bg-[var(--surface-hover)] text-[var(--ink-primary)]',
                        )}
                      >
                        <span className="truncate">
                          {cand.display_name}{' '}
                          <span className="font-mono-code text-[11.5px] opacity-70">
                            @{cand.username}
                          </span>
                        </span>
                        {cand.tag === 'observer' && (
                          <Badge tone="neutral">{t('inbox.composer.mentionObserverTag')}</Badge>
                        )}
                        {cand.tag === 'project_member' && (
                          <Badge tone="neutral">
                            {t('inbox.composer.mentionProjectMemberTag')}
                          </Badge>
                        )}
                      </button>
                    );
                  })
                )}
              </div>
            )}

            {/* Attached External Links */}
            {composerDraft.links.length > 0 && (
              <div className="flex flex-wrap gap-1.5">
                {composerDraft.links.map((lnk, idx) => (
                  <span
                    key={`${lnk}-${idx}`}
                    className="inline-flex items-center gap-1 rounded-[var(--radius-sm)] border border-[var(--border-default)] bg-[var(--surface-primary)] px-2 py-0.5 text-[11.5px] text-[var(--ink-secondary)]"
                  >
                    <Link2 className="h-3 w-3 shrink-0" />
                    <span className="max-w-[200px] truncate">{lnk}</span>
                    <button
                      type="button"
                      aria-label={t('common.remove')}
                      onClick={() =>
                        setComposerDraft(taskId, {
                          links: composerDraft.links.filter((_, i) => i !== idx),
                        })
                      }
                    >
                      <X className="h-3 w-3" />
                    </button>
                  </span>
                ))}
              </div>
            )}

            <Textarea
              value={composerDraft.content}
              onChange={(e) => setComposerDraft(taskId, { content: e.target.value })}
              onKeyDown={handleComposerKeyDown}
              placeholder={t('inbox.composer.placeholder')}
              className="min-h-[72px] bg-[var(--surface-primary)]"
            />

            {linkError && <p className="text-[12px] text-[var(--status-danger)]">{linkError}</p>}

            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-1.5 flex-1 min-w-[200px]">
                <Button
                  variant="secondary"
                  size="sm"
                  disabled={!canMention}
                  onClick={() => setMentionPickerOpen((v) => !v)}
                >
                  <AtSign className="h-3.5 w-3.5" />
                  {t('inbox.composer.mentionButton')}
                </Button>

                <div className="flex items-center gap-1 flex-1 max-w-[260px]">
                  <Input
                    value={linkInput}
                    onChange={(e) => {
                      setLinkInput(e.target.value);
                      setLinkError(null);
                    }}
                    placeholder={t('inbox.composer.addLinkPlaceholder')}
                    className="h-8 text-[12px]"
                  />
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={!linkInput.trim()}
                    onClick={handleAddLink}
                  >
                    <Link2 className="h-3.5 w-3.5" />
                  </Button>
                </div>
              </div>

              <Button
                variant="primary"
                size="sm"
                disabled={!composerDraft.content.trim()}
                loading={sendMessageMutation.isPending}
                onClick={handleSendComposer}
              >
                <Send className="h-3.5 w-3.5" />
                {sendMessageMutation.isPending
                  ? t('inbox.composer.sending')
                  : t('inbox.composer.sendButton')}
              </Button>
            </div>
          </>
        )}
      </div>

      {/* Approve Review Dialog */}
      <Dialog
        open={Boolean(approveItem)}
        onOpenChange={(open) => !open && setApproveItem(null)}
        title={t('inbox.reviewDialog.approveTitle')}
      >
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (approveItem) {
              approveItemMutation.mutate({
                itemId: approveItem.id,
                comment: approveComment.trim() || undefined,
              });
            }
          }}
          className="space-y-4"
        >
          <Field
            label={t('inbox.reviewDialog.approveCommentLabel')}
            htmlFor="approve-comment"
            optionalLabel={t('common.optional')}
          >
            <Textarea
              id="approve-comment"
              value={approveComment}
              onChange={(e) => setApproveComment(e.target.value)}
              placeholder={t('inbox.reviewDialog.approveCommentPlaceholder')}
            />
          </Field>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setApproveItem(null)}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" variant="primary" loading={approveItemMutation.isPending}>
              {t('inbox.pendingStrip.approveButton')}
            </Button>
          </div>
        </form>
      </Dialog>

      {/* Reject Review Dialog (mandatory reason) */}
      <Dialog
        open={Boolean(rejectItem)}
        onOpenChange={(open) => !open && setRejectItem(null)}
        title={t('inbox.reviewDialog.rejectTitle')}
      >
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (rejectItem && rejectReason.trim()) {
              rejectItemMutation.mutate({
                itemId: rejectItem.id,
                reason: rejectReason.trim(),
              });
            }
          }}
          className="space-y-4"
        >
          <Field
            label={t('inbox.reviewDialog.rejectReasonLabel')}
            htmlFor="reject-reason"
            required
          >
            <Textarea
              id="reject-reason"
              value={rejectReason}
              onChange={(e) => setRejectReason(e.target.value)}
              placeholder={t('inbox.reviewDialog.rejectReasonPlaceholder')}
              required
            />
          </Field>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setRejectItem(null)}>
              {t('common.cancel')}
            </Button>
            <Button
              type="submit"
              variant="danger"
              disabled={!rejectReason.trim()}
              loading={rejectItemMutation.isPending}
            >
              {t('inbox.pendingStrip.rejectButton')}
            </Button>
          </div>
        </form>
      </Dialog>

      {/* Decline Handover Dialog */}
      <Dialog
        open={Boolean(rejectHandoverItem)}
        onOpenChange={(open) => !open && setRejectHandoverItem(null)}
        title={t('inbox.handoverDialog.rejectTitle')}
      >
        <form
          onSubmit={(e) => {
            e.preventDefault();
            if (rejectHandoverItem) {
              rejectHandoverMutation.mutate({
                itemId: rejectHandoverItem.id,
                reason: rejectHandoverReason.trim() || undefined,
              });
            }
          }}
          className="space-y-4"
        >
          <Field
            label={t('inbox.handoverDialog.rejectReasonLabel')}
            htmlFor="reject-handover-reason"
            optionalLabel={t('common.optional')}
          >
            <Textarea
              id="reject-handover-reason"
              value={rejectHandoverReason}
              onChange={(e) => setRejectHandoverReason(e.target.value)}
              placeholder={t('inbox.handoverDialog.rejectReasonPlaceholder')}
            />
          </Field>
          <div className="flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setRejectHandoverItem(null)}>
              {t('common.cancel')}
            </Button>
            <Button
              type="submit"
              variant="secondary"
              loading={rejectHandoverMutation.isPending}
            >
              {t('inbox.pendingStrip.rejectHandoverButton')}
            </Button>
          </div>
        </form>
      </Dialog>
    </div>
  );
}
