import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type {
  AllowedActionsDTO,
  AuthMeResponse,
  SessionMessageDTO,
  TaskDetailDTO,
  TaskSummaryDTO,
  TimelineTaskDTO,
} from '@/api/types';
import { TaskCalendarView } from '@/features/tasks/TaskCalendarView';
import { TaskCard } from '@/features/tasks/TaskCard';
import { TaskDetailDrawer } from '@/features/tasks/TaskDetailDrawer';
import { TaskGanttView } from '@/features/tasks/TaskGanttView';
import { TaskKanbanView } from '@/features/tasks/TaskKanbanView';
import { TasksPage } from '@/features/tasks/TasksPage';
import { clipTaskToDateRange, computeGanttViewport } from '@/features/tasks/scheduleMath';
import i18n from '@/i18n';
import { useTaskViewStore } from '@/stores/useTaskViewStore';

function makeTask(overrides: Partial<TaskSummaryDTO> = {}): TaskSummaryDTO {
  return {
    id: 'task-1',
    team_id: 'team-1',
    team_name: 'Core',
    team_timezone: 'Asia/Shanghai',
    project_id: 'proj-1',
    project_name: 'Flow v1',
    title: 'Implement schedule segments',
    priority: 'P1',
    status: 'in_progress',
    paused_from_status: null,
    planned_start_date: '2026-12-10',
    planned_due_date: '2026-12-18',
    start_locked: true,
    team_today: '2026-12-15',
    days_remaining: 3,
    overdue_days: 0,
    creator_id: 'acc-1',
    creator_name: 'Alex',
    owner_id: 'acc-1',
    owner_name: 'Alex',
    viewer_role: 'owner',
    viewer_roles: ['creator', 'owner'],
    card_color: 'red',
    dual_badge: true,
    completed_at: null,
    cancelled_at: null,
    created_at: '2026-12-10T01:00:00Z',
    updated_at: '2026-12-15T01:00:00Z',
    ...overrides,
  };
}

function makeActions(overrides: Partial<AllowedActionsDTO> = {}): AllowedActionsDTO {
  return {
    edit_core: false,
    edit_start_date_any: false,
    edit_start_date_earlier: false,
    manage_checklist: false,
    edit_custom_fields: false,
    manage_members: false,
    direct_complete: false,
    pause: false,
    resume: false,
    cancel: false,
    request_review: false,
    review: false,
    request_handover: false,
    ...overrides,
  };
}

function makeMe(): AuthMeResponse {
  return {
    account: {
      id: 'acc-1',
      kind: 'human',
      username: 'alex',
      display_name: 'Alex',
      email: 'alex@flow.local',
      is_global_admin: true,
      status: 'active',
      locale: 'en-US',
      theme: 'light',
      has_password: true,
      created_at: '2026-12-01T00:00:00Z',
    },
    oauth_identities: [],
    admin_team_ids: ['team-1'],
    admin_project_ids: ['proj-1'],
  };
}

function renderWithQuery(ui: React.ReactElement) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>{ui}</MemoryRouter>
    </QueryClientProvider>,
  );
}

describe('M2 TaskCard role colors and 4-field minimal face', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en-US');
  });

  it('renders owner red with dual Creator & Owner badge and overdue status', () => {
    const onClick = vi.fn();
    const task = makeTask({
      viewer_role: 'owner',
      card_color: 'red',
      dual_badge: true,
      days_remaining: 0,
      overdue_days: 4,
    });

    const { container } = render(<TaskCard task={task} onClick={onClick} />);
    const cardBtn = container.querySelector('button')!;

    expect(cardBtn).toHaveAttribute('data-viewer-role', 'owner');
    expect(cardBtn).toHaveAttribute('data-card-color', 'red');
    expect(screen.getByText('P1')).toBeInTheDocument();
    expect(screen.getByText('In Progress')).toBeInTheDocument();
    expect(screen.getByText('Creator & Owner')).toBeInTheDocument();
    expect(screen.getByText('Implement schedule segments')).toBeInTheDocument();
    expect(screen.getByText('Overdue 4d')).toBeInTheDocument();

    fireEvent.click(cardBtn);
    expect(onClick).toHaveBeenCalledWith('task-1');
  });

  it('renders admin_readonly grey card with read-only tag and distinct role colors', () => {
    const roles = [
      { viewer_role: 'creator' as const, card_color: 'green' as const },
      { viewer_role: 'participant' as const, card_color: 'amber' as const },
      { viewer_role: 'observer' as const, card_color: 'blue' as const },
      { viewer_role: 'admin_readonly' as const, card_color: 'gray' as const },
    ];

    for (const r of roles) {
      const { container, unmount } = render(
        <TaskCard
          task={makeTask({
            viewer_role: r.viewer_role,
            card_color: r.card_color,
            dual_badge: false,
          })}
          onClick={() => {}}
        />,
      );
      const btn = container.querySelector('button')!;
      expect(btn).toHaveAttribute('data-viewer-role', r.viewer_role);
      expect(btn).toHaveAttribute('data-card-color', r.card_color);
      if (r.viewer_role === 'admin_readonly') {
        expect(screen.getByText('Read-only')).toBeInTheDocument();
      }
      unmount();
    }
  });
});

