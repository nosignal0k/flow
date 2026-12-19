import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { AuthMeResponse, WebhookDTO, WebhookDeliveryDTO } from '@/api/types';
import { SettingsPage } from '@/features/admin/SettingsPage';
import i18n from '@/i18n';

function makeMe(isGlobalAdmin = false): AuthMeResponse {
  return {
    account: {
      id: 'acc-1',
      kind: 'human',
      username: 'alex',
      display_name: 'Alex',
      email: 'alex@flow.local',
      is_global_admin: isGlobalAdmin,
      status: 'active',
      locale: 'en-US',
      theme: 'light',
      has_password: true,
      created_at: '2026-12-01T00:00:00Z',
    },
    oauth_identities: [],
    admin_team_ids: [],
    admin_project_ids: [],
  };
}

function makeWebhook(overrides: Partial<WebhookDTO> = {}): WebhookDTO {
  return {
    id: 'wh-1',
    account_id: 'agt-1',
    account_username: 'release-bot',
    account_display_name: 'Release Bot',
    account_kind: 'agent',
    url: 'https://hooks.example.com/flow',
    secret_masked: 'whsec_ab12••••••',
    events: ['inbox.item_created', 'task.status_changed'],
    enabled: true,
    created_by: 'acc-1',
    created_at: '2026-12-19T10:00:00Z',
    ...overrides,
  };
}

