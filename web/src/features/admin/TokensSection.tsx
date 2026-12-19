import { type FormEvent, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { KeyRound, Plus, Trash2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { APITokenDTO, AuthMeResponse, CreateAPITokenResponse } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { CopyField } from '@/components/ui/CopyField';
import { ConfirmDialog, Dialog } from '@/components/ui/Dialog';
import { Field, Input, Select } from '@/components/ui/Input';
import { formatDateTime } from '@/lib/format';
import { usePreferencesStore } from '@/stores/usePreferencesStore';

interface TokensSectionProps {
  me: AuthMeResponse;
}

export function TokensSection({ me }: TokensSectionProps) {
  const { t } = useTranslation();
  const locale = usePreferencesStore((s) => s.locale);
  const queryClient = useQueryClient();
  const [searchParams, setSearchParams] = useSearchParams();

  const initialOwner = searchParams.get('agent') || 'me';
  const [ownerKey, setOwnerKey] = useState(initialOwner);
  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState('');
  const [expiresDays, setExpiresDays] = useState('');
  const [formError, setFormError] = useState<string | null>(null);
  const [createdToken, setCreatedToken] = useState<CreateAPITokenResponse | null>(null);
  const [revokeTarget, setRevokeTarget] = useState<APITokenDTO | null>(null);

  const agentsQuery = useQuery({
    queryKey: queryKeys.agents(true),
    queryFn: () => api.listAgents(true),
  });

  const agents = agentsQuery.data?.agents ?? [];
  const validOwnerKey =
    ownerKey === 'me' || agents.some((a) => a.id === ownerKey) ? ownerKey : 'me';

  const tokensQuery = useQuery({
    queryKey:
      validOwnerKey === 'me' ? queryKeys.myTokens : queryKeys.agentTokens(validOwnerKey),
    queryFn: () =>
      validOwnerKey === 'me' ? api.listMyTokens() : api.listAgentTokens(validOwnerKey),
  });

  const createMutation = useMutation({
    mutationFn: (payload: { name: string; expires_in_days?: number }) =>
      validOwnerKey === 'me'
        ? api.createMyToken(payload)
        : api.createAgentToken(validOwnerKey, payload),
    onSuccess: async (res) => {
      setCreateOpen(false);
      setName('');
      setExpiresDays('');
      setFormError(null);
      setCreatedToken(res);
      await queryClient.invalidateQueries({
        queryKey:
          validOwnerKey === 'me' ? queryKeys.myTokens : queryKeys.agentTokens(validOwnerKey),
      });
    },
    onError: (err) => setFormError(formatApiError(err, t)),
  });

  const revokeMutation = useMutation({
    mutationFn: (tokenId: string) =>
      validOwnerKey === 'me'
        ? api.revokeMyToken(tokenId)
        : api.revokeAgentToken(validOwnerKey, tokenId),
    onSuccess: async () => {
      setRevokeTarget(null);
      await queryClient.invalidateQueries({
        queryKey:
          validOwnerKey === 'me' ? queryKeys.myTokens : queryKeys.agentTokens(validOwnerKey),
      });
    },
  });

  function handleOwnerChange(next: string) {
    setOwnerKey(next);
    const params = new URLSearchParams(searchParams);
    params.set('tab', 'tokens');
    if (next === 'me') {
      params.delete('agent');
    } else {
      params.set('agent', next);
    }
    setSearchParams(params, { replace: true });
  }

  function handleCreateSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError(null);
    const daysNum = expiresDays ? Number.parseInt(expiresDays, 10) : undefined;
    createMutation.mutate({
      name: name.trim(),
      expires_in_days: daysNum && Number.isFinite(daysNum) ? daysNum : undefined,
    });
  }

  const tokens = tokensQuery.data?.tokens ?? [];

  function tokenStatus(tok: APITokenDTO): 'revoked' | 'expired' | 'active' {
    if (tok.revoked_at) return 'revoked';
    if (tok.expires_at && new Date(tok.expires_at).getTime() <= Date.now()) return 'expired';
    return 'active';
  }

  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="space-y-1">
          <h2 className="text-[16px] font-semibold text-[var(--ink-primary)]">
            {t('settings.tokens.title')}
          </h2>
          <p className="text-[13px] text-[var(--ink-secondary)]">
            {t('settings.tokens.subtitle')}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Select
            aria-label={t('settings.tokens.ownerSelector')}
            value={validOwnerKey}
            onChange={(e) => handleOwnerChange(e.target.value)}
            className="h-8 w-[220px] text-[12.5px]"
          >
            <option value="me">
              {t('settings.tokens.personalAccount', { name: me.account.display_name })}
            </option>
            {agents.map((agent) => (
              <option key={agent.id} value={agent.id}>
                {t('settings.tokens.agentAccount', { name: agent.display_name })}
              </option>
            ))}
          </Select>

          <Button
            variant="primary"
            size="sm"
            onClick={() => {
              setName('');
              setExpiresDays('');
              setFormError(null);
              setCreateOpen(true);
            }}
          >
            <Plus className="h-3.5 w-3.5" />
            {t('settings.tokens.createButton')}
          </Button>
        </div>
      </div>

      {tokensQuery.isError && <Alert tone="error">{formatApiError(tokensQuery.error, t)}</Alert>}
      {revokeMutation.isError && (
        <Alert tone="error">{formatApiError(revokeMutation.error, t)}</Alert>
      )}

      <div className="overflow-x-auto rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)]">
        <table className="w-full border-collapse text-left text-[13px]">
          <thead>
            <tr className="border-b border-[var(--border-subtle)] bg-[var(--surface-subtle)] text-[12px] font-medium text-[var(--ink-secondary)]">
              <th className="px-4 py-2.5">{t('settings.tokens.nameLabel')}</th>
              <th className="px-4 py-2.5">{t('settings.tokens.prefixLabel')}</th>
              <th className="px-4 py-2.5">{t('common.status')}</th>
              <th className="px-4 py-2.5">{t('common.lastUsed')}</th>
              <th className="px-4 py-2.5">{t('common.expiresAt')}</th>
              <th className="px-4 py-2.5 text-right">{t('common.actions')}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-subtle)]">
            {tokensQuery.isLoading ? (
              <tr>
                <td colSpan={6} className="px-4 py-8 text-center text-[var(--ink-muted)]">
                  {t('app.loading')}
                </td>
              </tr>
            ) : tokens.length === 0 ? (
              <tr>
                <td colSpan={6} className="px-4 py-10 text-center text-[var(--ink-muted)]">
                  <div className="flex flex-col items-center gap-2">
                    <KeyRound className="h-5 w-5 opacity-60" aria-hidden="true" />
                    <span>{t('settings.tokens.empty')}</span>
                  </div>
                </td>
              </tr>
            ) : (
              tokens.map((tok) => {
                const st = tokenStatus(tok);
                return (
                  <tr key={tok.id} className="hover:bg-[var(--surface-canvas)]/70">
                    <td className="px-4 py-3 font-medium text-[var(--ink-primary)]">{tok.name}</td>
                    <td className="px-4 py-3 font-mono-code text-[12px] text-[var(--ink-secondary)]">
                      {tok.token_prefix}…
                    </td>
                    <td className="px-4 py-3">
                      <Badge
                        tone={
                          st === 'active' ? 'success' : st === 'revoked' ? 'danger' : 'neutral'
                        }
                      >
                        {t(`common.${st}`)}
                      </Badge>
                    </td>
                    <td className="px-4 py-3 tabular-nums text-[var(--ink-secondary)] whitespace-nowrap">
                      {tok.last_used_at ? formatDateTime(tok.last_used_at, locale) : '—'}
                    </td>
                    <td className="px-4 py-3 tabular-nums text-[var(--ink-secondary)] whitespace-nowrap">
                      {tok.expires_at ? formatDateTime(tok.expires_at, locale) : t('common.never')}
                    </td>
                    <td className="px-4 py-3 text-right">
                      {st === 'active' ? (
                        <Button
                          variant="danger-subtle"
                          size="sm"
                          onClick={() => setRevokeTarget(tok)}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                          {t('common.revoke')}
                        </Button>
                      ) : (
                        <span className="text-[12px] text-[var(--ink-muted)]">—</span>
                      )}
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      {/* Create Token Dialog */}
      <Dialog
        open={createOpen}
        onOpenChange={setCreateOpen}
        title={t('settings.tokens.createButton')}
      >
        <form onSubmit={handleCreateSubmit} className="space-y-4">
          {formError && <Alert tone="error">{formError}</Alert>}
          <Field label={t('settings.tokens.nameLabel')} htmlFor="token-name" required>
            <Input
              id="token-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={t('settings.tokens.namePlaceholder')}
              autoFocus
              required
            />
          </Field>
          <Field label={t('settings.tokens.expiresDaysLabel')} htmlFor="token-expires">
            <Select
              id="token-expires"
              value={expiresDays}
              onChange={(e) => setExpiresDays(e.target.value)}
            >
              <option value="">{t('settings.tokens.expiresNever')}</option>
              <option value="30">{t('settings.tokens.expires30')}</option>
              <option value="90">{t('settings.tokens.expires90')}</option>
              <option value="365">{t('settings.tokens.expires365')}</option>
            </Select>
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

      {/* One-time Bearer Token Copy Dialog */}
      <Dialog
        open={Boolean(createdToken)}
        onOpenChange={(open) => {
          if (!open) setCreatedToken(null);
        }}
        title={t('settings.tokens.createdDialogTitle')}
        description={t('settings.tokens.createdDialogDesc')}
      >
        {createdToken && (
          <div className="space-y-4">
            <CopyField value={createdToken.token} />
            <div className="flex justify-end">
              <Button variant="primary" onClick={() => setCreatedToken(null)}>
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
        description={
          revokeTarget ? t('settings.tokens.revokeConfirm', { name: revokeTarget.name }) : ''
        }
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