describe('M2 Calendar & Gantt schedule math and multi-segment rendering', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en-US');
    useTaskViewStore.setState({
      view: 'gantt',
      calendarMonth: '2026-12',
      teamId: '',
      projectId: '',
      myRole: '',
      due: '',
      priority: '',
      memberId: '',
      searchQuery: '',
      selectedTaskId: null,
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  const overduePausedTimelineItem: TimelineTaskDTO = {
    task: makeTask({
      id: 'task-tl-1',
      title: 'Migrate DB cluster',
      status: 'in_progress',
      planned_start_date: '2026-12-07',
      planned_due_date: '2026-12-12',
      team_today: '2026-12-15',
      overdue_days: 3,
      days_remaining: 0,
    }),
    start_date: '2026-12-07',
    end_date: '2026-12-15',
    original_due_date: '2026-12-12',
    is_overdue: true,
    overdue_days: 3,
    segments: [
      { start: '2026-12-07', end: '2026-12-08', color: 'red' },
      { start: '2026-12-09', end: '2026-12-10', color: 'gray' },
      { start: '2026-12-11', end: '2026-12-15', color: 'red' },
    ],
    pause_intervals: [
      {
        id: 'pi-1',
        paused_at: '2026-12-09T02:00:00Z',
        paused_date: '2026-12-09',
        resumed_at: '2026-12-10T10:00:00Z',
        resumed_date: '2026-12-10',
      },
    ],
  };

  it('clips multi-segment spans and computes original DDL tick marker column accurately', () => {
    const clipped = clipTaskToDateRange(overduePausedTimelineItem, '2026-12-07', '2026-12-13');
    expect(clipped).not.toBeNull();
    expect(clipped!.startCol).toBe(0);
    expect(clipped!.spanCols).toBe(7);
    expect(clipped!.continuesLeft).toBe(false);
    expect(clipped!.continuesRight).toBe(true);
    expect(clipped!.ddlMarkerCol).toBe(5); // Dec 12 is index 5 from Dec 7
    expect(clipped!.segments.map((s) => s.color)).toEqual(['red', 'gray', 'red']);

    const vp = computeGanttViewport([overduePausedTimelineItem], '2026-12-15');
    expect(vp.todayIndex).not.toBeNull();
  });

  it('renders blue, hatched-gray, and overdue-red segments with DDL tick marker in Gantt and Calendar', async () => {
    const normalItem: TimelineTaskDTO = {
      task: makeTask({
        id: 'task-tl-2',
        title: 'Write OpenAPI docs',
        planned_start_date: '2026-12-14',
        planned_due_date: '2026-12-18',
        team_today: '2026-12-15',
      }),
      start_date: '2026-12-14',
      end_date: '2026-12-18',
      original_due_date: '2026-12-18',
      is_overdue: false,
      overdue_days: 0,
      segments: [{ start: '2026-12-14', end: '2026-12-18', color: 'blue' }],
      pause_intervals: [],
    };

    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ items: [overduePausedTimelineItem, normalItem] }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      }),
    );

    const { container, unmount } = renderWithQuery(<TaskGanttView />);
    await waitFor(() => {
      expect(container.querySelector('[data-gantt-task="task-tl-1"]')).toBeInTheDocument();
    });
    expect(container.querySelector('[data-segment-color="blue"]')).toBeInTheDocument();
    expect(container.querySelector('[data-segment-color="gray"]')).toHaveClass(
      'bg-schedule-paused-hatch',
    );
    expect(container.querySelector('[data-segment-color="red"]')).toBeInTheDocument();
    expect(container.querySelector('[data-ddl-marker="2026-12-12"]')).toBeInTheDocument();
    expect(screen.getByText('+3d')).toBeInTheDocument();
    unmount();

    // Also verify Calendar renders the exact same multi-segment semantics
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      new Response(JSON.stringify({ items: [overduePausedTimelineItem, normalItem] }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      }),
    );

    const cal = renderWithQuery(<TaskCalendarView />);
    await waitFor(() => {
      expect(cal.container.querySelector('[data-calendar-task="task-tl-1"]')).toBeInTheDocument();
    });
    expect(cal.container.querySelector('[data-segment-color="gray"]')).toHaveClass(
      'bg-schedule-paused-hatch',
    );
    expect(cal.container.querySelector('[data-ddl-marker="2026-12-12"]')).toBeInTheDocument();
  });
});

