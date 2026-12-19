import { useEffect } from 'react';
import { Loader2, RefreshCw } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router-dom';
import { useMe, useSetupStatus } from '@/api/queries';
import { AppShell } from '@/components/layout/AppShell';
import { Alert } from '@/components/ui/Alert';
import { Button } from '@/components/ui/Button';
import { AdminPage } from '@/features/admin/AdminPage';
import { SettingsPage } from '@/features/admin/SettingsPage';
import { InviteRegisterPage } from '@/features/auth/InviteRegisterPage';
import { LoginPage } from '@/features/auth/LoginPage';
import { SetupWizardPage } from '@/features/auth/SetupWizardPage';
import { InboxPage } from '@/features/inbox/InboxPage';
import { TasksPage } from '@/features/tasks/TasksPage';
import { usePreferencesStore } from '@/stores/usePreferencesStore';
import { subscribeSystemThemeChange } from '@/theme/theme';

function FullScreenLoading() {
  const { t } = useTranslation();
  return (
    <div className="flex h-dvh w-full items-center justify-center bg-[var(--surface-canvas)] text-[var(--ink-secondary)]">
      <div className="flex items-center gap-2.5 text-[14px]">
        <Loader2 className="h-4 w-4 animate-spin text-[var(--accent-brand)]" />
        <span>{t('app.loading')}</span>
      </div>
    </div>
  );
}

function AuthenticatedRoutes() {
  const location = useLocation();
  const hydrateFromAccount = usePreferencesStore((s) => s.hydrateFromAccount);
  const meQuery = useMe(true);

  useEffect(() => {
    if (meQuery.data?.account) {
      hydrateFromAccount(meQuery.data.account);
    }
  }, [meQuery.data?.account, hydrateFromAccount]);

  if (meQuery.isLoading) {
    return <FullScreenLoading />;
  }

  if (meQuery.isError || !meQuery.data) {
    return <Navigate to="/login" replace state={{ from: location.pathname + location.search }} />;
  }

  const me = meQuery.data;

  return (
    <Routes>
      <Route element={<AppShell me={me} />}>
        <Route index element={<Navigate to="/inbox" replace />} />
        <Route path="/inbox" element={<InboxPage me={me} />} />
        <Route path="/tasks" element={<TasksPage me={me} />} />
        <Route path="/admin" element={<AdminPage me={me} />} />
        <Route path="/settings" element={<SettingsPage me={me} />} />
        <Route path="*" element={<Navigate to="/inbox" replace />} />
      </Route>
    </Routes>
  );
}

function RootRouter() {
  const { t } = useTranslation();
  const setupStatus = useSetupStatus();

  if (setupStatus.isLoading) {
    return <FullScreenLoading />;
  }

  if (setupStatus.isError || !setupStatus.data) {
    return (
      <div className="flex h-dvh w-full items-center justify-center bg-[var(--surface-canvas)] p-6">
        <div className="w-full max-w-md space-y-4">
          <Alert tone="error">{t('app.offlineError')}</Alert>
          <Button variant="secondary" onClick={() => void setupStatus.refetch()}>
            <RefreshCw className="h-3.5 w-3.5" />
            {t('common.refresh')}
          </Button>
        </div>
      </div>
    );
  }

  if (!setupStatus.data.initialized) {
    return (
      <Routes>
        <Route path="/setup" element={<SetupWizardPage />} />
        <Route path="*" element={<Navigate to="/setup" replace />} />
      </Routes>
    );
  }

  return (
    <Routes>
      <Route path="/setup" element={<Navigate to="/login" replace />} />
      <Route path="/login" element={<LoginPage />} />
      <Route path="/invite/:token" element={<InviteRegisterPage />} />
      <Route path="/*" element={<AuthenticatedRoutes />} />
    </Routes>
  );
}

export function App() {
  const syncSystemTheme = usePreferencesStore((s) => s.syncSystemTheme);

  useEffect(() => {
    return subscribeSystemThemeChange(syncSystemTheme);
  }, [syncSystemTheme]);

  return (
    <BrowserRouter>
      <RootRouter />
    </BrowserRouter>
  );
}

export default App;
