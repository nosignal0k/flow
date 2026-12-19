import { create } from 'zustand';

interface DraftEntry {
  content: string;
  supersededByName?: string;
  updatedAt: number;
}

interface DraftState {
  drafts: Record<string, DraftEntry>;
  setDraft: (taskId: string, parentMessageId: string, content: string) => void;
  markSuperseded: (taskId: string, parentMessageId: string, resolvedByName: string) => void;
  clearDraft: (taskId: string, parentMessageId: string) => void;
  getDraft: (taskId: string, parentMessageId: string) => DraftEntry | undefined;
}

export function buildDraftKey(taskId: string, parentMessageId: string): string {
  return `${taskId}:${parentMessageId}`;
}

export const useDraftStore = create<DraftState>((set, get) => ({
  drafts: {},

  setDraft: (taskId, parentMessageId, content) => {
    const key = buildDraftKey(taskId, parentMessageId);
    set((state) => {
      const existing = state.drafts[key];
      if (!content && !existing?.supersededByName) {
        const next = { ...state.drafts };
        delete next[key];
        return { drafts: next };
      }
      return {
        drafts: {
          ...state.drafts,
          [key]: {
            content,
            supersededByName: existing?.supersededByName,
            updatedAt: Date.now(),
          },
        },
      };
    });
  },

  markSuperseded: (taskId, parentMessageId, resolvedByName) => {
    const key = buildDraftKey(taskId, parentMessageId);
    set((state) => {
      const existing = state.drafts[key];
      if (!existing || existing.content.trim().length === 0) {
        return state;
      }
      return {
        drafts: {
          ...state.drafts,
          [key]: {
            ...existing,
            supersededByName: resolvedByName,
          },
        },
      };
    });
  },

  clearDraft: (taskId, parentMessageId) => {
    const key = buildDraftKey(taskId, parentMessageId);
    set((state) => {
      const next = { ...state.drafts };
      delete next[key];
      return { drafts: next };
    });
  },

  getDraft: (taskId, parentMessageId) => {
    return get().drafts[buildDraftKey(taskId, parentMessageId)];
  },
}));