describe('M2 Kanban pagination, Fuzzy Search, and Card Detail Drawer', () => {
  beforeEach(async () => {
    await i18n.changeLanguage('en-US');
    useTaskViewStore.setState({
      view: 'kanban',
      completedLimit: 5,
      cancelledLimit: 5,
      searchQuery: '',
      selectedTaskId: null,
      teamId: '',
      projectId: '',
      myRole: '',
      due: '',
      priority: '',
      memberId: '',
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('paginates Kanban completed history with More (+10)', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async () => {
      return new Response(
        JSON.stringify({
          columns: {
            unstarted: { items: [], total: 0, has_more: false },
            in_progress: { items: [makeTask()], total: 1, has_more: false },
            pending_review: { items: [], total: 0, has_more: false },
            paused: { items: [], total: 0, has_more: false },
            completed: {
              items: [makeTask({ id: 'done-1', status: 'completed', title: 'Archived Fix' })],
              total: 12,
              has_more: true,
            },
            cancelled: { items: [], total: 0, has_more: false },
          },
        }),
        { status: 200, headers: { 'content-type': 'application/json' } },
      );
    });

    renderWithQuery(<TaskKanbanView />);

    await waitFor(() => {
      expect(screen.getAllByText('More (+10)').length).toBeGreaterThan(0);
    });
    expect(screen.getAllByText('11 remaining').length).toBeGreaterThan(0);

    fireEvent.click(screen.getAllByRole('button', { name: /More \(\+10\)/i })[0]!);

    await waitFor(() => {
      const urls = fetchSpy.mock.calls.map(([input]) => String(input));
      expect(urls.some((u) => u.includes('completed_limit=15'))).toBe(true);
    });
  });

  it('surfaces archived completed cards in independent fuzzy search ignoring active Team/Project filters', async () => {
    useTaskViewStore.setState({ teamId: 'team-filtered', projectId: 'proj-filtered' });

    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.includes('/api/v1/tasks/search')) {
        return new Response(
          JSON.stringify({
            items: [
              makeTask({
                id: 'hist-1',
                status: 'completed',
                title: 'Legacy Migration Archive',
              }),
            ],
            total: 1,
          }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      if (url.includes('/api/v1/tasks')) {
        return new Response(
          JSON.stringify({
            columns: {
              unstarted: { items: [], total: 0, has_more: false },
              in_progress: { items: [], total: 0, has_more: false },
              pending_review: { items: [], total: 0, has_more: false },
              paused: { items: [], total: 0, has_more: false },
              completed: { items: [], total: 0, has_more: false },
              cancelled: { items: [], total: 0, has_more: false },
            },
          }),
          { status: 200, headers: { 'content-type': 'application/json' } },
        );
      }
      return new Response(JSON.stringify({ teams: [], projects: [], accounts: [] }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    renderWithQuery(<TasksPage me={makeMe()} />);

    const searchInput = screen.getByPlaceholderText(/Search cards by title/i);
    fireEvent.change(searchInput, { target: { value: 'Migration' } });

    await waitFor(() => {
      expect(screen.getByText('Legacy Migration Archive')).toBeInTheDocument();
      expect(screen.getByText('Archived history')).toBeInTheDocument();
    });

    const searchUrls = fetchSpy.mock.calls
      .map(([input]) => String(input))
      .filter((u) => u.includes('/api/v1/tasks/search'));
    expect(searchUrls.length).toBeGreaterThan(0);
    for (const u of searchUrls) {
      expect(u).not.toContain('team_id=');
      expect(u).not.toContain('project_id=');
    }
  });

  it('enforces admin_readonly in TaskDetailDrawer and renders bilingual system_event audit snapshots', async () => {
    const detail: TaskDetailDTO = {
      ...makeTask({
        viewer_role: 'admin_readonly',
        viewer_roles: [],
        card_color: 'gray',
        dual_badge: false,
      }),
      goal: 'Deliver **clean** [spec](https://example.com) and ignore [bad](javascript:alert(1)).',
      acceptance_criteria: '- All tests pass',
      custom_fields: [{ key: 'Release', value: 'v1.0' }],
      checklist: [
        {
          id: 'chk-1',
          task_id: 'task-1',
          title: 'Verify migrations',
          checked: true,
          position: 1,
          updated_by: 'acc-1',
          updated_at: '2026-12-15T01:00:00Z',
        },
      ],
      members: [
        {
          account_id: 'acc-1',
          username: 'alex',
          display_name: 'Alex',
          kind: 'human',
          status: 'active',
          roles: ['creator', 'owner'],
          joined_at: '2026-12-10T01:00:00Z',
        },
      ],
      pause_intervals: [],
      allowed_actions: makeActions(),
    };

    const messages: SessionMessageDTO[] = [
      {
        id: 'm-1',
        task_id: 'task-1',
        seq: 1,
        kind: 'system_event',
        reply_mode: 'none',
        content: '',
        links: [],
        mentions: [],
        event_type: 'task.due_date_changed',
        event_payload: { from: '2026-12-18', to: '2026-12-22' },
        sender_id: 'acc-bot',
        sender_name_snapshot: 'Release Bot (Former)',
        sender_kind_snapshot: 'agent',
        sender_role_snapshot: 'creator',
        created_at: '2026-12-15T02:00:00Z',
      },
      {
        id: 'm-2',
        task_id: 'task-1',
        seq: 2,
        kind: 'assignment_notice',
        reply_mode: 'none',
        content: '',
        links: [],
        mentions: [{ account_id: 'acc-2', name_snapshot: 'Taylor' }],
        event_type: null,
        event_payload: null,
        sender_id: 'acc-1',
        sender_name_snapshot: 'Alex',
        sender_kind_snapshot: 'human',
        sender_role_snapshot: 'creator',
        created_at: '2026-12-15T02:05:00Z',
      },
      {
        id: 'm-3',
        task_id: 'task-1',
        seq: 3,
        kind: 'plain',
        reply_mode: 'none',
        content: 'Sensitive retracted note',
        links: [],
        mentions: [],
        event_type: null,
        event_payload: null,
        sender_id: 'acc-1',
        sender_name_snapshot: 'Alex',
        sender_kind_snapshot: 'human',
        sender_role_snapshot: 'creator',
        recalled_at: '2026-12-15T02:06:00Z',
        created_at: '2026-12-15T02:05:30Z',
      },
    ];

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.includes('/messages')) {
        return new Response(JSON.stringify({ messages }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ task: detail }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    renderWithQuery(<TaskDetailDrawer taskId="task-1" onClose={() => {}} />);

    await waitFor(() => {
      expect(screen.getByText(/grey-card read-only mode/i)).toBeInTheDocument();
    });

    // Zero mutating action buttons in admin_readonly mode
    expect(screen.queryByRole('button', { name: 'Edit details' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Pause' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Cancel task' })).not.toBeInTheDocument();

    // SafeMarkdown rendered clean link and neutralized javascript: link
    expect(screen.getByRole('link', { name: 'spec' })).toHaveAttribute('href', 'https://example.com/');
    expect(screen.queryByRole('link', { name: 'bad' })).toBeNull();

    // Audit timeline renders structured system_event, assignment_notice with mentions, and recalled placeholder
    expect(screen.getByText('Release Bot (Former)')).toBeInTheDocument();
    expect(
      screen.getByText('Release Bot (Former) changed deadline from 2026-12-18 to 2026-12-22.'),
    ).toBeInTheDocument();
    expect(
      screen.getByText('Assigned this task to @Taylor (awaiting acknowledgment).'),
    ).toBeInTheDocument();
    expect(screen.getByText('This message was recalled.')).toBeInTheDocument();
    expect(screen.queryByText('Sensitive retracted note')).not.toBeInTheDocument();
  });

  it('shows advance-only start date control for Owner/Participant on unstarted task', async () => {
    const unstartedDetail: TaskDetailDTO = {
      ...makeTask({
        status: 'unstarted',
        start_locked: false,
        planned_start_date: '2026-12-20',
        planned_due_date: '2026-12-28',
        viewer_role: 'participant',
        viewer_roles: ['participant'],
        card_color: 'amber',
        dual_badge: false,
      }),
      goal: 'Prepare release checklist',
      acceptance_criteria: '',
      custom_fields: [],
      checklist: [],
      members: [],
      pause_intervals: [],
      allowed_actions: makeActions({
        edit_start_date_earlier: true,
        manage_checklist: true,
        edit_custom_fields: true,
      }),
    };

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      if (url.includes('/messages')) {
        return new Response(JSON.stringify({ messages: [] }), {
          status: 200,
          headers: { 'content-type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ task: unstartedDetail }), {
        status: 200,
        headers: { 'content-type': 'application/json' },
      });
    });

    renderWithQuery(<TaskDetailDrawer taskId="task-1" onClose={() => {}} />);

    await waitFor(() => {
      expect(screen.getByRole('button', { name: 'Move start earlier' })).toBeInTheDocument();
    });

    // Participant cannot edit core details or pause/cancel
    expect(screen.queryByRole('button', { name: 'Edit details' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Pause' })).not.toBeInTheDocument();

    // Clicking "Move start earlier" opens a date input capped at current planned_start_date
    fireEvent.click(screen.getByRole('button', { name: 'Move start earlier' }));
    const dateInput = document.querySelector('input[type="date"]') as HTMLInputElement;
    expect(dateInput).not.toBeNull();
    expect(dateInput.max).toBe('2026-12-20');
  });
});
