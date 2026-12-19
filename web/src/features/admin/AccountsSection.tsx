import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Bot, Search, ShieldOff, User, UserCheck } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { api } from '@/api/endpoints';
import { formatApiError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { AccountDTO, AccountKind, AccountStatus, AuthMeResponse } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { ConfirmDialog } from '@/components/ui/Dialog';
import { Input, Select } from '@/components/ui/Input';
import { formatDateTime } from '@/lib/format';
import { usePreferencesStore } from '@/stores/usePreferencesStore';

interface AccountsSectionProps {
  me: AuthMeResponse;
}

export function AccountsSection({ me }: AccountsSectionProps) {
  const { t } = useTranslation();
  const locale = usePreferencesStore((s) => s.locale);
  const queryClient = useQueryClient();

  const [kindFilter, setKindFilter] = useState<'all' | AccountKind>('all');
  const [statusFilter, setStatusFilter] = useState<'all' | AccountStatus>('all');
  const [search, setSearch] = useState('');
  const [targetAccount, setTargetAccount] = useState<AccountDTO | null>(null);

  const queryParams = {
    kind: kindFilter === 'all' ? undefined : kindFilter,
    status: statusFilter === 'all' ? undefined : statusFilter,
    q: search.trim() || undefined,
  };

  const accountsQuery = useQuery({
    queryKey: queryKeys.accounts(queryParams),
    queryFn: () => api.listAccounts(queryParams),
  });

  const statusMutation = useMutation({
    mutationFn: ({ id, status }: { id: string; status: AccountStatus }) =>
      api.updateAccountStatus(id, status),
    onSuccess: async () => {
      setTargetAccount(null);
      await queryClient.invalidateQueries({ queryKey: ['accounts'] });
      await queryClient.invalidateQueries({ queryKey: ['agents'] });
    },
  });

  const accounts = accountsQuery.data?.accounts ?? [];

  return (
    <section className="space-y-4">
      <div className="space-y-1">
        <h2 className="text-[16px] font-semibold text-[var(--ink-primary)]">
          {t('admin.accounts.title')}
        </h2>
        <p className="text-[13px] text-[var(--ink-secondary)]">{t('admin.accounts.subtitle')}</p>
      </div>

      {/* Filters */}
      <div className="flex flex-wrap items-center gap-2">
        <div className="relative flex-1 min-w-[200px] max-w-[300px]">
          <Search
            className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-[var(--ink-muted)]"
            aria-hidden="true"
          />
          <Input
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder={t('common.search')}
            className="pl-8 h-8 text-[13px]"
          />
        </div>

        <Select
          aria-label={t('admin.accounts.filterAll')}
          value={kindFilter}
          onChange={(e) => setKindFilter(e.target.value as 'all' | AccountKind)}
          className="h-8 w-[140px] text-[12.5px]"
        >
          <option value="all">{t('admin.accounts.filterAll')}</option>
          <option value="human">{t('admin.accounts.filterHuman')}</option>
          <option value="agent">{t('admin.accounts.filterAgent')}</option>
        </Select>

        <Select
          aria-label={t('common.status')}
          value={statusFilter}
          onChange={(e) => setStatusFilter(e.target.value as 'all' | AccountStatus)}
          className="h-8 w-[130px] text-[12.5px]"
        >
          <option value="all">{t('common.all')}</option>
          <option value="active">{t('common.active')}</option>
          <option value="disabled">{t('common.disabled')}</option>
        </Select>
      </div>

      {accountsQuery.isError && (
        <Alert tone="error">{formatApiError(accountsQuery.error, t)}</Alert>
      )}
      {statusMutation.isError && (
        <Alert tone="error">{formatApiError(statusMutation.error, t)}</Alert>
      )}

      <div className="overflow-x-auto rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)]">
        <table className="w-full border-collapse text-left text-[13px]">
          <thead>
            <tr className="border-b border-[var(--border-subtle)] bg-[var(--surface-subtle)] text-[12px] font-medium text-[var(--ink-secondary)]">
              <th className="px-4 py-2.5">{t('auth.displayName')}</th>
              <th className="px-4 py-2.5">{t('common.role')}</th>
              <th className="px-4 py-2.5">{t('common.status')}</th>
              <th className="px-4 py-2.5">{t('common.createdAt')}</th>
              <th className="px-4 py-2.5 text-right">{t('common.actions')}</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[var(--border-subtle)]">
            {accountsQuery.isLoading ? (
              <tr>
                <td colSpan={5} className="px-4 py-8 text-center text-[var(--ink-muted)]">
                  {t('app.loading')}
                </td>
              </tr>
            ) : accounts.length === 0 ? (
              <tr>
                <td colSpan={5} className="px-4 py-10 text-center text-[var(--ink-muted)]">
                  {t('admin.accounts.empty')}
                </td>
              </tr>
            ) : (
              accounts.map((acc) => {
                const isSelf = acc.id === me.account.id;
                return (
                  <tr key={acc.id} className="hover:bg-[var(--surface-canvas)]/70">
                    <td className="px-4 py-3">
                      <div className="flex items-center gap-2.5">
                        {acc.kind === 'agent' ? (
                          <Bot className="h-4 w-4 shrink-0 text-[var(--accent-brand)]" />
                        ) : (
                          <User className="h-4 w-4 shrink-0 text-[var(--ink-muted)]" />
                        )}
                        <div>
                          <p className="font-medium text-[var(--ink-primary)]">
                            {acc.display_name}
                          </p>
                          <p className="font-mono-code text-[12px] text-[var(--ink-muted)]">
                            @{acc.username}
                            {acc.email ? ` (${acc.email})` : ''}
                          </p>
                        </div>
                      </div>
                    </td>
                    <td className="px-4 py-3">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <Badge tone={acc.kind === 'agent' ? 'brand' : 'neutral'}>
                          {t(`common.${acc.kind}`)}
                        </Badge>
                        {acc.is_global_admin && (
                          <Badge tone="warning">{t('roles.global_admin')}</Badge>
                        )}
                      </div>
                    </td>
                    <td className="px-4 py-3">
                      <Badge tone={acc.status === 'active' ? 'success' : 'danger'}>
                        {t(`common.${acc.status}`)}
                      </Badge>
                    </td>
                    <td className="px-4 py-3 tabular-nums text-[var(--ink-secondary)] whitespace-nowrap">
                      {formatDateTime(acc.created_at, locale)}
                    </td>
                    <td className="px-4 py-3 text-right">
                      {acc.status === 'active' ? (
                        <Button
                          variant="danger-subtle"
                          size="sm"
                          disabled={isSelf}
                          title={isSelf ? t('admin.accounts.selfProtected') : undefined}
                          onClick={() => setTargetAccount(acc)}
                        >
                          <ShieldOff className="h-3.5 w-3.5" />
                          {t('common.disable')}
                        </Button>
                      ) : (
                        <Button
                          variant="secondary"
                          size="sm"
                          onClick={() => setTargetAccount(acc)}
                        >
                          <UserCheck className="h-3.5 w-3.5" />
                          {t('common.enable')}
                        </Button>
                      )}
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>

      <ConfirmDialog
        open={Boolean(targetAccount)}
        onOpenChange={(open) => {
          if (!open) setTargetAccount(null);
        }}
        title={targetAccount?.status === 'active' ? t('common.disable') : t('common.enable')}
        description={
          targetAccount
            ? targetAccount.status === 'active'
              ? t('admin.accounts.disableConfirm', { name: targetAccount.display_name })
              : t('admin.accounts.enableConfirm', { name: targetAccount.display_name })
            : ''
        }
        confirmLabel={
          targetAccount?.status === 'active' ? t('common.disable') : t('common.enable')
        }
        cancelLabel={t('common.cancel')}
        destructive={targetAccount?.status === 'active'}
        loading={statusMutation.isPending}
        onConfirm={() => {
          if (targetAccount) {
            statusMutation.mutate({
              id: targetAccount.id,
              status: targetAccount.status === 'active' ? 'disabled' : 'active',
            });
          }
        }}
      />
    </section>
  );
}
