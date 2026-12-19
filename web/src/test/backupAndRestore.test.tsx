import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { AuthMeResponse, BackupCountsDTO } from '@/api/types';
import { AdminPage } from '@/features/admin/AdminPage';
import { LoginPage } from '@/features/auth/LoginPage';
import { SetupWizardPage } from '@/features/auth/SetupWizardPage';
import i18n from '@/i18n';

const SAMPLE_COUNTS: BackupCountsDTO = {
  accounts: 4,
  teams: 2,
  projects: 3,
  tasks: 18,
  session_messages: 95,
  inbox_items: 6,
  webhooks: 2,
};

function makeAdminMe(hasPassword = true): AuthMeResponse {
  return {
    account: {
      id: 'acc-admin',
      kind: 'human',
      username: 'admin',
      display_name: 'Admin',
      email: 'admin@flow.local',
      is_global_admin: true,
      status: 'active',
      locale: 'en-US',
      theme: 'light',
      has_password: hasPassword,
      created_at: '2026-12-01T00:00:00Z',
    },
    oauth_identities: [],
    admin_team_ids: [],
    admin_project_ids: [],
  };
}

function renderApp(initialEntry: string, routes: React.ReactElement) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[initialEntry]}>{routes}</MemoryRouter>
    </QueryClientProvider>,
  );
}

