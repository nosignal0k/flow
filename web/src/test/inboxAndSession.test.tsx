import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { buildSSEUrl, handleFlowSSEEvent } from '@/api/sse';
import type {
  AuthMeResponse,
  InboxItemDTO,
  InboxSessionDTO,
  SessionMessageDTO,
  TaskDetailDTO,
  TaskSummaryDTO,
} from '@/api/types';
import { InboxPage } from '@/features/inbox/InboxPage';
import { SessionPanel } from '@/features/inbox/SessionPanel';
import i18n from '@/i18n';
import { useDraftStore } from '@/stores/useDraftStore';
import { useInboxStore } from '@/stores/useInboxStore';

function makeMe(): AuthMeResponse {
  return {
    account: {
      id: 'acc-me',
      kind: 'human',
      username: 'alex',
      display_name: 'Alex',
      email: 'alex@flow.local',
      is_global_admin: false,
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

function makeTask(id: string, title: string, overrides: Partial<TaskSummaryDTO> = {}): TaskSummaryDTO {
  return {
    id,
    team_id: 'team-1',
    team_name: 'Core',
    team_timezone: 'Asia/Shanghai',
    project_id: 'proj-1',
    project_name: 'Flow v1',
    title,
    priority: 'P1',
    status: 'in_progress',
    paused_from_status: null,
    planned_start_date: '2026-12-10',
    planned_due_date: '2026-12-20',
    start_locked: true,
    team_today: '2026-12-15',
    days_remaining: 5,
    overdue_days: 0,
    creator_id: 'acc-creator',
    creator_name: 'Sam',
    owner_id: 'acc-me',
    owner_name: 'Alex',
    viewer_role: 'owner',
    viewer_roles: ['owner'],
    card_color: 'red',
    dual_badge: false,
    completed_at: null,
    cancelled_at: null,
    created_at: '2026-12-10T00:00:00Z',
    updated_at: '2026-12-15T00:00:00Z',
    ...overrides,
  };
}

function makeTaskDetail(id: string, title: string): TaskDetailDTO {
  return {
    ...makeTask(id, title),
    goal: 'Ship M3 live session collaboration.',
    acceptance_criteria: '- Verified end to end',
    custom_fields: [],
    checklist: [],
    members: [
      {
        account_id: 'acc-creator',
        username: 'sam',
        display_name: 'Sam',
        kind: 'human',
        status: 'active',
        roles: ['creator'],
        joined_at: '2026-12-10T00:00:00Z',
      },
      {
        account_id: 'acc-me',
        username: 'alex',
        display_name: 'Alex',
        kind: 'human',
        status: 'active',
        roles: ['owner'],
        joined_at: '2026-12-10T00:00:00Z',
      },
      {
        account_id: 'acc-bot',
        username: 'release-bot',
        display_name: 'Release Bot',
        kind: 'agent',
        status: 'active',
        roles: ['participant'],
        joined_at: '2026-12-10T00:00:00Z',
      },
    ],
    pause_intervals: [],
    allowed_actions: {
      edit_core: false,
      edit_start_date_any: false,
      edit_start_date_earlier: false,
      manage_checklist: true,
      edit_custom_fields: true,
      manage_members: true,
      direct_complete: false,
      pause: false,
      resume: false,
      cancel: false,
      request_review: true,
      review: false,
      request_handover: true,
    },
  };
}

function makeMessage(overrides: Partial<SessionMessageDTO> = {}): SessionMessageDTO {
  return {
    id: 'msg-1',
    task_id: 'task-1',
    seq: 1,
    kind: 'question',
    reply_mode: 'any',
    content: 'Can someone confirm the API timeout?',
    links: [],
    mentions: [{ account_id: 'acc-me', name_snapshot: 'Alex' }],
    event_type: null,
    event_payload: null,
    sender_id: 'acc-creator',
    sender_name_snapshot: 'Sam',
    sender_kind_snapshot: 'human',
    sender_role_snapshot: 'creator',
    resolved_by_id: null,
    resolved_by_name: null,
    resolved_at: null,
    recalled_at: null,
    recallable_by_sender: false,
    created_at: '2026-12-15T01:00:00Z',
    ...overrides,
  };
}

function makeInboxItem(overrides: Partial<InboxItemDTO> = {}): InboxItemDTO {
  return {
    id: 'item-1',
    task_id: 'task-1',
    message_id: 'msg-1',
    recipient_id: 'acc-me',
    action_type: 'reply',
    requester_id: 'acc-creator',
    requester_name_snapshot: 'Sam',
    status: 'pending',
    status_reason: '',
    superseded_by_name: null,
    created_at: '2026-12-15T01:00:00Z',
    resolved_at: null,
    message: makeMessage(),
    ...overrides,
  };
}

function renderWithQuery(ui: React.ReactElement, queryClient?: QueryClient) {
  const client =
    queryClient ??
    new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
  return {
    client,
    ...render(
      <QueryClientProvider client={client}>
        <MemoryRouter>{ui}</MemoryRouter>
      </QueryClientProvider>,
    ),
  };
}

describe('M3 Inbox workbench, SSE draft protection, auto-advance, recall, review & handover', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en-US');
    useDraftStore.setState({ drafts: {}, composerDrafts: {} });
    useInboxStore.setState({
      sort: 'ddl',
      teamId: '',
      projectId: '',
      selectedTaskId: null,
      mobileDetailOpen: false,
      sseStatus: 'connected',
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('toggles Inbox sort between ddl and priority and renders 6-element rows', async () => {
    const sessions: InboxSessionDTO[] = [
      {
        task: makeTask('task-1', 'Fix SSE heartbeat', { priority: 'P0', overdue_days: 2 }),
        pending_count: 2,
        earliest_pending_at: '2026-12-15T01:00:00Z',
        waiting_on: ['Sam'],
        items: [makeInboxItem({ action_type: 'reply' })],
      },
    ];

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.includes('/api/v1/inbox')) {
        return new Response(JSON.stringify({ sessions, total_pending: 2 }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.includes('/messages')) {
        return new Response(JSON.stringify({ messages: [], my_pending_items: [] }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.includes('/api/v1/tasks/task-1')) {
        return new Response(JSON.stringify({ task: makeTaskDetail('task-1', 'Fix SSE heartbeat') }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ teams: [], projects: [] }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    renderWithQuery(<InboxPage me={makeMe()} />);

    await waitFor(() => {
      expect(screen.getByText('Fix SSE heartbeat')).toBeInTheDocument();
    });
    expect(screen.getByText('P0')).toBeInTheDocument();
    expect(screen.getByText('Reply needed')).toBeInTheDocument();
    expect(screen.getByText(/Waiting: Sam/)).toBeInTheDocument();
    expect(screen.getByText('Overdue 2d')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'By priority' }));

    await waitFor(() => {
      const urls = fetchSpy.mock.calls.map(([input]) => String(input));
      expect(urls.some((u) => u.includes('/api/v1/inbox?sort=priority'))).toBe(true);
    });
  });

  it('intercepts auto-jump on any-mode SSE race when user has an unsent draft, then archives as plain message', async () => {
    let inboxSessions: InboxSessionDTO[] = [
      {
        task: makeTask('task-1', 'Race Session'),
        pending_count: 1,
        earliest_pending_at: '2026-12-15T01:00:00Z',
        waiting_on: ['Sam'],
        items: [makeInboxItem({ id: 'item-race', task_id: 'task-1', message_id: 'msg-race' })],
      },
      {
        task: makeTask('task-2', 'Next Queued Session'),
        pending_count: 1,
        earliest_pending_at: '2026-12-15T02:00:00Z',
        waiting_on: ['Sam'],
        items: [makeInboxItem({ id: 'item-2', task_id: 'task-2', message_id: 'msg-2' })],
      },
    ];
    let pendingForTask1: InboxItemDTO[] = [
      makeInboxItem({ id: 'item-race', task_id: 'task-1', message_id: 'msg-race' }),
    ];

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.includes('/api/v1/inbox')) {
        return new Response(
          JSON.stringify({ sessions: inboxSessions, total_pending: inboxSessions.length }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/inbox/items/item-race/reply') && init?.method === 'POST') {
        return new Response(
          JSON.stringify({
            message: makeMessage({
              id: 'msg-archived',
              kind: 'archived_late_reply',
              reply_mode: 'none',
              content: 'My unsent draft note',
              resolved_by_name: 'Release Bot',
            }),
            downgraded_from_race: true,
            resolved_by_name: 'Release Bot',
          }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/tasks/task-1/messages')) {
        return new Response(
          JSON.stringify({
            messages: [makeMessage({ id: 'msg-race' })],
            my_pending_items: pendingForTask1,
          }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/tasks/task-2/messages')) {
        return new Response(JSON.stringify({ messages: [], my_pending_items: [] }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.includes('/api/v1/tasks/task-1')) {
        return new Response(JSON.stringify({ task: makeTaskDetail('task-1', 'Race Session') }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.includes('/api/v1/tasks/task-2')) {
        return new Response(
          JSON.stringify({ task: makeTaskDetail('task-2', 'Next Queued Session') }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      return new Response(JSON.stringify({ teams: [], projects: [] }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    useInboxStore.setState({ selectedTaskId: 'task-1' });
    const { client } = renderWithQuery(<InboxPage me={makeMe()} />);

    // User begins typing reply draft to msg-race
    const replyBox = await screen.findByPlaceholderText('Write reply to @Sam...');
    fireEvent.change(replyBox, { target: { value: 'My unsent draft note' } });

    // Release Bot wins the any-mode race via SSE -> task-1 leaves Inbox list
    inboxSessions = inboxSessions.filter((s) => s.task.id !== 'task-1');
    pendingForTask1 = [];

    act(() => {
      handleFlowSSEEvent(
        'session.item_superseded',
        {
          task_id: 'task-1',
          message_id: 'msg-race',
          item_id: 'item-race',
          resolved_by_name: 'Release Bot',
        },
        client,
      );
    });

    // Must NOT auto-jump away from task-1 while draft is protected!
    await waitFor(() => {
      expect(screen.getByText(/Already handled by Release Bot/i)).toBeInTheDocument();
    });
    expect(useInboxStore.getState().selectedTaskId).toBe('task-1');

    // User clicks "Send as plain message" -> posts to /inbox/items/item-race/reply so backend saves
    // attributed `archived_late_reply` (with resolved_by_name, no @), then advances to task-2
    fireEvent.click(screen.getByRole('button', { name: 'Send as plain message' }));

    await waitFor(() => {
      const replyCall = fetchSpy.mock.calls.find(
        ([u, init]) =>
          String(u).includes('/api/v1/inbox/items/item-race/reply') && init?.method === 'POST',
      );
      expect(replyCall).toBeDefined();
      const sentBody = JSON.parse(String(replyCall![1]!.body)) as Record<string, unknown>;
      expect(sentBody.content).toBe('My unsent draft note');
      expect(sentBody.mention_ids).toBeUndefined();
    });

    await waitFor(() => {
      expect(useInboxStore.getState().selectedTaskId).toBe('task-2');
    });
  });

  it('auto-advances to next Inbox session after acknowledging last pending item with no draft', async () => {
    let inboxSessions: InboxSessionDTO[] = [
      {
        task: makeTask('task-1', 'First Session'),
        pending_count: 1,
        earliest_pending_at: '2026-12-15T01:00:00Z',
        waiting_on: ['Sam'],
        items: [makeInboxItem({ id: 'item-ack', task_id: 'task-1', action_type: 'acknowledge' })],
      },
      {
        task: makeTask('task-2', 'Second Session'),
        pending_count: 1,
        earliest_pending_at: '2026-12-15T02:00:00Z',
        waiting_on: ['Sam'],
        items: [makeInboxItem({ id: 'item-2', task_id: 'task-2', action_type: 'acknowledge' })],
      },
    ];
    let pendingForTask1: InboxItemDTO[] = [
      makeInboxItem({ id: 'item-ack', task_id: 'task-1', action_type: 'acknowledge' }),
    ];

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.includes('/api/v1/inbox/items/item-ack/acknowledge') && init?.method === 'POST') {
        inboxSessions = inboxSessions.filter((s) => s.task.id !== 'task-1');
        pendingForTask1 = [];
        return new Response(
          JSON.stringify({ item: makeInboxItem({ id: 'item-ack', status: 'completed' }) }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/inbox')) {
        return new Response(
          JSON.stringify({ sessions: inboxSessions, total_pending: inboxSessions.length }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/tasks/task-1/messages')) {
        return new Response(
          JSON.stringify({ messages: [], my_pending_items: pendingForTask1 }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/tasks/task-2/messages')) {
        return new Response(JSON.stringify({ messages: [], my_pending_items: [] }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.includes('/api/v1/tasks/task-1')) {
        return new Response(JSON.stringify({ task: makeTaskDetail('task-1', 'First Session') }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.includes('/api/v1/tasks/task-2')) {
        return new Response(JSON.stringify({ task: makeTaskDetail('task-2', 'Second Session') }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ teams: [], projects: [] }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    useInboxStore.setState({ selectedTaskId: 'task-1' });
    renderWithQuery(<InboxPage me={makeMe()} />);

    const ackBtn = await screen.findByRole('button', { name: 'Acknowledge' });
    fireEvent.click(ackBtn);

    await waitFor(() => {
      expect(useInboxStore.getState().selectedTaskId).toBe('task-2');
    });
  });

  it('enforces recall visibility, review rejection mandatory reason, handover acceptance, and preserves composer draft across mobile detail drawer toggle', async () => {
    const messages: SessionMessageDTO[] = [
      makeMessage({
        id: 'm-own-recallable',
        kind: 'plain',
        content: 'My recallable status update',
        sender_id: 'acc-me',
        sender_name_snapshot: 'Alex',
        sender_role_snapshot: 'owner',
        recallable_by_sender: true,
      }),
      makeMessage({
        id: 'm-own-locked',
        kind: 'question',
        content: 'Already answered question',
        sender_id: 'acc-me',
        sender_name_snapshot: 'Alex',
        sender_role_snapshot: 'owner',
        recallable_by_sender: false,
      }),
      makeMessage({
        id: 'm-recalled',
        kind: 'plain',
        content: '',
        sender_id: 'acc-me',
        sender_name_snapshot: 'Alex',
        sender_role_snapshot: 'owner',
        recalled_at: '2026-12-15T01:30:00Z',
        recallable_by_sender: false,
      }),
    ];

    const pendingItems: InboxItemDTO[] = [
      makeInboxItem({
        id: 'item-review',
        action_type: 'review',
        message_id: 'm-rev',
        message: makeMessage({
          id: 'm-rev',
          kind: 'review_request',
          content: 'Completed all unit tests.',
          links: ['https://github.com/org/repo/pull/1'],
        }),
      }),
      makeInboxItem({
        id: 'item-handover',
        action_type: 'accept_handover',
        message_id: 'm-ho',
        message: makeMessage({
          id: 'm-ho',
          kind: 'handover_request',
          content: 'Handing off for next sprint.',
        }),
      }),
    ];

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.includes('/api/v1/inbox/items/item-handover/accept-handover') && init?.method === 'POST') {
        return new Response(JSON.stringify({ task: makeTaskDetail('task-1', 'Card') }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.includes('/api/v1/inbox/items/item-review/reject') && init?.method === 'POST') {
        return new Response(JSON.stringify({ task: makeTaskDetail('task-1', 'Card') }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.includes('/messages')) {
        return new Response(JSON.stringify({ messages, my_pending_items: pendingItems }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.includes('/api/v1/tasks/task-1')) {
        return new Response(JSON.stringify({ task: makeTaskDetail('task-1', 'Card') }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ sessions: [], total_pending: 0, teams: [], projects: [] }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    useInboxStore.setState({ selectedTaskId: 'task-1' });
    renderWithQuery(<InboxPage me={makeMe()} />);

    await waitFor(() => {
      expect(screen.getByText('My recallable status update')).toBeInTheDocument();
    });

    // Exactly ONE Recall button (only for m-own-recallable)
    expect(screen.getAllByRole('button', { name: 'Recall' })).toHaveLength(1);
    expect(screen.getByText('This message was recalled.')).toBeInTheDocument();

    // Type composer draft, toggle mobile detail drawer open & closed -> draft MUST survive!
    const composer = screen.getByPlaceholderText(/Write a message or progress update/i);
    fireEvent.change(composer, { target: { value: 'Unsent mobile draft text' } });

    act(() => {
      useInboxStore.getState().setMobileDetailOpen(true);
    });
    await waitFor(() => {
      expect(screen.getByRole('dialog')).toBeInTheDocument();
    });
    act(() => {
      useInboxStore.getState().setMobileDetailOpen(false);
    });

    expect(
      (screen.getByPlaceholderText(/Write a message or progress update/i) as HTMLTextAreaElement)
        .value,
    ).toBe('Unsent mobile draft text');

    // Accept handover calls exact endpoint
    fireEvent.click(screen.getByRole('button', { name: 'Accept ownership' }));
    await waitFor(() => {
      expect(
        fetchSpy.mock.calls.some(
          ([u, init]) =>
            String(u).includes('/api/v1/inbox/items/item-handover/accept-handover') &&
            init?.method === 'POST',
        ),
      ).toBe(true);
    });

    // Reject review requires mandatory non-empty reason
    fireEvent.click(screen.getByRole('button', { name: 'Reject' }));
    const rejectReasonBox = await screen.findByLabelText(/Rejection reason/i);
    const submitRejectBtns = screen.getAllByRole('button', { name: 'Reject' });
    const modalSubmitReject = submitRejectBtns[submitRejectBtns.length - 1]!;
    expect(modalSubmitReject).toBeDisabled();

    fireEvent.change(rejectReasonBox, { target: { value: 'Missing edge case test' } });
    expect(modalSubmitReject).not.toBeDisabled();
    fireEvent.click(modalSubmitReject);

    await waitFor(() => {
      const rejectCall = fetchSpy.mock.calls.find(
        ([u, init]) =>
          String(u).includes('/api/v1/inbox/items/item-review/reject') && init?.method === 'POST',
      );
      expect(rejectCall).toBeDefined();
      expect(JSON.parse(String(rejectCall![1]!.body))).toEqual({
        reason: 'Missing edge case test',
      });
    });
  });

  it('builds SSE replay URL with last_event_id and revokes selection on task.access_revoked', () => {
    expect(buildSSEUrl(null)).toBe('/api/v1/events');
    expect(buildSSEUrl('42')).toBe('/api/v1/events?last_event_id=42');

    const qc = new QueryClient();
    useInboxStore.setState({ selectedTaskId: 'task-revoked' });
    useDraftStore.getState().setComposerDraft('task-revoked', { content: 'stale' });

    handleFlowSSEEvent('task.access_revoked', { task_id: 'task-revoked' }, qc);

    expect(useInboxStore.getState().selectedTaskId).toBeNull();
    expect(useDraftStore.getState().getComposerDraft('task-revoked')).toBeUndefined();
  });

  it('renders SessionPanel standalone with All/Any toggle when 2+ members are mentioned', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.includes('/messages')) {
        return new Response(JSON.stringify({ messages: [], my_pending_items: [] }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      if (url.includes('/projects/proj-1/members')) {
        return new Response(JSON.stringify({ members: [] }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ task: makeTaskDetail('task-1', 'Standalone') }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    renderWithQuery(<SessionPanel taskId="task-1" me={makeMe()} />);

    const mentionBtn = await screen.findByRole('button', { name: /@ Mention/i });
    fireEvent.click(mentionBtn);

    fireEvent.click(await screen.findByRole('button', { name: /Sam/i }));
    fireEvent.click(screen.getByRole('button', { name: /Release Bot/i }));

    // With 2+ mentions, All / Any segmented toggle appears
    expect(screen.getByRole('button', { name: 'All must handle' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Any one handles' })).toBeInTheDocument();
  });
});
