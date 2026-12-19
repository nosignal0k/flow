import { type FormEvent, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link2, Plus, Trash2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { CreateInviteResponse, InviteLinkDTO } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge, type BadgeTone } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { CopyField } from '@/components/ui/CopyField';
import { ConfirmDialog, Dialog } from '@/components/ui/Dialog';
import { Field, Input } from '@/components/ui/Input';
import { formatDateTime } from '@/lib/format';
import { usePreferencesStore } from '@/stores/usePreferencesStore';

function inviteTone(status: InviteLinkDTO['status']): BadgeTone {
  switch (status) {
    case 'active':
      return 'success';
    case 'used':
      return 'brand';
    case 'revoked':
      return 'danger';
    default:
      return 'neutral';
  }
}

function buildAbsoluteInviteUrl(res: CreateInviteResponse): string {
  if (/^https?:\/\//i.test(res.invite_url)) {
    return res.invite_url;
  }
  const path = res.invite_url.startsWith('/') ? res.invite_url : `/invite/${res.token}`;
  return `${window.location.origin}${path}`;
}

export function InvitesSection() {
  const { t } = useTranslation();
  const locale = usePreferencesStore((s) => s.locale);
  const queryClient = useQueryClient();

  const [createOpen, setCreateOpen] = useState(false);
  const [note, setNote] = useState('');
  const [expiresInHours, setExpiresInHours] = useState('72');
  const [formError, setFormError] = useState<string | null>(null);
  const [createdInvite, setCreatedInvite] = useState<CreateInviteResponse | null>(null);
  const [revokeTarget, setRevokeTarget] = useState<InviteLinkDTO | null>(null);

  const invitesQuery = useQuery({
    queryKey: queryKeys.invites,
    queryFn: () => api.listInvites(),
  });

  const createMutation = useMutation({
    mutationFn: api.createInvite,
    onSuccess: async (res) => {
      setCreateOpen(false);
      setNote('');
      setExpiresInHours('72');
      setFormError(null);
      setCreatedInvite(res);
      await queryClient.invalidateQueries({ queryKey: queryKeys.invites });
    },
    onError: (err) => {
      setFormError(formatApiError(err, t));
    },
  });

  const revokeMutation = useMutation({
    mutationFn: api.revokeInvite,
    onSuccess: async () => {
      setRevokeTarget(null);
      await queryClient.invalidateQueries({ queryKey: queryKeys.invites });
    },
  });

  function handleCreate(e: FormEvent) {
    e.preventDefault();
    setFormError(null);
    const parsedHours = Number.parseInt(expiresInHours, 10);
    createMutation.mutate({
      note: note.trim() || undefined,
      expires_in_hours: Number.isFinite(parsedHours) && parsedHours > 0 ? parsedHours : 72,
    });
  }

  const invites = invitesQuery.data?.invites ?? [];

  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h2 className="text-[16px] font-semibold text-[var(--ink-primary)]">
            {t('admin.invites.title')}
          </h2>
          <p className="text-[13px] text-[var(--ink-secondary)]">{t('admin.invites.subtitle')}</p>
        </div>
        <Button variant="primary" size="sm" onClick={() => setCreateOpen(true)}>
          <Plus className="h-3.5 w-3.5" />
          {t('admin.invites.createButton')}
        </Button>
      </div>

      {invitesQuery.isError && (
        <Alert tone="error">{formatApiError(invitesQuery.error, t)}</Alert>
      )}
      {revokeMutation.isError && (
        <Alert tone="error">{formatApiError(revokeMutation.error, t)}</Alert>
      )}

      <div className="overflow-x-auto rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)]">
        <table className="w-full border-collapse text-left text-[13px]">
          <thead>
            <tr className="border-b border-[var(--border-subtle)] bg-[var(--surface-subtle)] text-[12px] font-medium text-[var(--ink-secondary)]">
              <th className="px-4 py-2.5">{t('admin.invites.noteLabel')}</th>
              <th className="px-4 py-2.5">{t('common.status')}</th>
              <th className="px-4 py-2.5">{t('common.expiresAt')}</th>
              <th className="px-4 py-2.5">{t('common.createdAt')}</th>
              <th className="px-4 py-2.5 text-right">{t('common.actions')}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-subtle)]">
            {invitesQuery.isLoading ? (
              <tr>
                <td colSpan={5} className="px-4 py-8 text-center text-[var(--ink-muted)]">
                  {t('app.loading')}
                </td>
              </tr>
            ) : invites.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-4 py-10 text-center text-[var(--ink-muted)]">
                  <div className="flex flex-col items-center gap-2">
                    <Link2 className="h-5 w-5 opacity-60" aria-hidden="true" />
                    <span>{t('admin.invites.empty')}</span>
                  </div>
                </td>
              </tr>
            ) : (
              invites.map((item) => (
                <tr key={item.id} className="hover:bg-[var(--surface-canvas)]/70">
                  <td className="px-4 py-3">
                    <p className="font-medium text-[var(--ink-primary)]">
                      {item.note || '—'}
                    </p>
                    <p className="text-[12px] text-[var(--ink-muted)]">
                      {item.used_by_name
                        ? t('admin.invites.usedBy', { name: item.used_by_name })
                        : item.created_by_name}
                    </p>
                  </td>
                  <td className="px-4 py-3">
                    <Badge tone={inviteTone(item.status)}>{t(`common.${item.status}`)}</Badge>
                  </td>
                  <td className="px-4 py-3 tabular-nums text-[var(--ink-secondary)] whitespace-nowrap">
                    {formatDateTime(item.expires_at, locale)}
                  </td>
                  <td className="px-4 py-3 tabular-nums text-[var(--ink-secondary)] whitespace-nowrap">
                    {formatDateTime(item.created_at, locale)}
                  </td>
                  <td className="px-4 py-3 text-right">
                    {item.status === 'active' ? (
                      <Button
                        variant="danger-subtle"
                        size="sm"
                        onClick={() => setRevokeTarget(item)}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                        {t('common.revoke')}
                      </Button>
                    ) : (
                      <span className="text-[12px] text-[var(--ink-muted)]">—</span>
                    )}
                  </td>
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>

      {/* Create Invite Dialog */}
      <Dialog
        open={createOpen}
        onOpenChange={(open) => {
          setCreateOpen(open);
          if (!open) setFormError(null);
        }}
        title={t('admin.invites.createButton')}
      >
        <form onSubmit={handleCreate} className="space-y-4">
          {formError && <Alert tone="error">{formError}</Alert>}
          <Field
            label={t('admin.invites.noteLabel')}
            htmlFor="invite-note"
            optionalLabel={t('common.optional')}
          >
            <Input
              id="invite-note"
              value={note}
              onChange={(e) => setNote(e.target.value)}
              placeholder={t('admin.invites.notePlaceholder')}
              autoFocus
            />
          </Field>
          <Field label={t('admin.invites.expiresInHours')} htmlFor="invite-hours" required>
            <Input
              id="invite-hours"
              type="number"
              min={1}
              max={720}
              value={expiresInHours}
              onChange={(e) => setExpiresInHours(e.target.value)}
              required
            />
          </Field>
          <div className="flex justify-end gap-2 pt-2">
            <Button variant="secondary" onClick={() => setCreateOpen(false)}>
              {t('common.cancel')}
            </Button>
            <Button type="submit" variant="primary" loading={createMutation.isPending}>
              {createMutation.isPending ? t('common.creating') : t('common.create')}
            </Button>
          </div>
        </form>
      </Dialog>

      {/* One-time Invite Link Reveal Dialog */}
      <Dialog
        open={Boolean(createdInvite)}
        onOpenChange={(open) => {
          if (!open) setCreatedInvite(null);
        }}
        title={t('admin.invites.createdDialogTitle')}
        description={t('admin.invites.createdDialogDesc')}
      >
        {createdInvite && (
          <div className="space-y-4">
            <CopyField value={buildAbsoluteInviteUrl(createdInvite)} />
            <div className="flex justify-end">
              <Button variant="primary" onClick={() => setCreatedInvite(null)}>
                {t('common.close')}
              </Button>
            </div>
          </div>
        )}
      </Dialog>

      {/* Revoke Confirmation */}
      <ConfirmDialog
        open={Boolean(revokeTarget)}
        onOpenChange={(open) => {
          if (!open) setRevokeTarget(null);
        }}
        title={t('common.revoke')}
        description={t('admin.invites.revokeConfirm')}
        confirmLabel={t('common.revoke')}
        cancelLabel={t('common.cancel')}
        destructive
        loading={revokeMutation.isPending}
        onConfirm={() => {
          if (revokeTarget) {
            revokeMutation.mutate(revokeTarget.id);
          }
        }}
      />
    </section>
  );
}
