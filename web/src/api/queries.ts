import { useQuery } from '@tanstack/react-query';
import { isApiError } from '@/api/client';
import { api } from '@/api/endpoints';
import type {
  AccountKind,
  AccountStatus,
  InboxSortParam,
  ListTasksParams,
  TimelineTasksParams,
} from '@/api/types';

export const queryKeys = {
  setupStatus: ['setup', 'status'] as const,
  authProviders: ['auth', 'providers'] as const,
  me: ['auth', 'me'] as const,
  invites: ['admin', 'invites'] as const,
  inviteValidation: (token: string) => ['invites', 'validate', token] as const,
  accounts: (filters?: { kind?: AccountKind; status?: AccountStatus; q?: string }) =>
    ['accounts', filters ?? {}] as const,
  myTokens: ['auth', 'me', 'tokens'] as const,
  agents: (mine?: boolean) => ['agents', { mine }] as const,
  agentTokens: (agentId: string) => ['agents', agentId, 'tokens'] as const,
  teams: ['teams'] as const,
  teamMembers: (teamId: string) => ['teams', teamId, 'members'] as const,
  projects: (teamId?: string) => ['projects', { teamId: teamId ?? 'all' }] as const,
  projectMembers: (projectId: string) => ['projects', projectId, 'members'] as const,
  auditLogs: (limit: number, offset: number) => ['admin', 'audit-logs', { limit, offset }] as const,
  tasks: (params?: ListTasksParams) => ['tasks', 'list', params ?? {}] as const,
  taskSearch: (params: { q: string; team_id?: string; project_id?: string }) =>
    ['tasks', 'search', params] as const,
  taskTimeline: (params?: TimelineTasksParams) => ['tasks', 'timeline', params ?? {}] as const,
  taskDetail: (taskId: string) => ['tasks', 'detail', taskId] as const,
  taskMessages: (taskId: string) => ['tasks', 'messages', taskId] as const,
  inbox: (params?: { sort?: InboxSortParam; team_id?: string; project_id?: string }) =>
    ['inbox', params ?? {}] as const,
  webhooks: (accountId?: string) => ['webhooks', { accountId: accountId ?? 'all' }] as const,
  webhookDeliveries: (webhookId: string) => ['webhooks', webhookId, 'deliveries'] as const,
  backupSummary: ['admin', 'backup', 'summary'] as const,
};

export function useSetupStatus() {
  return useQuery({
    queryKey: queryKeys.setupStatus,
    queryFn: () => api.getSetupStatus(),
    staleTime: 30_000,
    retry: (failureCount, error) => {
      if (isApiError(error) && error.status >= 400 && error.status < 500) {
        return false;
      }
      return failureCount < 1;
    },
  });
}

export function useMe(enabled = true) {
  return useQuery({
    queryKey: queryKeys.me,
    queryFn: () => api.getMe(),
    enabled,
    staleTime: 30_000,
    retry: (failureCount, error) => {
      if (isApiError(error) && (error.status === 401 || error.status === 403)) {
        return false;
      }
      return failureCount < 1;
    },
  });
}
