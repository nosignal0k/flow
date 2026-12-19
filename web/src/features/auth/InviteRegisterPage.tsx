import { type FormEvent, useState } from 'react';
import * as Tabs from '@radix-ui/react-tabs';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Loader2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { Link, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { buildOAuthStartUrl } from '@/api/client';
import { api } from '@/api/endpoints';
import { formatApiError, formatOAuthQueryError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import { Alert } from '@/components/ui/Alert';
import { Button } from '@/components/ui/Button';
import { Field, Input } from '@/components/ui/Input';
import { AuthSplitLayout } from '@/features/auth/AuthSplitLayout';
import { ProviderIcon } from '@/features/auth/ProviderIcon';
import { formatDateTime } from '@/lib/format';
import { usePreferencesStore } from '@/stores/usePreferencesStore';

export function InviteRegisterPage() {
  const { t } = useTranslation();
  const { token = '' } = useParams<{ token: string }>();
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const locale = usePreferencesStore((s) => s.locale);
  const hydrateFromAccount = usePreferencesStore((s) => s.hydrateFromAccount);

  const [username, setUsername] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [formError, setFormError] = useState<string | null>(null);

  const [ssoUsername, setSsoUsername] = useState('');
  const [ssoDisplayName, setSsoDisplayName] = useState('');

  const oauthErrorParam = searchParams.get('error');

  const validateQuery = useQuery({
    queryKey: queryKeys.inviteValidation(token),
    queryFn: () => api.validateInvite(token),
    enabled: Boolean(token),
    retry: false,
  });

  const registerMutation = useMutation({
    mutationFn: api.registerByInvite,
    onSuccess: async (res) => {
      hydrateFromAccount(res.account);
      await queryClient.invalidateQueries({ queryKey: queryKeys.me });
      navigate('/inbox', { replace: true });
    },
    onError: (err) => {
      setFormError(formatApiError(err, t));
    },
  });

  function handleLocalSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError(null);
    if (password.length < 8) {
      setFormError(t('auth.passwordTooShort'));
      return;
    }
    if (password !== confirmPassword) {
      setFormError(t('auth.passwordMismatch'));
      return;
    }

    registerMutation.mutate({
      token,
      username: username.trim(),
      display_name: displayName.trim(),
      email: email.trim() || undefined,
      password,
      locale,
    });
  }

  if (validateQuery.isLoading) {
    return (
      <AuthSplitLayout statusLabel={t('app.instanceReady')}>
        <div className="flex items-center gap-2.5 text-[14px] text-[var(--ink-secondary)]">
          <Loader2 className="h-4 w-4 animate-spin" />
          <span>{t('invite.validating')}</span>
        </div>
      </AuthSplitLayout>
    );
  }

  if (validateQuery.isError || !validateQuery.data) {
    return (
      <AuthSplitLayout statusLabel={t('app.instanceReady')}>
        <div className="space-y-5">
          <div className="space-y-1.5">
            <h1 className="text-[22px] font-semibold text-[var(--ink-primary)]">
              {t('invite.invalidTitle')}
            </h1>
          </div>

          <Alert tone="error">{formatApiError(validateQuery.error, t)}</Alert>

          <Link
            to="/login"
            className="inline-flex h-9 items-center justify-center rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] px-4 text-[13.5px] font-medium text-[var(--ink-primary)] hover:bg-[var(--surface-hover)]"
          >
            {t('invite.backToLogin')}
          </Link>
        </div>
      </AuthSplitLayout>
    );
  }

  const invite = validateQuery.data;
  const hasSso = invite.oauth_providers.length > 0;

  return (
    <AuthSplitLayout statusLabel={t('app.instanceReady')}>
      <div className="space-y-5">
        <div className="space-y-1.5">
          <h1 className="text-[22px] font-semibold text-[var(--ink-primary)]">
            {t('invite.title')}
          </h1>
          <p className="text-[13.5px] text-[var(--ink-secondary)]">{t('invite.subtitle')}</p>
        </div>

        <div className="rounded-[var(--radius-md)] border border-[var(--border-subtle)] bg-[var(--surface-subtle)] px-3.5 py-2.5 text-[12.5px] space-y-1">
          {invite.note && (
            <div className="flex items-baseline justify-between gap-3">
              <span className="text-[var(--ink-muted)]">{t('invite.noteLabel')}</span>
              <span className="font-medium text-[var(--ink-primary)]">{invite.note}</span>
            </div>
          )}
          <div className="flex items-baseline justify-between gap-3">
            <span className="text-[var(--ink-muted)]">{t('invite.expiresLabel')}</span>
            <span className="tabular-nums text-[var(--ink-secondary)]">
              {formatDateTime(invite.expires_at, locale)}
            </span>
          </div>
        </div>

        {oauthErrorParam && (
          <Alert tone="error">{formatOAuthQueryError(oauthErrorParam, t)}</Alert>
        )}

        <Tabs.Root defaultValue="local" className="space-y-4">
          {hasSso && (
            <Tabs.List className="grid grid-cols-2 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-subtle)] p-1">
              <Tabs.Trigger
                value="local"
                className="rounded-[var(--radius-sm)] px-3 py-1.5 text-[13px] font-medium text-[var(--ink-secondary)] data-[state=active]:bg-[var(--surface-primary)] data-[state=active]:text-[var(--ink-primary)]"
              >
                {t('invite.registerTabLocal')}
              </Tabs.Trigger>
              <Tabs.Trigger
                value="sso"
                className="rounded-[var(--radius-sm)] px-3 py-1.5 text-[13px] font-medium text-[var(--ink-secondary)] data-[state=active]:bg-[var(--surface-primary)] data-[state=active]:text-[var(--ink-primary)]"
              >
                {t('invite.registerTabSso')}
              </Tabs.Trigger>
            </Tabs.List>
          )}

          <Tabs.Content value="local" className="focus:outline-none">
            <form onSubmit={handleLocalSubmit} className="space-y-3.5">
              {formError && <Alert tone="error">{formError}</Alert>}

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <Field label={t('auth.username')} htmlFor="invite-username" required>
                  <Input
                    id="invite-username"
                    value={username}
                    onChange={(e) => setUsername(e.target.value)}
                    placeholder={t('auth.usernamePlaceholder')}
                    autoComplete="username"
                    required
                  />
                </Field>
                <Field label={t('auth.displayName')} htmlFor="invite-display-name" required>
                  <Input
                    id="invite-display-name"
                    value={displayName}
                    onChange={(e) => setDisplayName(e.target.value)}
                    placeholder={t('auth.displayNamePlaceholder')}
                    autoComplete="name"
                    required
                  />
                </Field>
              </div>

              <Field
                label={t('auth.email')}
                htmlFor="invite-email"
                optionalLabel={t('common.optional')}
              >
                <Input
                  id="invite-email"
                  type="email"
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder={t('auth.emailPlaceholder')}
                  autoComplete="email"
                />
              </Field>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <Field label={t('auth.password')} htmlFor="invite-password" required>
                  <Input
                    id="invite-password"
                    type="password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder={t('auth.passwordPlaceholder')}
                    autoComplete="new-password"
                    minLength={8}
                    required
                  />
                </Field>
                <Field label={t('auth.confirmPassword')} htmlFor="invite-confirm" required>
                  <Input
                    id="invite-confirm"
                    type="password"
                    value={confirmPassword}
                    onChange={(e) => setConfirmPassword(e.target.value)}
                    placeholder={t('auth.confirmPasswordPlaceholder')}
                    autoComplete="new-password"
                    minLength={8}
                    required
                  />
                </Field>
              </div>

              <Button
                type="submit"
                variant="primary"
                size="lg"
                loading={registerMutation.isPending}
                className="w-full"
              >
                {registerMutation.isPending ? t('invite.registering') : t('invite.registerButton')}
              </Button>
            </form>
          </Tabs.Content>

          {hasSso && (
            <Tabs.Content value="sso" className="space-y-4 focus:outline-none">
              <p className="text-[13px] text-[var(--ink-secondary)]">{t('invite.ssoHint')}</p>

              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <Field
                  label={t('auth.username')}
                  htmlFor="invite-sso-username"
                  optionalLabel={t('common.optional')}
                >
                  <Input
                    id="invite-sso-username"
                    value={ssoUsername}
                    onChange={(e) => setSsoUsername(e.target.value)}
                    placeholder={t('auth.usernamePlaceholder')}
                  />
                </Field>
                <Field
                  label={t('auth.displayName')}
                  htmlFor="invite-sso-display-name"
                  optionalLabel={t('common.optional')}
                >
                  <Input
                    id="invite-sso-display-name"
                    value={ssoDisplayName}
                    onChange={(e) => setSsoDisplayName(e.target.value)}
                    placeholder={t('auth.displayNamePlaceholder')}
                  />
                </Field>
              </div>

              <div className="grid grid-cols-1 gap-2">
                {invite.oauth_providers.map((provider) => (
                  <a
                    key={provider.id}
                    href={buildOAuthStartUrl(provider.id, {
                      mode: 'invite',
                      invite_token: token,
                      username: ssoUsername.trim() || undefined,
                      display_name: ssoDisplayName.trim() || undefined,
                      redirect_to: '/inbox',
                    })}
                    className="inline-flex h-10 w-full items-center justify-center gap-2.5 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] px-4 text-[13.5px] font-medium text-[var(--ink-primary)] transition-colors hover:bg-[var(--surface-hover)]"
                  >
                    <ProviderIcon provider={provider.id} />
                    <span>
                      {t('invite.registerWithProvider', { provider: provider.display_name })}
                    </span>
                  </a>
                ))}
              </div>
            </Tabs.Content>
          )}
        </Tabs.Root>
      </div>
    </AuthSplitLayout>
  );
}
