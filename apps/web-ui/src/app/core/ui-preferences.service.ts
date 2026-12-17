import { DOCUMENT } from '@angular/common';
import { Injectable, effect, inject, signal } from '@angular/core';
import { MatSnackBar } from '@angular/material/snack-bar';
import { TranslocoService } from '@jsverse/transloco';
import { detectLocale, type AvailableLocale } from './transloco.config';
import { UiStateService, type UiState, type UiReviewMode } from './ui-state.service';

export type ThemePreference = 'system' | 'light' | 'dark';
export type LanguagePreference = 'auto' | 'en' | 'de';
/** Preferred writing surface of the Markdown editor (Markdown source or WYSIWYG). */
export type EditorModePreference = 'markdown' | 'wysiwyg';
/** Last visible Markdown-editor tab (TOAST UI's Write/Preview tabs). */
export type EditorTabPreference = 'write' | 'preview';
/** Read mode registers no write tools; edit mode may write immediately. */
export type ChatModePreference = 'read' | 'edit';

const TOAST_MS = 4000;

/**
 * In-memory UI preference truth. Every value is loaded from the project's
 * `GET /api/ui-state` store before the first render and every setter writes
 * back through `PATCH /api/ui-state`; `localStorage` is intentionally unused
 * (D21). The in-memory signal stays the UI truth while a patch is in flight.
 */
@Injectable({ providedIn: 'root' })
export class UiPreferencesService {
  private readonly document = inject(DOCUMENT);
  private readonly transloco = inject(TranslocoService);
  private readonly uiState = inject(UiStateService);
  private readonly snackBar = inject(MatSnackBar, { optional: true });

  readonly theme = signal<ThemePreference>('system');
  readonly language = signal<LanguagePreference>('auto');
  readonly editorMode = signal<EditorModePreference>('wysiwyg');
  readonly editorTab = signal<EditorTabPreference>('write');
  readonly chatMode = signal<ChatModePreference>('edit');
  /** Review surface: per-block diffs or the whole file; persisted like the editor mode. */
  readonly reviewMode = signal<UiReviewMode>('blocks');
  /** Collapse state of the single-ADR AI preview. */
  readonly adrPreviewCollapsed = signal(false);
  /** Collapse state of the semantic-search AI answer. */
  readonly searchAnswerCollapsed = signal(false);
  /** Collapse state of the single-ADR table of contents. */
  readonly adrTocCollapsed = signal(true);

  /** Non-blocking warning shown when the store could not be loaded. */
  readonly loadWarning = signal<string | null>(null);

  private initialized = false;

  constructor() {
    effect(() => this.applyTheme(this.theme()));
    effect(() => this.applyLanguage(this.language()));
    if (typeof window !== 'undefined') {
      window.addEventListener('languagechange', () => {
        if (this.language() === 'auto') this.applyLanguage('auto');
      });
    }
  }

  /**
   * Applies the stored preferences before the first render. A failed load
   * keeps the defaults and raises a non-blocking warning; the app still works.
   */
  async init(): Promise<void> {
    this.applyTheme(this.theme());
    this.applyLanguage(this.language());
    if (this.initialized) {
      return;
    }
    this.initialized = true;
    const stored = await this.uiState.load();
    if (stored === null) {
      this.loadWarning.set('errors.uiState.loadFailed');
      this.toast('errors.uiState.loadFailed');
      return;
    }
    this.applyState(stored);
  }

  setTheme(theme: ThemePreference): void {
    this.theme.set(theme);
    this.persist({ theme });
  }

  setLanguage(language: LanguagePreference): void {
    this.language.set(language);
    this.persist({ language });
  }

  setEditorMode(mode: EditorModePreference): void {
    this.editorMode.set(mode);
    this.persist({ editorMode: mode });
  }

  setEditorTab(tab: EditorTabPreference): void {
    this.editorTab.set(tab);
    this.persist({ editorTab: tab });
  }

  setChatMode(mode: ChatModePreference): void {
    this.chatMode.set(mode);
    this.persist({ chatMode: mode });
  }

  setReviewMode(mode: UiReviewMode): void {
    this.reviewMode.set(mode);
    this.persist({ reviewMode: mode });
  }

  setAdrPreviewCollapsed(collapsed: boolean): void {
    this.adrPreviewCollapsed.set(collapsed);
    this.persist({ adrPreviewCollapsed: collapsed });
  }

  setSearchAnswerCollapsed(collapsed: boolean): void {
    this.searchAnswerCollapsed.set(collapsed);
    this.persist({ searchAnswerCollapsed: collapsed });
  }

  setAdrTocCollapsed(collapsed: boolean): void {
    this.adrTocCollapsed.set(collapsed);
    this.persist({ adrTocCollapsed: collapsed });
  }

  resolveLanguage(pref: LanguagePreference = this.language()): AvailableLocale {
    return pref === 'auto' ? detectLocale() : pref;
  }

  private applyState(state: UiState): void {
    this.theme.set(state.theme);
    this.language.set(state.language);
    this.editorMode.set(state.editorMode);
    this.editorTab.set(state.editorTab);
    this.chatMode.set(state.chatMode);
    this.reviewMode.set(state.reviewMode);
    this.adrPreviewCollapsed.set(state.adrPreviewCollapsed);
    this.searchAnswerCollapsed.set(state.searchAnswerCollapsed);
    this.adrTocCollapsed.set(state.adrTocCollapsed);
    this.applyTheme(state.theme);
    this.applyLanguage(state.language);
  }

  private persist(patch: Partial<UiState>): void {
    void this.uiState.patch(patch).then((saved) => {
      if (!saved) {
        this.toast('errors.uiState.saveFailed');
      }
    });
  }

  private toast(key: string): void {
    this.snackBar?.open(this.transloco.translate(key), undefined, { duration: TOAST_MS });
  }

  private applyTheme(theme: ThemePreference): void {
    const root = this.document?.documentElement;
    if (!root) return;
    root.style.colorScheme = theme === 'system' ? 'light dark' : theme;
    root.setAttribute('data-df-theme', theme);
  }

  private applyLanguage(pref: LanguagePreference): void {
    const lang = this.resolveLanguage(pref);
    const root = this.document?.documentElement;
    if (root) root.lang = lang;
    try {
      if (this.transloco.getActiveLang() !== lang) {
        this.transloco.setActiveLang(lang);
      }
      // ensure lang is loaded (idempotent enough for inline loader)
      void this.transloco.load(lang);
    } catch {
      // Transloco not ready in some test contexts
    }
  }
}
