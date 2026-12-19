import { create } from 'zustand';

export interface ReplyDraftEntry {
  taskId: string;
  parentMessageId: string;
  itemId?: string;
  content: string;
  links: string[];
  supersededByName?: string;
  updatedAt: number;
}

export interface ComposerDraftEntry {
  content: string;
  mentionIds: string[];
  replyMode: 'all' | 'any';
  links: string[];
  updatedAt: number;
}

interface DraftState {
  // Keyed by `${taskId}:${parentMessageId}` for per-item inline reply boxes
  drafts: Record<string, ReplyDraftEntry>;
  // Keyed by `taskId` for the bottom session composer
  composerDrafts: Record<string, ComposerDraftEntry>;

  setDraft: (
    taskId: string,
    parentMessageId: string,
    content: string,
    links?: string[],
    itemId?: string,
  ) => void;
  markSuperseded: (
    taskId: string,
    parentMessageId: string,
    resolvedByName: string,
    itemId?: string,
  ) => void;
  clearDraft: (taskId: string, parentMessageId: string) => void;
  getDraft: (taskId: string, parentMessageId: string) => ReplyDraftEntry | undefined;

  setComposerDraft: (taskId: string, patch: Partial<ComposerDraftEntry>) => void;
  clearComposerDraft: (taskId: string) => void;
  getComposerDraft: (taskId: string) => ComposerDraftEntry | undefined;

  hasActiveDraftForTask: (taskId: string) => boolean;
  getSupersededDraftsForTask: (taskId: string) => ReplyDraftEntry[];
  clearAllDraftsForTask: (taskId: string) => void;
}

export function buildDraftKey(taskId: string, parentMessageId: string): string {
  return `${taskId}:${parentMessageId}`;
}

export const EMPTY_COMPOSER_DRAFT: ComposerDraftEntry = {
  content: '',
  mentionIds: [],
  replyMode: 'all',
  links: [],
  updatedAt: 0,
};

export const useDraftStore = create<DraftState>((set, get) => ({
  drafts: {},
  composerDrafts: {},

  setDraft: (taskId, parentMessageId, content, links, itemId) => {
    const key = buildDraftKey(taskId, parentMessageId);
    set((state) => {
      const existing = state.drafts[key];
      const nextLinks = links ?? existing?.links ?? [];
      const nextItemId = itemId ?? existing?.itemId;
      if (!content && nextLinks.length === 0 && !existing?.supersededByName) {
        const next = { ...state.drafts };
        delete next[key];
        return { drafts: next };
      }
      return {
        drafts: {
          ...state.drafts,
          [key]: {
            taskId,
            parentMessageId,
            itemId: nextItemId,
            content,
            links: nextLinks,
            supersededByName: existing?.supersededByName,
            updatedAt: Date.now(),
          },
        },
      };
    });
  },

  markSuperseded: (taskId, parentMessageId, resolvedByName, itemId) => {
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
            itemId: itemId ?? existing.itemId,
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

  setComposerDraft: (taskId, patch) => {
    set((state) => {
      const existing = state.composerDrafts[taskId] ?? EMPTY_COMPOSER_DRAFT;
      const merged: ComposerDraftEntry = {
        content: patch.content !== undefined ? patch.content : existing.content,
        mentionIds: patch.mentionIds !== undefined ? patch.mentionIds : existing.mentionIds,
        replyMode: patch.replyMode !== undefined ? patch.replyMode : existing.replyMode,
        links: patch.links !== undefined ? patch.links : existing.links,
        updatedAt: Date.now(),
      };
      if (
        merged.content.length === 0 &&
        merged.mentionIds.length === 0 &&
        merged.links.length === 0
      ) {
        const next = { ...state.composerDrafts };
        delete next[taskId];
        return { composerDrafts: next };
      }
      return {
        composerDrafts: {
          ...state.composerDrafts,
          [taskId]: merged,
        },
      };
    });
  },

  clearComposerDraft: (taskId) => {
    set((state) => {
      const next = { ...state.composerDrafts };
      delete next[taskId];
      return { composerDrafts: next };
    });
  },

  getComposerDraft: (taskId) => {
    return get().composerDrafts[taskId];
  },

  hasActiveDraftForTask: (taskId) => {
    const state = get();
    const composer = state.composerDrafts[taskId];
    if (composer && composer.content.trim().length > 0) {
      return true;
    }
    const prefix = `${taskId}:`;
    for (const [key, entry] of Object.entries(state.drafts)) {
      if (key.startsWith(prefix) && entry.content.trim().length > 0) {
        return true;
      }
    }
    return false;
  },

  getSupersededDraftsForTask: (taskId) => {
    const state = get();
    const prefix = `${taskId}:`;
    return Object.entries(state.drafts)
      .filter(([key, entry]) => key.startsWith(prefix) && Boolean(entry.supersededByName))
      .map(([, entry]) => entry);
  },

  clearAllDraftsForTask: (taskId) => {
    set((state) => {
      const nextDrafts: Record<string, ReplyDraftEntry> = {};
      const prefix = `${taskId}:`;
      for (const [key, entry] of Object.entries(state.drafts)) {
        if (!key.startsWith(prefix)) {
          nextDrafts[key] = entry;
        }
      }
      const nextComposer = { ...state.composerDrafts };
      delete nextComposer[taskId];
      return { drafts: nextDrafts, composerDrafts: nextComposer };
    });
  },
}));
