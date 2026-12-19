import { useState } from 'react';
import {
  ArrowRightLeft,
  Bot,
  CheckCircle2,
  Cpu,
  ExternalLink,
  RotateCcw,
  Send,
  User,
  XCircle,
} from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { SessionMessageDTO } from '@/api/types';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { ConfirmDialog } from '@/components/ui/Dialog';
import { SafeMarkdown, sanitizeLinkHref } from '@/components/ui/SafeMarkdown';
import { formatSystemEvent } from '@/i18n/systemEvents';
import { cn } from '@/lib/cn';
import { formatDateTime } from '@/lib/format';

interface SessionMessageCardProps {
  msg: SessionMessageDTO;
  currentAccountId: string;
  locale: string;
  onRecall?: (messageId: string) => void;
  recalling?: boolean;
}

export function SessionMessageCard({
  msg,
  currentAccountId,
  locale,
  onRecall,
  recalling = false,
}: SessionMessageCardProps) {
  const { t } = useTranslation();
  const [confirmRecall, setConfirmRecall] = useState(false);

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

  const isSystemOrOffboarding =
    (msg.kind === 'system_event' || msg.kind === 'offboarding_notice') && Boolean(msg.event_type);

  const canRecall =
    Boolean(onRecall) &&
    msg.sender_id === currentAccountId &&
    Boolean(msg.recallable_by_sender) &&
    !msg.recalled_at;

  const mentionTargets = msg.mentions
    .map((m) => (m.name_snapshot ? `@${m.name_snapshot}` : ''))
    .filter(Boolean)
    .join(', ');

  const safeLinks = (msg.links ?? [])
    .map((raw) => ({ raw, href: sanitizeLinkHref(raw) }))
    .filter((entry): entry is { raw: string; href: string } => entry.href !== null);

  const toneBorder =
    msg.kind === 'review_request'
      ? 'border-[var(--status-warning-border)] bg-[var(--status-warning-subtle)]/35'
      : msg.kind === 'review_reject'
        ? 'border-[var(--status-danger-border)] bg-[var(--status-danger-subtle)]/35'
        : msg.kind === 'handover_request'
          ? 'border-[var(--accent-brand-border)] bg-[var(--accent-brand-subtle)]/35'
          : msg.kind === 'system_event' || msg.kind === 'offboarding_notice'
            ? 'border-[var(--border-subtle)] bg-[var(--surface-canvas)]/70'
            : 'border-[var(--border-default)] bg-[var(--surface-primary)]';

  return (
    <>
      <li
        data-message-id={msg.id}
        data-message-kind={msg.kind}
        className={cn('rounded-[var(--radius-md)] border px-3.5 py-2.5 space-y-2', toneBorder)}
      >
        {/* Frozen Historical Sender Snapshot Header */}
        <div className="flex flex-wrap items-center justify-between gap-2 text-[12px]">
          <div className="flex flex-wrap items-center gap-1.5 min-w-0">
            <KindIcon className="h-3.5 w-3.5 text-[var(--ink-muted)] shrink-0" aria-hidden="true" />
            <span className="font-medium text-[var(--ink-primary)] truncate">
              {msg.sender_name_snapshot}
            </span>
            <Badge tone={msg.sender_kind_snapshot === 'agent' ? 'brand' : 'neutral'}>
              {t(`common.${msg.sender_kind_snapshot}`)}
            </Badge>
            <span className="text-[11.5px] text-[var(--ink-muted)]">{roleText}</span>

            {msg.kind === 'question' && !msg.recalled_at && (
              <Badge tone="brand">
                {msg.reply_mode === 'any'
                  ? t('inbox.message.modeAny')
                  : t('inbox.message.modeAll')}
              </Badge>
            )}
            {msg.kind === 'question' && msg.resolved_by_name && !msg.recalled_at && (
              <Badge tone="success">
                {t('inbox.message.resolvedBy', { name: msg.resolved_by_name })}
              </Badge>
            )}
            {msg.kind === 'archived_late_reply' && msg.resolved_by_name && !msg.recalled_at && (
              <Badge tone="neutral">
                {t('inbox.message.archivedLateReply', { name: msg.resolved_by_name })}
              </Badge>
            )}
          </div>

          <div className="flex items-center gap-2 shrink-0">
            <time className="tabular-nums text-[11.5px] text-[var(--ink-muted)]">
              {formatDateTime(msg.created_at, locale)}
            </time>
            {canRecall && (
              <Button
                variant="ghost"
                size="sm"
                onClick={() => setConfirmRecall(true)}
                className="h-6 px-1.5 text-[11.5px] text-[var(--ink-muted)] hover:text-[var(--status-danger)]"
              >
                <RotateCcw className="h-3 w-3" />
                {t('inbox.message.recallButton')}
              </Button>
            )}
          </div>
        </div>

        {/* Message Body */}
        {msg.recalled_at ? (
          <p className="text-[13px] italic text-[var(--ink-muted)]">
            {t('tasks.detail.messageRecalled')}
          </p>
        ) : isSystemOrOffboarding ? (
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
          <div className="space-y-2">
            {/* Special Kind Banners */}
            {msg.kind === 'review_request' && (
              <p className="inline-flex items-center gap-1.5 text-[12.5px] font-medium text-[var(--status-warning)]">
                <CheckCircle2 className="h-3.5 w-3.5 shrink-0" />
                {t('inbox.message.reviewRequestHeading')}
              </p>
            )}
            {msg.kind === 'review_reject' && (
              <p className="inline-flex items-center gap-1.5 text-[12.5px] font-medium text-[var(--status-danger)]">
                <XCircle className="h-3.5 w-3.5 shrink-0" />
                {t('inbox.message.reviewRejectHeading')}
              </p>
            )}
            {msg.kind === 'handover_request' && (
              <p className="inline-flex items-center gap-1.5 text-[12.5px] font-medium text-[var(--accent-brand-ink)]">
                <ArrowRightLeft className="h-3.5 w-3.5 shrink-0" />
                {t('inbox.message.handoverRequestHeading')}
              </p>
            )}

            {/* Mention Pills */}
            {msg.mentions.length > 0 && (
              <div className="flex flex-wrap items-center gap-1">
                {msg.mentions.map((m) => (
                  <span
                    key={m.account_id}
                    className="inline-flex items-center rounded-[var(--radius-sm)] bg-[var(--accent-brand-subtle)] px-1.5 py-0.5 text-[11.5px] font-medium text-[var(--accent-brand-ink)]"
                  >
                    @{m.name_snapshot}
                  </span>
                ))}
              </div>
            )}

            {msg.content.trim() && <SafeMarkdown content={msg.content} className="text-[13.5px]" />}

            {/* Validated External Links */}
            {safeLinks.length > 0 && (
              <ul className="flex flex-wrap gap-2 pt-0.5">
                {safeLinks.map((link, idx) => (
                  <li key={`${link.href}-${idx}`}>
                    <a
                      href={link.href}
                      target={link.href.startsWith('mailto:') ? undefined : '_blank'}
                      rel={link.href.startsWith('mailto:') ? undefined : 'noopener noreferrer'}
                      className="inline-flex items-center gap-1 rounded-[var(--radius-sm)] border border-[var(--border-default)] bg-[var(--surface-subtle)] px-2 py-0.5 text-[12px] text-[var(--accent-brand-ink)] hover:bg-[var(--surface-hover)] break-all"
                    >
                      <ExternalLink className="h-3 w-3 shrink-0" />
                      <span className="max-w-[260px] truncate">{link.raw}</span>
                    </a>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </li>

      <ConfirmDialog
        open={confirmRecall}
        onOpenChange={setConfirmRecall}
        title={t('inbox.message.recallButton')}
        description={t('inbox.message.recallConfirm')}
        confirmLabel={t('inbox.message.recallButton')}
        cancelLabel={t('common.cancel')}
        destructive
        loading={recalling}
        onConfirm={() => {
          onRecall?.(msg.id);
          setConfirmRecall(false);
        }}
      />
    </>
  );
}

export function ComposerSendIcon() {
  return <Send className="h-3.5 w-3.5" aria-hidden="true" />;
}
