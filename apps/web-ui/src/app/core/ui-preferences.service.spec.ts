import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { signal } from '@angular/core';
import { TranslocoService } from '@jsverse/transloco';
import { UiPreferencesService } from './ui-preferences.service';
import { UiStateService, type UiState } from './ui-state.service';

describe('UiPreferencesService', () => {
  const activeLang = signal('en');
  const translocoMock = {
    getActiveLang: () => activeLang(),
    setActiveLang: vi.fn((lang: string) => activeLang.set(lang)),
    load: vi.fn(async () => ({})),
    translate: vi.fn((key: string) => key),
  };
  const stored: UiState = {
    theme: 'dark',
    language: 'de',
    editorMode: 'markdown',
    editorTab: 'preview',
    chatMode: 'read',
    reviewMode: 'file',
    adrPreviewCollapsed: true,
    searchAnswerCollapsed: true,
    adrTocCollapsed: false,
  };
  let uiState: { load: ReturnType<typeof vi.fn>; patch: ReturnType<typeof vi.fn> };

  beforeEach(() => {
    activeLang.set('en');
    const storage = { getItem: vi.fn(), setItem: vi.fn(), removeItem: vi.fn(), clear: vi.fn() };
    vi.stubGlobal('localStorage', storage);
    document.documentElement.lang = 'en';
    document.documentElement.style.colorScheme = '';
    document.documentElement.removeAttribute('data-df-theme');
    vi.stubGlobal('matchMedia', vi.fn().mockReturnValue({
      matches: false,
      media: '',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    }));
    uiState = {
      load: vi.fn(async () => stored),
      patch: vi.fn(async () => true),
    };
    TestBed.configureTestingModule({
      providers: [
        { provide: TranslocoService, useValue: translocoMock },
        { provide: UiStateService, useValue: uiState as unknown as UiStateService },
      ],
    });
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    TestBed.resetTestingModule();
  });

  it('starts with the documented defaults before the store answers', () => {
    const svc = TestBed.inject(UiPreferencesService);
    expect(svc.theme()).toBe('system');
    expect(svc.language()).toBe('auto');
    expect(svc.editorMode()).toBe('wysiwyg');
    expect(svc.editorTab()).toBe('write');
    expect(svc.chatMode()).toBe('edit');
    expect(svc.reviewMode()).toBe('blocks');
    expect(svc.adrPreviewCollapsed()).toBe(false);
    expect(svc.searchAnswerCollapsed()).toBe(false);
    expect(svc.adrTocCollapsed()).toBe(true);
  });

  it('loads every preference from /api/ui-state before first render', async () => {
    const svc = TestBed.inject(UiPreferencesService);
    await svc.init();
    TestBed.flushEffects();

    expect(uiState.load).toHaveBeenCalledTimes(1);
    expect(svc.theme()).toBe('dark');
    expect(svc.language()).toBe('de');
    expect(svc.editorMode()).toBe('markdown');
    expect(svc.editorTab()).toBe('preview');
    expect(svc.chatMode()).toBe('read');
    expect(svc.reviewMode()).toBe('file');
    expect(svc.adrPreviewCollapsed()).toBe(true);
    expect(svc.searchAnswerCollapsed()).toBe(true);
    expect(svc.adrTocCollapsed()).toBe(false);
    expect(document.documentElement.lang).toBe('de');
    expect(document.documentElement.getAttribute('data-df-theme')).toBe('dark');
  });

  it('applies defaults and a non-blocking warning when the store is unavailable', async () => {
    uiState.load.mockResolvedValue(null);
    const svc = TestBed.inject(UiPreferencesService);

    await svc.init();

    expect(svc.theme()).toBe('system');
    expect(svc.loadWarning()).toBe('errors.uiState.loadFailed');
  });

  it('patches each preference through the server store instead of localStorage', async () => {
    const svc = TestBed.inject(UiPreferencesService);
    svc.setTheme('light');
    svc.setLanguage('en');
    svc.setEditorMode('markdown');
    svc.setEditorTab('preview');
    svc.setChatMode('read');
    svc.setReviewMode('file');
    svc.setAdrTocCollapsed(false);
    await Promise.resolve();

    expect(uiState.patch).toHaveBeenCalledWith({ theme: 'light' });
    expect(uiState.patch).toHaveBeenCalledWith({ language: 'en' });
    expect(uiState.patch).toHaveBeenCalledWith({ editorMode: 'markdown' });
    expect(uiState.patch).toHaveBeenCalledWith({ editorTab: 'preview' });
    expect(uiState.patch).toHaveBeenCalledWith({ chatMode: 'read' });
    expect(uiState.patch).toHaveBeenCalledWith({ reviewMode: 'file' });
    expect(uiState.patch).toHaveBeenCalledWith({ adrTocCollapsed: false });
    expect(globalThis.localStorage.setItem).not.toHaveBeenCalled();
    expect(globalThis.localStorage.getItem).not.toHaveBeenCalled();
  });

  it('keeps the in-memory value when a patch fails and warns', async () => {
    uiState.patch.mockResolvedValue(false);
    const svc = TestBed.inject(UiPreferencesService);
    TestBed.flushEffects();

    svc.setTheme('dark');
    TestBed.flushEffects();
    await Promise.resolve();

    expect(svc.theme()).toBe('dark');
    expect(document.documentElement.getAttribute('data-df-theme')).toBe('dark');
  });

  it('applies system theme as light dark', () => {
    const svc = TestBed.inject(UiPreferencesService);
    svc.setTheme('system');
    TestBed.flushEffects();
    expect(document.documentElement.style.colorScheme).toBe('light dark');
  });
});
