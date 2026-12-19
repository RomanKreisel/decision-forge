import { Injectable, inject } from '@angular/core';
import { getUiState, patchUiState } from './api/generated';
import { LogService } from './log.service';

export type UiTheme = 'system' | 'light' | 'dark';
export type UiLanguage = 'auto' | 'en' | 'de';
export type UiEditorMode = 'markdown' | 'wysiwyg';
export type UiEditorTab = 'write' | 'preview';
export type UiChatMode = 'read' | 'edit';
export type UiReviewMode = 'blocks' | 'file';

/** Every persisted UI preference (D21); the server file is the only store. */
export interface UiState {
  theme: UiTheme;
  language: UiLanguage;
  editorMode: UiEditorMode;
  editorTab: UiEditorTab;
  chatMode: UiChatMode;
  reviewMode: UiReviewMode;
  adrPreviewCollapsed: boolean;
  searchAnswerCollapsed: boolean;
  adrTocCollapsed: boolean;
}

export const DEFAULT_UI_STATE: UiState = {
  theme: 'system',
  language: 'auto',
  editorMode: 'wysiwyg',
  editorTab: 'write',
  chatMode: 'edit',
  reviewMode: 'blocks',
  adrPreviewCollapsed: false,
  searchAnswerCollapsed: false,
  adrTocCollapsed: true,
};

/** A short timeout keeps a broken backend from blocking the first render. */
const UI_STATE_TIMEOUT_MS = 2500;

const THEMES: readonly UiTheme[] = ['system', 'light', 'dark'];
const LANGUAGES: readonly UiLanguage[] = ['auto', 'en', 'de'];
const EDITOR_MODES: readonly UiEditorMode[] = ['markdown', 'wysiwyg'];
const EDITOR_TABS: readonly UiEditorTab[] = ['write', 'preview'];
const CHAT_MODES: readonly UiChatMode[] = ['read', 'edit'];
const REVIEW_MODES: readonly UiReviewMode[] = ['blocks', 'file'];

interface RawUiState {
  theme?: unknown;
  language?: unknown;
  editorMode?: unknown;
  editorTab?: unknown;
  chatMode?: unknown;
  reviewMode?: unknown;
  adrPreviewCollapsed?: unknown;
  searchAnswerCollapsed?: unknown;
  adrTocCollapsed?: unknown;
}

/**
 * Client for `GET/PATCH /api/ui-state`. Preferences live in the project's
 * git-ignored YAML file, not `localStorage`: `dfcli web` uses an ephemeral
 * port, so a browser origin is not a stable preference store.
 */
@Injectable({ providedIn: 'root' })
export class UiStateService {
  private readonly log = inject(LogService).getInstance('UiStateService');

  /** Loads the complete state, or null when the backend is unreachable. */
  async load(): Promise<UiState | null> {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), UI_STATE_TIMEOUT_MS);
    try {
      const result = await getUiState({ signal: controller.signal });
      if (result.error || result.data === undefined) {
        this.log.warn('loading UI state failed', result.error);
        return null;
      }
      return normalizeState(result.data);
    } catch (err) {
      this.log.warn('loading UI state failed', err);
      return null;
    } finally {
      clearTimeout(timer);
    }
  }

  /** Partial merge: only the keys sent are changed by the server. */
  async patch(patch: Partial<UiState>): Promise<boolean> {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), UI_STATE_TIMEOUT_MS);
    try {
      const result = await patchUiState({ body: patch, signal: controller.signal });
      if (result.error || result.data === undefined) {
        this.log.warn('saving UI state failed', result.error);
        return false;
      }
      return true;
    } catch (err) {
      this.log.warn('saving UI state failed', err);
      return false;
    } finally {
      clearTimeout(timer);
    }
  }
}

function normalizeState(raw: RawUiState | null | undefined): UiState {
  return {
    theme: pick(raw?.theme, THEMES, DEFAULT_UI_STATE.theme),
    language: pick(raw?.language, LANGUAGES, DEFAULT_UI_STATE.language),
    editorMode: pick(raw?.editorMode, EDITOR_MODES, DEFAULT_UI_STATE.editorMode),
    editorTab: pick(raw?.editorTab, EDITOR_TABS, DEFAULT_UI_STATE.editorTab),
    chatMode: pick(raw?.chatMode, CHAT_MODES, DEFAULT_UI_STATE.chatMode),
    reviewMode: pick(raw?.reviewMode, REVIEW_MODES, DEFAULT_UI_STATE.reviewMode),
    adrPreviewCollapsed: booleanOr(raw?.adrPreviewCollapsed, DEFAULT_UI_STATE.adrPreviewCollapsed),
    searchAnswerCollapsed: booleanOr(raw?.searchAnswerCollapsed, DEFAULT_UI_STATE.searchAnswerCollapsed),
    adrTocCollapsed: booleanOr(raw?.adrTocCollapsed, DEFAULT_UI_STATE.adrTocCollapsed),
  };
}

function pick<T extends string>(value: unknown, allowed: readonly T[], fallback: T): T {
  return typeof value === 'string' && (allowed as readonly string[]).includes(value) ? (value as T) : fallback;
}

function booleanOr(value: unknown, fallback: boolean): boolean {
  return typeof value === 'boolean' ? value : fallback;
}