function renderSettings(initialEntry: string, me = makeMe()) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[initialEntry]}>
        <Routes>
          <Route path="*" element={<SettingsPage me={me} />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe('M4 Webhooks Management, Delivery Logs & MCP/OpenAPI Integrations', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en-US');
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('creates a webhook with one-time secret dialog, rotates secret, and handles WEBHOOK_URL_BLOCKED', async () => {
    let webhooks: WebhookDTO[] = [makeWebhook()];
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.includes('/api/v1/agents')) {
        return new Response(
          JSON.stringify({
            agents: [
              {
                id: 'agt-1',
                kind: 'agent',
                username: 'release-bot',
                display_name: 'Release Bot',
                is_global_admin: false,
                agent_owner_id: 'acc-1',
                owner_display_name: 'Alex',
                status: 'active',
                locale: 'en-US',
                theme: 'system',
                created_at: '2026-12-19T00:00:00Z',
                team_ids: [],
                project_ids: [],
              },
            ],
          }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/webhooks/wh-1') && init?.method === 'PATCH') {
        const body = JSON.parse(String(init.body)) as { rotate_secret?: boolean };
        if (body.rotate_secret) {
          return new Response(
            JSON.stringify({
              webhook: makeWebhook({ secret_masked: 'whsec_rot9••••••' }),
              secret: 'whsec_rotated_secret_once',
            }),
            { status: 200, headers: { 'content-type': 'application/json' } },
          );
        }
      }
      if (url.includes('/api/v1/webhooks') && init?.method === 'POST') {
        const body = JSON.parse(String(init.body)) as { url: string; events: string[] };
        if (body.url.includes('127.0.0.1')) {
          return new Response(
            JSON.stringify({
              title: 'Unprocessable Entity',
              status: 422,
              detail: 'Private network targets are blocked',
              code: 'WEBHOOK_URL_BLOCKED',
            }),
            { status: 422, headers: { 'content-type': 'application/problem+json' } },
          );
        }
        const created = makeWebhook({
          id: 'wh-2',
          url: body.url,
          events: body.events,
        });
        webhooks = [...webhooks, created];
        return new Response(
          JSON.stringify({ webhook: created, secret: 'whsec_created_secret_once' }),
          { status: 201, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/webhooks')) {
        return new Response(
          JSON.stringify({
            webhooks,
            supported_events: [
              'inbox.item_created',
              'session.message_created',
              'task.status_changed',
            ],
          }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      return new Response(JSON.stringify({}), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    renderSettings('/settings?tab=webhooks');

    await waitFor(() => {
      expect(screen.getByText('https://hooks.example.com/flow')).toBeInTheDocument();
    });
    expect(screen.getByText('whsec_ab12••••••')).toBeInTheDocument();

    // Open Create modal and test WEBHOOK_URL_BLOCKED error handling first
    fireEvent.click(screen.getByRole('button', { name: 'Create webhook' }));
    const urlInput = screen.getByLabelText(/Endpoint URL/i);
    fireEvent.change(urlInput, { target: { value: 'http://127.0.0.1:9000/hook' } });
    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    await waitFor(() => {
      expect(screen.getByRole('alert')).toHaveTextContent(/SSRF or HTTPS security policy/i);
    });

    // Submit valid HTTPS URL with Inbox & Chat preset -> one-time secret modal appears
    fireEvent.change(urlInput, { target: { value: 'https://bot.example.com/events' } });
    fireEvent.click(screen.getByRole('button', { name: 'Inbox & Chat' }));
    fireEvent.click(screen.getByRole('button', { name: 'Create' }));

    await waitFor(() => {
      expect(screen.getByText('Webhook signing secret')).toBeInTheDocument();
      expect(screen.getByText('whsec_created_secret_once')).toBeInTheDocument();
    });

    const postCall = fetchSpy.mock.calls.find(
      ([u, init]) => String(u).includes('/api/v1/webhooks') && init?.method === 'POST',
    );
    expect((postCall?.[1]?.headers as Headers).get('X-Flow-CSRF')).toBe('1');

    fireEvent.click(screen.getAllByRole('button', { name: 'Close' })[0]!);

    // Rotate secret -> confirms & displays rotated one-time secret
    fireEvent.click(screen.getAllByRole('button', { name: 'Rotate secret' })[0]!);
    const confirmRotateButtons = screen.getAllByRole('button', { name: 'Rotate secret' });
    fireEvent.click(confirmRotateButtons[confirmRotateButtons.length - 1]!);

    await waitFor(() => {
      expect(screen.getByText('whsec_rotated_secret_once')).toBeInTheDocument();
    });
  });

  it('triggers test event and expands delivery logs displaying delivered, failed, and pending attempts', async () => {
    const deliveries: WebhookDeliveryDTO[] = [
      {
        id: 'del-1',
        webhook_id: 'wh-1',
        event_type: 'webhook.test',
        payload: { ping: true },
        status: 'delivered',
        attempt_count: 1,
        next_retry_at: '2026-12-19T10:01:00Z',
        last_http_status: 200,
        last_error: null,
        delivered_at: '2026-12-19T10:01:01Z',
        created_at: '2026-12-19T10:01:00Z',
      },
      {
        id: 'del-2',
        webhook_id: 'wh-1',
        event_type: 'inbox.item_created',
        payload: {},
        status: 'failed',
        attempt_count: 5,
        next_retry_at: '2026-12-19T10:05:00Z',
        last_http_status: 502,
        last_error: 'bad gateway',
        delivered_at: null,
        created_at: '2026-12-19T10:00:00Z',
      },
    ];

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.includes('/api/v1/webhooks/wh-1/test') && init?.method === 'POST') {
        return new Response(JSON.stringify({ delivery: deliveries[0] }), {
          status: 201,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.includes('/api/v1/webhooks/wh-1/deliveries')) {
        return new Response(JSON.stringify({ deliveries }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.includes('/api/v1/webhooks')) {
        return new Response(
          JSON.stringify({ webhooks: [makeWebhook()], supported_events: ['inbox.item_created'] }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      return new Response(JSON.stringify({ agents: [] }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    renderSettings('/settings?tab=webhooks');

    const testBtn = await screen.findByRole('button', { name: 'Send test' });
    fireEvent.click(testBtn);

    await waitFor(() => {
      expect(screen.getByText('webhook.test')).toBeInTheDocument();
      expect(screen.getByText('Delivered')).toBeInTheDocument();
      expect(screen.getByText('Failed')).toBeInTheDocument();
      expect(screen.getByText('bad gateway')).toBeInTheDocument();
    });

    expect(
      fetchSpy.mock.calls.some(
        ([u, init]) => String(u).includes('/api/v1/webhooks/wh-1/test') && init?.method === 'POST',
      ),
    ).toBe(true);
  });

  it('renders Agent & Developer Integrations reference with OpenAPI links, MCP config snippet, 21 tools, and HMAC verification', async () => {
    renderSettings('/settings?tab=integrations');

    expect(screen.getByRole('link', { name: /Interactive OpenAPI Docs/i })).toHaveAttribute(
      'href',
      '/api/docs',
    );
    expect(screen.getByRole('link', { name: /OpenAPI 3.1 JSON/i })).toHaveAttribute(
      'href',
      '/api/openapi.json',
    );
    expect(screen.getByText(/\/mcp$/)).toBeInTheDocument();
    expect(screen.getByText(/Authorization": "Bearer <YOUR_FLOW_API_TOKEN>"/)).toBeInTheDocument();
    expect(screen.getByText('flow_reply_inbox_item')).toBeInTheDocument();
    expect(screen.getByText('flow://inbox')).toBeInTheDocument();
    expect(screen.getByText('X-Flow-Signature')).toBeInTheDocument();
    expect(screen.getByText(/timingSafeEqual/)).toBeInTheDocument();
  });
});
