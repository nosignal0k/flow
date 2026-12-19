import { useEffect } from 'react';
import { type QueryClient, useQueryClient } from '@tanstack/react-query';
import { queryKeys } from '@/api/queries';
import { useDraftStore } from '@/stores/useDraftStore';
import { useInboxStore } from '@/stores/useInboxStore';
import { useTaskViewStore } from '@/stores/useTaskViewStore';

export type FlowSSEEventName =
  | 'inbox.changed'
  | 'session.message_created'
  | 'session.message_recalled'
  | 'session.item_superseded'
  | 'task.updated'
  | 'task.access_revoked'
  | 'resync_required';

export interface FlowSSEPayload {
  type?: string;
  task_id?: string;
  message_id?: string;
  item_id?: string;
  seq?: number;
  resolved_by_name?: string;
}

const KNOWN_EVENTS: FlowSSEEventName[] = [
  'inbox.changed',
  'session.message_created',
  'session.message_recalled',
  'session.item_superseded',
  'task.updated',
  'task.access_revoked',
  'resync_required',
];

/**
 * Pure dispatcher for incoming SSE events so live Query invalidation and
 * concurrent draft-protection updates are easy to unit-test deterministically.
 */
export function handleFlowSSEEvent(
  eventName: FlowSSEEventName,
  payload: FlowSSEPayload,
  queryClient: QueryClient,
): void {
  const taskId = payload.task_id;

  switch (eventName) {
    case 'inbox.changed':
      void queryClient.invalidateQueries({ queryKey: ['inbox'] });
      break;

    case 'session.message_created':
    case 'session.message_recalled':
      if (taskId) {
        void queryClient.invalidateQueries({ queryKey: queryKeys.taskMessages(taskId) });
      }
      void queryClient.invalidateQueries({ queryKey: ['inbox'] });
      break;

    case 'session.item_superseded':
      // Mark draft superseded synchronously BEFORE inbox refetches so auto-advance is intercepted.
      if (taskId && payload.message_id && payload.resolved_by_name) {
        useDraftStore
          .getState()
          .markSuperseded(taskId, payload.message_id, payload.resolved_by_name, payload.item_id);
      }
      if (taskId) {
        void queryClient.invalidateQueries({ queryKey: queryKeys.taskMessages(taskId) });
      }
      void queryClient.invalidateQueries({ queryKey: ['inbox'] });
      break;

    case 'task.updated':
      if (taskId) {
        void queryClient.invalidateQueries({ queryKey: queryKeys.taskDetail(taskId) });
      }
      void queryClient.invalidateQueries({ queryKey: ['tasks'] });
      void queryClient.invalidateQueries({ queryKey: ['inbox'] });
      break;

    case 'task.access_revoked':
      if (taskId) {
        queryClient.removeQueries({ queryKey: queryKeys.taskDetail(taskId) });
        queryClient.removeQueries({ queryKey: queryKeys.taskMessages(taskId) });
        useDraftStore.getState().clearAllDraftsForTask(taskId);
        if (useInboxStore.getState().selectedTaskId === taskId) {
          useInboxStore.getState().setSelectedTaskId(null);
        }
        if (useTaskViewStore.getState().selectedTaskId === taskId) {
          useTaskViewStore.getState().setSelectedTaskId(null);
        }
      }
      void queryClient.invalidateQueries({ queryKey: ['tasks'] });
      void queryClient.invalidateQueries({ queryKey: ['inbox'] });
      break;

    case 'resync_required':
      void queryClient.invalidateQueries({ queryKey: ['inbox'] });
      void queryClient.invalidateQueries({ queryKey: ['tasks'] });
      break;
  }
}

export function buildSSEUrl(lastEventId: string | null): string {
  if (!lastEventId) {
    return '/api/v1/events';
  }
  return `/api/v1/events?last_event_id=${encodeURIComponent(lastEventId)}`;
}

/**
 * Connects to `/api/v1/events` with cookie credentials and exponential backoff reconnection
 * carrying `last_event_id` for replay.
 */
export function useFlowSSE(enabled: boolean): void {
  const queryClient = useQueryClient();

  useEffect(() => {
    if (!enabled || typeof window === 'undefined' || typeof EventSource === 'undefined') {
      return;
    }

    let closed = false;
    let source: EventSource | null = null;
    let reconnectTimer: number | null = null;
    let retryAttempt = 0;
    let lastEventId: string | null = null;

    const setStatus = useInboxStore.getState().setSseStatus;

    function connect() {
      if (closed) return;
      setStatus(retryAttempt === 0 ? 'connecting' : 'reconnecting');

      const es = new EventSource(buildSSEUrl(lastEventId), { withCredentials: true });
      source = es;

      es.onopen = () => {
        retryAttempt = 0;
        setStatus('connected');
      };

      for (const evtName of KNOWN_EVENTS) {
        es.addEventListener(evtName, (raw) => {
          const messageEvent = raw as MessageEvent<string>;
          if (messageEvent.lastEventId) {
            lastEventId = messageEvent.lastEventId;
          }
          let parsed: FlowSSEPayload = {};
          if (messageEvent.data) {
            try {
              parsed = JSON.parse(messageEvent.data) as FlowSSEPayload;
            } catch {
              parsed = {};
            }
          }
          handleFlowSSEEvent(evtName, parsed, queryClient);
        });
      }

      es.onerror = () => {
        es.close();
        if (closed) return;
        setStatus('reconnecting');
        const delayMs = Math.min(1000 * 2 ** retryAttempt, 15_000);
        retryAttempt += 1;
        reconnectTimer = window.setTimeout(connect, delayMs);
      };
    }

    connect();

    return () => {
      closed = true;
      if (reconnectTimer !== null) {
        window.clearTimeout(reconnectTimer);
      }
      source?.close();
    };
  }, [enabled, queryClient]);
}
