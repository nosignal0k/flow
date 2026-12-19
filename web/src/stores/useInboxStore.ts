import { create } from 'zustand';
import type { InboxSortParam } from '@/api/types';

export type SSEConnectionStatus = 'connecting' | 'connected' | 'reconnecting';

interface InboxState {
  sort: InboxSortParam;
  teamId: string;
  projectId: string;
  selectedTaskId: string | null;
  mobileDetailOpen: boolean;
  sseStatus: SSEConnectionStatus;

  setSort: (sort: InboxSortParam) => void;
  setTeamId: (teamId: string) => void;
  setProjectId: (projectId: string) => void;
  setSelectedTaskId: (taskId: string | null) => void;
  setMobileDetailOpen: (open: boolean) => void;
  setSseStatus: (status: SSEConnectionStatus) => void;
  resetFilters: () => void;
}

export const useInboxStore = create<InboxState>((set) => ({
  sort: 'ddl',
  teamId: '',
  projectId: '',
  selectedTaskId: null,
  mobileDetailOpen: false,
  sseStatus: 'connecting',

  setSort: (sort) => set({ sort }),
  setTeamId: (teamId) => set({ teamId, projectId: '' }),
  setProjectId: (projectId) => set({ projectId }),
  setSelectedTaskId: (selectedTaskId) => set({ selectedTaskId, mobileDetailOpen: false }),
  setMobileDetailOpen: (mobileDetailOpen) => set({ mobileDetailOpen }),
  setSseStatus: (sseStatus) => set({ sseStatus }),
  resetFilters: () => set({ teamId: '', projectId: '' }),
}));
