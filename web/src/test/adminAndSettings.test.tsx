import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { AuthMeResponse } from '@/api/types';
import { AdminPage } from '@/features/admin/AdminPage';
import { SettingsPage } from '@/features/admin/SettingsPage';
import i18n from '@/i18n';

function makeMe(overrides: Partial<AuthMeResponse> = {}): AuthMeResponse {
  return {
    account: {
      id: 'acc-1',
      kind: 'human',
      username: 'admin',
      display_name: 'Admin User',
      email: 'admin@flow.local',
      is_global_admin: true,
      status: 'active',
      locale: 'en-US',
      theme: 'light',
      has_password: true,
      created_at: '2026-12-19T00:00:00Z',
    },
    oauth_identities: [],
    admin_team_ids: [],
    admin_project_ids: [],
    ...overrides,
  };
}

function renderRoute(initialEntry: string, element: React.ReactElement) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[initialEntry]}>
        <Routes>
          <Route path="*" element={element} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe('AdminPage & SettingsPage role scoping and flows', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en-US');
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('scopes AdminPage tabs strictly by role (Project Admin vs Global Admin)', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ teams: [], projects: [], invites: [] }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      }),
    );

    const projectAdmin = makeMe({
      account: { ...makeMe().account, is_global_admin: false },
      admin_project_ids: ['proj-1'],
    });

    renderRoute('/admin', <AdminPage me={projectAdmin} />);

    expect(screen.getByRole('button', { name: 'Projects' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Invite links' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Teams' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Accounts' })).not.toBeInTheDocument();
  });

  it('creates an invite link and shows the one-time copy dialog', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.endsWith('/api/v1/admin/invites') && (!init?.method || init.method === 'GET')) {
        return new Response(JSON.stringify({ invites: [] }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.endsWith('/api/v1/admin/invites') && init?.method === 'POST') {
        return new Response(
          JSON.stringify({
            invite: {
              id: 'inv-1',
              note: 'New Dev',
              status: 'active',
              created_by: 'acc-1',
              created_by_name: 'Admin User',
              expires_at: '2026-12-22T00:00:00Z',
              created_at: '2026-12-19T00:00:00Z',
            },
            token: 'tok-secret-123',
            invite_url: '/invite/tok-secret-123',
          }),
          { status: 201, headers: { 'content-type': 'application/json' } },
        );
      }
      return new Response(JSON.stringify({}), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    renderRoute('/admin?tab=invites', <AdminPage me={makeMe()} />);

    fireEvent.click(screen.getByRole('button', { name: 'Create invite link' }));
    fireEvent.change(screen.getByLabelText(/Note/i), { target: { value: 'New Dev' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    await waitFor(() => {
      expect(screen.getByText('Invite link created')).toBeInTheDocument();
      expect(screen.getByText(/\/invite\/tok-secret-123$/)).toBeInTheDocument();
    });

    const postCall = fetchSpy.mock.calls.find(([, init]) => init?.method === 'POST');
    expect((postCall?.[1]?.headers as Headers).get('X-Flow-CSRF')).toBe('1');
  });

  it('creates an API token in SettingsPage and displays plaintext token once', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = typeof input === 'string' ? input : input.toString();
      if (url.includes('/api/v1/agents')) {
        return new Response(JSON.stringify({ agents: [] }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.endsWith('/api/v1/auth/me/tokens') && (!init?.method || init.method === 'GET')) {
        return new Response(JSON.stringify({ tokens: [] }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.endsWith('/api/v1/auth/me/tokens') && init?.method === 'POST') {
        return new Response(
          JSON.stringify({
            api_token: {
              id: 'tok-1',
              account_id: 'acc-1',
              name: 'Local MCP',
              token_prefix: 'flow_pat_ab12',
              created_by: 'acc-1',
              created_at: '2026-12-19T00:00:00Z',
            },
            token: 'flow_pat_ab12_full_plaintext_secret',
          }),
          { status: 201, headers: { 'content-type': 'application/json' } },
        );
      }
      return new Response(JSON.stringify({}), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    renderRoute('/settings?tab=tokens', <SettingsPage me={makeMe()} />);

    fireEvent.click(screen.getByRole('button', { name: 'Create API token' }));
    fireEvent.change(screen.getByLabelText(/Token name/i), { target: { value: 'Local MCP' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    await waitFor(() => {
      expect(screen.getByText('API token created')).toBeInTheDocument();
      expect(screen.getByText('flow_pat_ab12_full_plaintext_secret')).toBeInTheDocument();
    });
  });
});