describe('M5 Backup Export & Setup Wizard Restore-from-Backup', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en-US');
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    if (!URL.createObjectURL) {
      Object.defineProperty(URL, 'createObjectURL', {
        writable: true,
        value: vi.fn(() => 'blob:flow-backup'),
      });
    } else {
      vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:flow-backup');
    }
    if (!URL.revokeObjectURL) {
      Object.defineProperty(URL, 'revokeObjectURL', {
        writable: true,
        value: vi.fn(),
      });
    } else {
      vi.spyOn(URL, 'revokeObjectURL').mockImplementation(() => {});
    }
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('displays summary counts, enforces password re-auth on full backup export, and downloads redacted backup directly', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.includes('/api/v1/admin/backup/summary')) {
        return new Response(
          JSON.stringify({
            format: 'flow-backup',
            format_version: 1,
            app_version: '1.0.0',
            counts: SAMPLE_COUNTS,
          }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/admin/backup/export') && init?.method === 'POST') {
        const body = JSON.parse(String(init.body)) as {
          mode?: string;
          current_password?: string;
        };
        if (body.mode === 'full' && body.current_password !== 'secret-pass') {
          return new Response(
            JSON.stringify({
              title: 'Unauthorized',
              status: 401,
              detail: 'Invalid password',
              code: 'INVALID_CREDENTIALS',
            }),
            { status: 401, headers: { 'content-type': 'application/problem+json' } },
          );
        }
        const filename =
          body.mode === 'redacted'
            ? 'flow-backup-redacted-20261219.json'
            : 'flow-backup-full-20261219.json';
        return new Response(JSON.stringify({ format: 'flow-backup', mode: body.mode }), {
          status: 200,
          headers: {
            'content-type': 'application/json; charset=utf-8',
            'content-disposition': `attachment; filename="${filename}"`,
          },
        });
      }
      return new Response(JSON.stringify({}), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    renderApp(
      '/admin?tab=backup',
      <Routes>
        <Route path="/admin" element={<AdminPage me={makeAdminMe(true)} />} />
      </Routes>,
    );

    await waitFor(() => {
      expect(screen.getByText('95')).toBeInTheDocument();
      expect(screen.getByText('18')).toBeInTheDocument();
    });

    // Redacted backup downloads immediately without password dialog
    fireEvent.click(screen.getByRole('button', { name: 'Export redacted backup' }));
    await waitFor(() => {
      expect(
        screen.getByText('Downloaded flow-backup-redacted-20261219.json.'),
      ).toBeInTheDocument();
    });

    // Full backup opens password re-auth dialog for local-password admin
    fireEvent.click(screen.getByRole('button', { name: 'Export full backup' }));
    const pwInput = await screen.findByLabelText(/Current password/i);

    // Wrong password displays localized error inside dialog
    fireEvent.change(pwInput, { target: { value: 'wrong-pass' } });
    fireEvent.click(screen.getByRole('button', { name: 'Verify & download' }));
    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent(
        /Incorrect username, email, or password/i,
      );
    });

    // Correct password downloads full backup with X-Flow-CSRF header
    fireEvent.change(pwInput, { target: { value: 'secret-pass' } });
    fireEvent.click(screen.getByRole('button', { name: 'Verify & download' }));
    await waitFor(() => {
      expect(screen.getByText('Downloaded flow-backup-full-20261219.json.')).toBeInTheDocument();
    });

    const exportCalls = fetchSpy.mock.calls.filter(([u]) =>
      String(u).includes('/api/v1/admin/backup/export'),
    );
    expect(exportCalls.length).toBe(3);
    for (const [, init] of exportCalls) {
      expect((init?.headers as Headers).get('X-Flow-CSRF')).toBe('1');
    }
  });

  it('previews backup counts, blocks redacted backups, and restores valid full backup to /login', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.includes('/api/v1/setup/status')) {
        return new Response(
          JSON.stringify({
            initialized: false,
            default_timezone: 'Asia/Shanghai',
            oauth_providers: [],
          }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/setup/restore') && init?.method === 'POST') {
        return new Response(
          JSON.stringify({
            restored: true,
            format_version: 1,
            exported_at: '2026-12-19T12:00:00Z',
            counts: SAMPLE_COUNTS,
          }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      return new Response(JSON.stringify({ providers: [] }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    renderApp(
      '/setup',
      <Routes>
        <Route path="/setup" element={<SetupWizardPage />} />
        <Route path="/login" element={<LoginPage />} />
      </Routes>,
    );

    // Switch to Restore from backup tab
    const restoreTab = screen.getByRole('tab', { name: 'Restore from backup' });
    fireEvent.mouseDown(restoreTab);
    fireEvent.click(restoreTab);

    const fileInput = await waitFor(() => {
      const el = document.getElementById('backup-file-input') as HTMLInputElement | null;
      expect(el).not.toBeNull();
      return el!;
    });

    // 1) Redacted backup must be blocked client-side
    const redactedContent = JSON.stringify({
      format: 'flow-backup',
      format_version: 1,
      app_version: '1.0.0',
      mode: 'redacted',
      exported_at: '2026-12-19T12:00:00Z',
      counts: SAMPLE_COUNTS,
      data: {},
    });
    const redactedFile = new File([redactedContent], 'redacted.json', {
      type: 'application/json',
    });
    Object.defineProperty(redactedFile, 'text', { value: async () => redactedContent });

    fireEvent.change(fileInput, { target: { files: [redactedFile] } });

    await waitFor(() => {
      expect(screen.getByText(/This is a redacted backup/i)).toBeInTheDocument();
    });
    expect(screen.getByRole('button', { name: 'Restore instance' })).toBeDisabled();

    // 2) Full backup displays counts preview and restores cleanly -> navigates to /login?restored=1
    const fullContent = JSON.stringify({
      format: 'flow-backup',
      format_version: 1,
      app_version: '1.0.0',
      mode: 'full',
      exported_at: '2026-12-19T12:00:00Z',
      checksum_sha256: 'abc123',
      counts: SAMPLE_COUNTS,
      data: {},
    });
    const fullFile = new File([fullContent], 'full.json', { type: 'application/json' });
    Object.defineProperty(fullFile, 'text', { value: async () => fullContent });

    fireEvent.change(fileInput, { target: { files: [fullFile] } });

    await waitFor(() => {
      expect(screen.getByText('Records included in backup')).toBeInTheDocument();
      expect(screen.getByText('95')).toBeInTheDocument();
    });

    const restoreBtn = screen.getByRole('button', { name: 'Restore instance' });
    expect(restoreBtn).not.toBeDisabled();
    fireEvent.click(restoreBtn);

    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Sign in to flow' })).toBeInTheDocument();
      expect(screen.getByText('Instance restored from backup')).toBeInTheDocument();
    });
  });

  it('allows OAuth-only Global Admin (has_password=false) to export full backup directly and localizes BACKUP_CHECKSUM_MISMATCH', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.includes('/api/v1/admin/backup/summary')) {
        return new Response(
          JSON.stringify({
            format: 'flow-backup',
            format_version: 1,
            app_version: '1.0.0',
            counts: SAMPLE_COUNTS,
          }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/admin/backup/export') && init?.method === 'POST') {
        return new Response(JSON.stringify({ format: 'flow-backup', mode: 'full' }), {
          status: 200,
          headers: {
            'content-type': 'application/json; charset=utf-8',
            'content-disposition': 'attachment; filename="flow-backup-full-oauth.json"',
          },
        });
      }
      if (url.includes('/api/v1/setup/status')) {
        return new Response(
          JSON.stringify({ initialized: false, default_timezone: 'UTC', oauth_providers: [] }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/setup/restore') && init?.method === 'POST') {
        return new Response(
          JSON.stringify({
            title: 'Unprocessable Entity',
            status: 422,
            detail: 'Checksum mismatch',
            code: 'BACKUP_CHECKSUM_MISMATCH',
          }),
          { status: 422, headers: { 'content-type': 'application/problem+json' } },
        );
      }
      return new Response(JSON.stringify({}), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    const { unmount } = renderApp(
      '/admin?tab=backup',
      <Routes>
        <Route path="/admin" element={<AdminPage me={makeAdminMe(false)} />} />
      </Routes>,
    );

    fireEvent.click(await screen.findByRole('button', { name: 'Export full backup' }));
    await waitFor(() => {
      expect(screen.getByText('Downloaded flow-backup-full-oauth.json.')).toBeInTheDocument();
    });
    unmount();

    renderApp(
      '/setup',
      <Routes>
        <Route path="/setup" element={<SetupWizardPage />} />
      </Routes>,
    );
    const restoreTab = screen.getByRole('tab', { name: 'Restore from backup' });
    fireEvent.mouseDown(restoreTab);
    fireEvent.click(restoreTab);

    const fileInput = await waitFor(() => {
      const el = document.getElementById('backup-file-input') as HTMLInputElement | null;
      expect(el).not.toBeNull();
      return el!;
    });

    const tampered = JSON.stringify({
      format: 'flow-backup',
      format_version: 1,
      app_version: '1.0.0',
      mode: 'full',
      exported_at: '2026-12-19T12:00:00Z',
      checksum_sha256: 'bad',
      counts: SAMPLE_COUNTS,
      data: {},
    });
    const tamperedFile = new File([tampered], 'tampered.json', { type: 'application/json' });
    Object.defineProperty(tamperedFile, 'text', { value: async () => tampered });

    fireEvent.change(fileInput, { target: { files: [tamperedFile] } });
    const restoreBtn = await screen.findByRole('button', { name: 'Restore instance' });
    await waitFor(() => expect(restoreBtn).not.toBeDisabled());
    fireEvent.click(restoreBtn);

    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent(/SHA-256 checksum verification failed/i);
    });
  });
});
