import { type FormEvent, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Monitor, Moon, Sun, Unlink } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { useSearchParams } from 'react-router-dom';
import { buildOAuthStartUrl } from '@/api/client';
import { api } from '@/api/endpoints';
import { formatApiError, formatOAuthQueryError } from '@/api/errors';
import { queryKeys } from '@/api/queries';
import type { AuthMeResponse, OAuthIdentityDTO } from '@/api/types';
import { Alert } from '@/components/ui/Alert';
import { Badge } from '@/components/ui/Badge';
import { Button } from '@/components/ui/Button';
import { ConfirmDialog } from '@/components/ui/Dialog';
import { Field, Input } from '@/components/ui/Input';
import { ProviderIcon } from '@/features/auth/ProviderIcon';
import type { Locale } from '@/i18n';
import { cn } from '@/lib/cn';
import { formatDateTime } from '@/lib/format';
import { usePreferencesStore } from '@/stores/usePreferencesStore';
import type { ThemeMode } from '@/theme/theme';

interface ProfileSectionProps {
  me: AuthMeResponse;
}

export function ProfileSection({ me }: ProfileSectionProps) {
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [searchParams] = useSearchParams();

  const theme = usePreferencesStore((s) => s.theme);
  const locale = usePreferencesStore((s) => s.locale);
  const setTheme = usePreferencesStore((s) => s.setTheme);
  const setLocale = usePreferencesStore((s) => s.setLocale);

  const [displayName, setDisplayName] = useState(me.account.display_name);
  const [profileSaved, setProfileSaved] = useState(false);
  const [profileError, setProfileError] = useState<string | null>(null);

  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmNewPassword, setConfirmNewPassword] = useState('');
  const [passwordSaved, setPasswordSaved] = useState(false);
  const [passwordError, setPasswordError] = useState<string | null>(null);

  const [unlinkTarget, setUnlinkTarget] = useState<OAuthIdentityDTO | null>(null);
  const [oauthError, setOauthError] = useState<string | null>(null);

  const oauthQueryStatus = searchParams.get('oauth');

  const providersQuery = useQuery({
    queryKey: queryKeys.authProviders,
    queryFn: () => api.getAuthProviders(),
    staleTime: 60_000,
  });

  const updateMeMutation = useMutation({
    mutationFn: api.updateMe,
    onSuccess: (res) => {
      queryClient.setQueryData<AuthMeResponse>(queryKeys.me, (old) =>
        old ? { ...old, account: res.account } : old,
      );
      setProfileError(null);
    },
    onError: (err) => setProfileError(formatApiError(err, t)),
  });

  const changePasswordMutation = useMutation({
    mutationFn: api.changePassword,
    onSuccess: async () => {
      setCurrentPassword('');
      setNewPassword('');
      setConfirmNewPassword('');
      setPasswordError(null);
      setPasswordSaved(true);
      await queryClient.invalidateQueries({ queryKey: queryKeys.me });
    },
    onError: (err) => {
      setPasswordSaved(false);
      setPasswordError(formatApiError(err, t));
    },
  });

  const unlinkMutation = useMutation({
    mutationFn: api.unlinkOAuthIdentity,
    onSuccess: async () => {
      setUnlinkTarget(null);
      setOauthError(null);
      await queryClient.invalidateQueries({ queryKey: queryKeys.me });
    },
    onError: (err) => {
      setUnlinkTarget(null);
      setOauthError(formatApiError(err, t));
    },
  });

  function handleProfileSubmit(e: FormEvent) {
    e.preventDefault();
    setProfileSaved(false);
    setProfileError(null);
    updateMeMutation.mutate(
      { display_name: displayName.trim() },
      {
        onSuccess: () => setProfileSaved(true),
      },
    );
  }

  function handleThemeChange(next: ThemeMode) {
    setTheme(next);
    updateMeMutation.mutate({ theme: next });
  }

  function handleLocaleChange(next: Locale) {
    setLocale(next);
    updateMeMutation.mutate({ locale: next });
  }

  function handlePasswordSubmit(e: FormEvent) {
    e.preventDefault();
    setPasswordSaved(false);
    setPasswordError(null);

    if (newPassword.length < 8) {
      setPasswordError(t('auth.passwordTooShort'));
      return;
    }
    if (newPassword !== confirmNewPassword) {
      setPasswordError(t('auth.passwordMismatch'));
      return;
    }

    changePasswordMutation.mutate({
      current_password: me.account.has_password ? currentPassword : undefined,
      new_password: newPassword,
    });
  }

  const configuredProviders = providersQuery.data?.providers ?? [];
  const linkedProviderIds = new Set(me.oauth_identities.map((id) => id.provider));
  const linkableProviders = configuredProviders.filter((p) => !linkedProviderIds.has(p.id));

  return (
    <div className="space-y-8 max-w-[680px]">
      {oauthQueryStatus === 'bound' && (
        <Alert tone="success">{t('settings.profile.oauthBoundSuccess')}</Alert>
      )}
      {oauthQueryStatus && oauthQueryStatus !== 'bound' && (
        <Alert tone="error">{formatOAuthQueryError(oauthQueryStatus, t)}</Alert>
      )}

      {/* Account Details */}
      <section className="space-y-4">
        <div className="border-b border-[var(--border-subtle)] pb-2">
          <h2 className="text-[15px] font-semibold text-[var(--ink-primary)]">
            {t('settings.profile.sectionAccount')}
          </h2>
        </div>

        <form onSubmit={handleProfileSubmit} className="space-y-4">
          {profileError && <Alert tone="error">{profileError}</Alert>}
          {profileSaved && <Alert tone="success">{t('settings.profile.profileUpdated')}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Field label={t('auth.username')}>
              <Input value={`@${me.account.username}`} disabled className="font-mono-code" />
            </Field>
            <Field label={t('auth.email')}>
              <Input value={me.account.email || '—'} disabled />
            </Field>
          </div>

          <Field label={t('auth.displayName')} htmlFor="profile-display-name" required>
            <Input
              id="profile-display-name"
              value={displayName}
              onChange={(e) => {
                setDisplayName(e.target.value);
                setProfileSaved(false);
              }}
              required
            />
          </Field>

          <div className="flex items-center justify-end">
            <Button
              type="submit"
              variant="primary"
              size="sm"
              loading={updateMeMutation.isPending}
              disabled={!displayName.trim() || displayName.trim() === me.account.display_name}
            >
              {updateMeMutation.isPending ? t('common.saving') : t('common.save')}
            </Button>
          </div>
        </form>
      </section>

      {/* Appearance & Language */}
      <section className="space-y-4">
        <div className="border-b border-[var(--border-subtle)] pb-2">
          <h2 className="text-[15px] font-semibold text-[var(--ink-primary)]">
            {t('settings.profile.sectionPreferences')}
          </h2>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-5">
          <div className="space-y-2">
            <p className="text-[13px] font-medium text-[var(--ink-primary)]">{t('theme.label')}</p>
            <div className="grid grid-cols-3 gap-1.5 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-subtle)] p-1">
              {(['light', 'dark', 'system'] as const).map((mode) => {
                const Icon = mode === 'light' ? Sun : mode === 'dark' ? Moon : Monitor;
                const active = theme === mode;
                return (
                  <button
                    key={mode}
                    type="button"
                    onClick={() => handleThemeChange(mode)}
                    className={cn(
                      'inline-flex items-center justify-center gap-1.5 rounded-[var(--radius-sm)] py-1.5 text-[12.5px] font-medium transition-colors',
                      active
                        ? 'bg-[var(--surface-primary)] text-[var(--ink-primary)] shadow-2xs'
                        : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]',
                    )}
                  >
                    <Icon className="h-3.5 w-3.5" aria-hidden="true" />
                    <span>{t(`theme.${mode}`)}</span>
                  </button>
                );
              })}
            </div>
          </div>

          <div className="space-y-2">
            <p className="text-[13px] font-medium text-[var(--ink-primary)]">
              {t('locale.label')}
            </p>
            <div className="grid grid-cols-2 gap-1.5 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-subtle)] p-1">
              {(['zh-CN', 'en-US'] as const).map((lang) => {
                const active = locale === lang;
                return (
                  <button
                    key={lang}
                    type="button"
                    onClick={() => handleLocaleChange(lang)}
                    className={cn(
                      'rounded-[var(--radius-sm)] py-1.5 text-[12.5px] font-medium transition-colors',
                      active
                        ? 'bg-[var(--surface-primary)] text-[var(--ink-primary)] shadow-2xs'
                        : 'text-[var(--ink-secondary)] hover:text-[var(--ink-primary)]',
                    )}
                  >
                    {t(`locale.${lang}`)}
                  </button>
                );
              })}
            </div>
          </div>
        </div>
      </section>

      {/* Password Change */}
      <section className="space-y-4">
        <div className="border-b border-[var(--border-subtle)] pb-2">
          <h2 className="text-[15px] font-semibold text-[var(--ink-primary)]">
            {t('settings.profile.sectionPassword')}
          </h2>
        </div>

        <form onSubmit={handlePasswordSubmit} className="space-y-3.5">
          {!me.account.has_password && (
            <Alert tone="info">{t('settings.profile.setPasswordHint')}</Alert>
          )}
          {passwordError && <Alert tone="error">{passwordError}</Alert>}
          {passwordSaved && <Alert tone="success">{t('settings.profile.passwordUpdated')}</Alert>}

          {me.account.has_password && (
            <Field label={t('settings.profile.currentPassword')} htmlFor="pw-current" required>
              <Input
                id="pw-current"
                type="password"
                value={currentPassword}
                onChange={(e) => setCurrentPassword(e.target.value)}
                autoComplete="current-password"
                required
              />
            </Field>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <Field label={t('settings.profile.newPassword')} htmlFor="pw-new" required>
              <Input
                id="pw-new"
                type="password"
                value={newPassword}
                onChange={(e) => setNewPassword(e.target.value)}
                placeholder={t('auth.passwordPlaceholder')}
                autoComplete="new-password"
                minLength={8}
                required
              />
            </Field>
            <Field label={t('settings.profile.confirmNewPassword')} htmlFor="pw-confirm" required>
              <Input
                id="pw-confirm"
                type="password"
                value={confirmNewPassword}
                onChange={(e) => setConfirmNewPassword(e.target.value)}
                placeholder={t('auth.confirmPasswordPlaceholder')}
                autoComplete="new-password"
                minLength={8}
                required
              />
            </Field>
          </div>

          <div className="flex items-center justify-end">
            <Button
              type="submit"
              variant="secondary"
              size="sm"
              loading={changePasswordMutation.isPending}
            >
              {t('settings.profile.changePasswordButton')}
            </Button>
          </div>
        </form>
      </section>

      {/* Linked SSO Identities */}
      <section className="space-y-4">
        <div className="border-b border-[var(--border-subtle)] pb-2">
          <h2 className="text-[15px] font-semibold text-[var(--ink-primary)]">
            {t('settings.profile.sectionOAuth')}
          </h2>
        </div>

        {oauthError && <Alert tone="error">{oauthError}</Alert>}

        {me.oauth_identities.length === 0 ? (
          <p className="text-[13px] text-[var(--ink-muted)]">
            {configuredProviders.length === 0
              ? t('settings.profile.noConfiguredProviders')
              : t('settings.profile.noLinkedProviders')}
          </p>
        ) : (
          <div className="divide-y divide-[var(--border-subtle)] rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)]">
            {me.oauth_identities.map((identity) => (
              <div
                key={identity.id}
                className="flex items-center justify-between gap-3 px-4 py-3"
              >
                <div className="flex items-center gap-3 min-w-0">
                  <ProviderIcon provider={identity.provider} />
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="text-[13.5px] font-medium text-[var(--ink-primary)] capitalize">
                        {identity.provider}
                      </span>
                      <Badge tone="success">{t('common.active')}</Badge>
                    </div>
                    <p className="text-[12px] text-[var(--ink-muted)] truncate">
                      {identity.provider_email || formatDateTime(identity.created_at, locale)}
                    </p>
                  </div>
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setUnlinkTarget(identity)}
                  className="text-[var(--status-danger)] hover:bg-[var(--status-danger-subtle)]"
                >
                  <Unlink className="h-3.5 w-3.5" />
                  {t('settings.profile.unlinkProvider')}
                </Button>
              </div>
            ))}
          </div>
        )}

        {linkableProviders.length > 0 && (
          <div className="flex flex-wrap gap-2">
            {linkableProviders.map((provider) => (
              <a
                key={provider.id}
                href={buildOAuthStartUrl(provider.id, {
                  mode: 'bind',
                  redirect_to: '/settings?tab=profile',
                })}
                className="inline-flex h-8 items-center gap-2 rounded-[var(--radius-md)] border border-[var(--border-default)] bg-[var(--surface-primary)] px-3 text-[12.5px] font-medium text-[var(--ink-primary)] hover:bg-[var(--surface-hover)]"
              >
                <ProviderIcon provider={provider.id} />
                {t('settings.profile.linkProvider', { provider: provider.display_name })}
              </a>
            ))}
          </div>
        )}
      </section>

      <ConfirmDialog
        open={Boolean(unlinkTarget)}
        onOpenChange={(open) => {
          if (!open) setUnlinkTarget(null);
        }}
        title={t('settings.profile.unlinkProvider')}
        description={
          unlinkTarget
            ? t('settings.profile.unlinkConfirm', { provider: unlinkTarget.provider })
            : ''
        }
        confirmLabel={t('settings.profile.unlinkProvider')}
        cancelLabel={t('common.cancel')}
        destructive
        loading={unlinkMutation.isPending}
        onConfirm={() => {
          if (unlinkTarget) {
            unlinkMutation.mutate(unlinkTarget.id);
          }
        }}
      />
    </div>
  );
}
