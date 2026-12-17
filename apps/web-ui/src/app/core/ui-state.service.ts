import { Injectable, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { firstValueFrom, timeout } from 'rxjs';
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

/**
 * Client for `GET/PATCH /api/ui-state`. Preferences live in the project's
 * git-ignored YAML file, not `localStorage`: `dfcli web` uses an ephemeral
 * port, so a browser origin is not a stable preference store.
 */
@Injectable({ providedIn: 'root' })
export class UiStateService {
  private readonly http = inject(HttpClient, { optional: true });
  private readonly log = inject(LogService).getInstance('UiStateService');

  /** Loads the complete state, or null when the backend is unreachable. */
  async load(): Promise<UiState | null> {
    if (this.http === null) {
      return null;
    }
    try {
      const raw = await firstValueFrom(
        this.http.get<Partial<UiState>>('/api/ui-state').pipe(timeout(UI_STATE_TIMEOUT_MS)),
      );
      return normalizeState(raw);
    } catch (err) {
      this.log.warn('loading UI state failed', err);
      return null;
    }
  }

  /** Partial merge: only the keys sent are changed by the server. */
  async patch(patch: Partial<UiState>): Promise<boolean> {
    if (this.http === null) {
      return false;
    }
    try {
      await firstValueFrom(
        this.http.patch<Partial<UiState>>('/api/ui-state', patch).pipe(timeout(UI_STATE_TIMEOUT_MS)),
      );
      return true;
    } catch (err) {
      this.log.warn('saving UI state failed', err);
      return false;
    }
  }
}

function normalizeState(raw: Partial<UiState> | null | undefined): UiState {
  return {
    theme: pick(raw?.theme, THEMES, DEFAULT_UI_STATE.theme),
    language: pick(raw?.language, LANGUAGES, DEFAULT_UI_STATE.language),
    editorMode: pick(raw?.editorMode, EDITOR_MODES, DEFAULT_UI_STATE.editorMode),
    editorTab: pick(raw?.editorTab, EDITOR_TABS, DEFAULT_UI_STATE.editorTab),
    chatMode: pick(raw?.chatMode, CHAT_MODES, DEFAULT_UI_STATE.chatMode),
    reviewMode: pick(raw?.reviewMode, REVIEW_MODES, DEFAULT_UI_STATE.reviewMode),
    adrPreviewCollapsed: typeof raw?.adrPreviewCollapsed === 'boolean' ? raw.adrPreviewCollapsed : DEFAULT_UI_STATE.adrPreviewCollapsed,
    searchAnswerCollapsed: typeof raw?.searchAnswerCollapsed === 'boolean' ? raw.searchAnswerCollapsed : DEFAULT_UI_STATE.searchAnswerCollapsed,
    adrTocCollapsed: typeof raw?.adrTocCollapsed === 'boolean' ? raw.adrTocCollapsed : DEFAULT_UI_STATE.adrTocCollapsed,
  };
}

function pick<T extends string>(value: string | undefined, allowed: readonly T[], fallback: T): T {
  return value !== undefined && (allowed as readonly string[]).includes(value) ? (value as T) : fallback;
}
