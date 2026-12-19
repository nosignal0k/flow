import { afterEach, describe, expect, it, vi } from 'vitest';
import { ApiError, apiRequest, buildOAuthStartUrl } from '@/api/client';
import { formatOAuthQueryError } from '@/api/errors';
import i18n from '@/i18n';

describe('apiRequest and CSRF handling', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('sends credentials=include and omits X-Flow-CSRF on GET requests', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ ok: true }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      }),
    );

    const res = await apiRequest<{ ok: boolean }>('/api/v1/health');
    expect(res).toEqual({ ok: true });

    const [, init] = fetchSpy.mock.calls[0]!;
    expect(init?.credentials).toBe('include');
    const headers = init?.headers as Headers;
    expect(headers.get('X-Flow-CSRF')).toBeNull();
  });

  it('attaches X-Flow-CSRF: 1 on POST/PATCH/DELETE requests', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(null, { status: 204 }),
    );

    await apiRequest<void>('/api/v1/auth/logout', { method: 'POST' });
    const [, init] = fetchSpy.mock.calls[0]!;
    const headers = init?.headers as Headers;
    expect(headers.get('X-Flow-CSRF')).toBe('1');
    expect(init?.credentials).toBe('include');
  });

  it('throws typed ApiError on RFC 9457 error response', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(
        JSON.stringify({
          title: 'Forbidden',
          status: 403,
          detail: 'Assign a new Team Admin before removing this member.',
          code: 'ADMIN_HANDOVER_REQUIRED',
        }),
        {
          status: 403,
          headers: { 'content-type': 'application/problem+json' },
        },
      ),
    );

    await expect(apiRequest('/api/v1/teams/t1/members/u1', { method: 'DELETE' })).rejects.toMatchObject({
      name: 'ApiError',
      status: 403,
      code: 'ADMIN_HANDOVER_REQUIRED',
    } satisfies Partial<ApiError>);
  });

  it('builds OAuth start URL with encoded query params', () => {
    const url = buildOAuthStartUrl('github', {
      mode: 'invite',
      invite_token: 'abc123',
      redirect_to: '/inbox',
    });
    expect(url).toBe(
      '/api/v1/auth/oauth/github/start?mode=invite&invite_token=abc123&redirect_to=%2Finbox',
    );
  });

  it('localizes OAuth callback query error codes in en-US and zh-CN', async () => {
    await i18n.changeLanguage('en-US');
    expect(formatOAuthQueryError('conflict', i18n.t)).toMatch(/already linked/i);
    expect(formatOAuthQueryError('oauth_failed', i18n.t)).toMatch(/identity provider failed/i);
    expect(formatOAuthQueryError('account_disabled', i18n.t)).toMatch(/disabled/i);
    expect(formatOAuthQueryError('username_conflict', i18n.t)).toMatch(/username is already taken/i);
    expect(formatOAuthQueryError('oauth_not_linked', i18n.t)).toMatch(/not linked/i);

    await i18n.changeLanguage('zh-CN');
    expect(formatOAuthQueryError('conflict', i18n.t)).toContain('已绑定');
    expect(formatOAuthQueryError('account_disabled', i18n.t)).toContain('已被停用');
    expect(formatOAuthQueryError('username_conflict', i18n.t)).toContain('已被占用');
  });
});
