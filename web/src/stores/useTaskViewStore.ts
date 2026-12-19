import { create } from 'zustand';

export type TaskViewMode = 'kanban' | 'calendar' | 'gantt';
export type GanttGranularity = 'day' | 'week';
export type TaskDueFilter = '' | 'overdue' | 'today' | 'this_week' | 'future';
export type TaskRoleFilter = '' | 'owner' | 'creator' | 'participant' | 'observer' | 'admin_readonly';
export type TaskPriorityFilter = '' | 'P0' | 'P1' | 'P2' | 'P3';
export type TaskStatusKey =
  | 'unstarted'
  | 'in_progress'
  | 'pending_review'
  | 'paused'
  | 'completed'
  | 'cancelled';

const VIEW_STORAGE_KEY = 'flow_task_view';

function loadInitialView(): TaskViewMode {
  if (typeof window !== 'undefined') {
    try {
      const stored = window.localStorage.getItem(VIEW_STORAGE_KEY);
      if (stored === 'kanban' || stored === 'calendar' || stored === 'gantt') {
        return stored;
      }
    } catch {
      // ignore storage errors
    }
  }
  return 'kanban';
}

function getCurrentMonthKey(): string {
  const now = new Date();
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, '0');
  return `${y}-${m}`;
}

interface TaskViewState {
  view: TaskViewMode;
  ganttGranularity: GanttGranularity;
  calendarMonth: string; // YYYY-MM
  teamId: string;
  projectId: string;
  myRole: TaskRoleFilter;
  due: TaskDueFilter;
  priority: TaskPriorityFilter;
  memberId: string;
  searchQuery: string;
  selectedTaskId: string | null;
  mobileKanbanStatus: TaskStatusKey;
  completedLimit: number;
  cancelledLimit: number;

  setView: (view: TaskViewMode) => void;
  setGanttGranularity: (granularity: GanttGranularity) => void;
  setCalendarMonth: (month: string) => void;
  setTeamId: (teamId: string) => void;
  setProjectId: (projectId: string) => void;
  setMyRole: (role: TaskRoleFilter) => void;
  setDue: (due: TaskDueFilter) => void;
  setPriority: (priority: TaskPriorityFilter) => void;
  setMemberId: (memberId: string) => void;
  setSearchQuery: (q: string) => void;
  setSelectedTaskId: (taskId: string | null) => void;
  setMobileKanbanStatus: (status: TaskStatusKey) => void;
  loadMoreCompleted: () => void;
  loadMoreCancelled: () => void;
  resetFilters: () => void;
}

export const useTaskViewStore = create<TaskViewState>((set) => ({
  view: loadInitialView(),
  ganttGranularity: 'day',
  calendarMonth: getCurrentMonthKey(),
  teamId: '',
  projectId: '',
  myRole: '',
  due: '',
  priority: '',
  memberId: '',
  searchQuery: '',
  selectedTaskId: null,
  mobileKanbanStatus: 'in_progress',
  completedLimit: 5,
  cancelledLimit: 5,

  setView: (view) => {
    try {
      window.localStorage.setItem(VIEW_STORAGE_KEY, view);
    } catch {
      // ignore
    }
    set({ view });
  },

  setGanttGranularity: (ganttGranularity) => set({ ganttGranularity }),
  setCalendarMonth: (calendarMonth) => set({ calendarMonth }),
  setTeamId: (teamId) =>
    set({
      teamId,
      projectId: '',
      completedLimit: 5,
      cancelledLimit: 5,
    }),
  setProjectId: (projectId) =>
    set({
      projectId,
      completedLimit: 5,
      cancelledLimit: 5,
    }),
  setMyRole: (myRole) => set({ myRole, completedLimit: 5, cancelledLimit: 5 }),
  setDue: (due) => set({ due, completedLimit: 5, cancelledLimit: 5 }),
  setPriority: (priority) => set({ priority, completedLimit: 5, cancelledLimit: 5 }),
  setMemberId: (memberId) => set({ memberId, completedLimit: 5, cancelledLimit: 5 }),
  setSearchQuery: (searchQuery) => set({ searchQuery }),
  setSelectedTaskId: (selectedTaskId) => set({ selectedTaskId }),
  setMobileKanbanStatus: (mobileKanbanStatus) => set({ mobileKanbanStatus }),
  loadMoreCompleted: () => set((s) => ({ completedLimit: s.completedLimit + 10 })),
  loadMoreCancelled: () => set((s) => ({ cancelledLimit: s.cancelledLimit + 10 })),
  resetFilters: () =>
    set({
      teamId: '',
      projectId: '',
      myRole: '',
      due: '',
      priority: '',
      memberId: '',
      completedLimit: 5,
      cancelledLimit: 5,
    }),
}));
