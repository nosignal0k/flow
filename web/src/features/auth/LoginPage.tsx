import { type FormEvent, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { buildOAuthStartUrl } from '@/api/client';
import { api } from '@/api/endpoints';
import { formatApiError, formatOAuthQueryError } from '@/api/errors';
import { queryKeys, useSetupStatus } from '@/api/queries';
import type { RestoreSetupResponse } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Button } from '@/components/ui/Button';
import { Field, Input } from '@/components/ui/Input';
import { AuthSplitLayout } from '@/features/auth/AuthSplitLayout';
import { ProviderIcon } from '@/features/auth/ProviderIcon';
import { usePreferencesStore } from '@/stores/usePreferencesStore';

export function LoginPage() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const [searchParams] = useSearchParams();
  const queryClient = useQueryClient();
  const hydrateFromAccount = usePreferencesStore((s) => s.hydrateFromAccount);

  const setupStatus = useSetupStatus();
  const providersQuery = useQuery({
    queryKey: queryKeys.authProviders,
    queryFn: () => api.getAuthProviders(),
    enabled: !setupStatus.data?.oauth_providers,
    staleTime: 60_000,
  });

  const providers = setupStatus.data?.oauth_providers ?? providersQuery.data?.providers ?? [];

  const [identifier, setIdentifier] = useState('');
  const [password, setPassword] = useState('');
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const oauthErrorParam = searchParams.get('error');
  const restoredParam = searchParams.get('restored') === '1';
  const navState = location.state as { from?: string; restored?: RestoreSetupResponse } | null;
  const fromPath = navState?.from || '/inbox';
  const restoredSummary = navState?.restored;

  const loginMutation = useMutation({
    mutationFn: api.login,
    onSuccess: async (res) => {
      hydrateFromAccount(res.account);
      await queryClient.invalidateQueries({ queryKey: queryKeys.me });
      navigate(fromPath, { replace: true });
    },
    onError: (err) => {
      setErrorMsg(formatApiError(err, t));
    },
  });

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setErrorMsg(null);
    loginMutation.mutate({ identifier: identifier.trim(), password });
  }

  return (
    <AuthSplitLayout statusLabel={t('app.instanceReady')}>
      <div className="space-y-6">
        <div className="space-y-1.5">
          <h1 className="text-[22px] font-semibold text-[var(--ink-primary)]">
            {t('auth.signInTitle')}
          </h1>
          <p className="text-[13.5px] text-[var(--ink-secondary)]">{t('auth.signInSubtitle')}</p>
        </div>

        {(restoredParam || restoredSummary) && (
          <Alert tone="success" title={t('setup.restoreSuccessTitle')}>
            <p>{t('setup.restoreSuccessDesc')}</p>
            {restoredSummary && (
              <p className="mt-1 tabular-nums text-[12px] text-[var(--ink-secondary)]">
                {t('admin.backup.counts.accounts')}: {restoredSummary.counts.accounts} /{' '}
                {t('admin.backup.counts.teams')}: {restoredSummary.counts.teams} /{' '}
                {t('admin.backup.counts.projects')}: {restoredSummary.counts.projects} /{' '}
                {t('admin.backup.counts.tasks')}: {restoredSummary.counts.tasks}
              </p>
            )}
          </Alert>
        )}

        {oauthErrorParam && (
          <Alert tone="error" title={t('auth.oauthErrorTitle')}>
            {formatOAuthQueryError(oauthErrorParam, t)}
          </Alert>
        )}

        {errorMsg && <Alert tone="error">{errorMsg}</Alert>}

        <form onSubmit={handleSubmit} className="space-y-4">
          <Field label={t('auth.usernameOrEmail')} htmlFor="login-identifier" required>
            <Input
              id="login-identifier"
              value={identifier}
              onChange={(e) => setIdentifier(e.target.value)}
              placeholder={t('auth.usernameOrEmailPlaceholder')}
              autoComplete="username"
              autoFocus
              required
            />
          </Field>

          <Field label={t('auth.password')} htmlFor="login-password" required>
            <Input
              id="login-password"
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder={t('auth.passwordPlaceholder')}
              autoComplete="current-password"
              required
            />
          </Field>

          <Button
            type="submit"
            variant="primary"
            size="lg"
            loading={loginMutation.isPending}
            className="w-full"
          >
            {loginMutation.isPending ? t('auth.signingIn') : t('auth.signInButton')}
          </Button>
        </form>

        {providers.length > 0 && (
          <div className="space-y-3.5 pt-1">
            <div className="relative flex items-center">
              <div className="flex-1 border-t border-[var(--border-subtle)]" />
              <span className="px-3 text-[12px] text-[var(--ink-muted)]">
                {t('auth.orContinueWith')}
              </span>
              <div className="flex-1 border-t border-[var(--border-subtle)]" />
            </div>

            <div className="grid grid-cols-1 gap-2">
              {providers.map((provider) => (
                <a
                  key={provider.id}
                  href={buildOAuthStartUrl(provider.id, {
                    mode: 'login',
                    redirect_to: fromPath,
                  })}
                  className="inline-flex h-10 w-full items-center justify-center gap-2.5 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] px-4 text-[13.5px] font-medium text-[var(--ink-primary)] transition-colors hover:bg-[var(--surface-hover)] hover:border-[var(--border-strong)]"
                >
                  <ProviderIcon provider={provider.id} />
                  <span>
                    {t('auth.continueWithProvider', { provider: provider.display_name })}
                  </span>
                </a>
              ))}
            </div>

            <p className="text-[12px] leading-5 text-[var(--ink-muted)]">
              {t('auth.ssoInviteNote')}
            </p>
          </div>
        )}
      </div>
    </AuthSplitLayout>
  );
}
