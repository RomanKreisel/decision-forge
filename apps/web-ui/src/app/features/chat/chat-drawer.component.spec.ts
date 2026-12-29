import { signal, type WritableSignal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { MatDialog } from '@angular/material/dialog';
import { ChatDrawerComponent } from './chat-drawer.component';
import { ChatStateService } from './chat-state.service';
import { ChatWindowService } from './chat-window.service';
import { DirtyTargetDialogComponent } from './dirty-target-dialog.component';
import { translocoProviders } from '../../core/transloco.config';

describe('ChatDrawerComponent', () => {
  let chat: Record<string, unknown>;
  let chatWindow: Record<string, unknown>;
  let dialogOpen: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    chatWindow = {
      openPopout: vi.fn(() => true),
      dockBackToHost: vi.fn(async () => undefined),
      closePopout: vi.fn(),
    };
    chat = {
      available: signal(true),
      drawerOpen: signal(true),
      headerModel: () => 'fake-model',
      modelOptions: signal([]),
      modelSaving: signal(false),
      modelNotice: signal(null),
      modelCatalogLoading: signal(false),
      modelCatalogReady: signal(true),
      modelCatalogError: signal(false),
      chatModelUnavailable: signal(false),
      turns: signal([]),
      loaded: signal(true),
      historyLoading: signal(false),
      running: signal(false),
      queuedMessages: signal<string[]>([]),
      queueLimit: 10,
      queueMessage: vi.fn(() => 'queued'),
      removeQueued: vi.fn(),
      streaming: signal(null),
      runNotice: signal(null),
      contextUsage: signal(null),
      navCards: signal([]),
      agentWriting: signal(false),
      dirtyTarget: signal(null),
      question: signal(null),
      answeringQuestionIds: signal(new Set<string>()),
      isAnswering: vi.fn(() => false),
      draftFor: vi.fn(() => undefined),
      setQuestionDraft: vi.fn(),
      clearQuestionDraft: vi.fn(),
      answerQuestion: vi.fn(),
      chatMode: signal<'read' | 'edit'>('edit'),
      pendingChangeCount: signal(1),
      setChatMode: vi.fn(),
      send: vi.fn(),
      cancel: vi.fn(),
      close: vi.fn(),
      clear: vi.fn(async () => undefined),
      resolveDirtyTarget: vi.fn(),
      openAdr: vi.fn(),
      openNavCard: vi.fn(),
      dismissNavCard: vi.fn(),
      loadModelOptions: vi.fn(),
      refreshModelOptions: vi.fn(),
      setChatModel: vi.fn(),
    };
    dialogOpen = vi.fn(() => ({ afterClosed: () => of(true) }));

    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        provideRouter([]),
        { provide: ChatStateService, useValue: chat as unknown as ChatStateService },
        { provide: ChatWindowService, useValue: chatWindow as unknown as ChatWindowService },
        { provide: MatDialog, useValue: { open: dialogOpen, openDialogs: [] } },
      ],
    });
  });

  function create() {
    const fixture = TestBed.createComponent(ChatDrawerComponent);
    fixture.detectChanges();
    return fixture;
  }

  it('names the pending change count in the clear-conversation confirmation', async () => {
    const fixture = create();
    const component = fixture.componentInstance as unknown as { clearConversation: () => Promise<void> };
    await component.clearConversation();

    const data = dialogOpen.mock.calls[0]?.[1] as { data: { messageKey: string; messageParams: { count: number } } };
    expect(data.data.messageKey).toBe('chat.change.clearKeepsConfirm');
    expect(data.data.messageParams).toEqual({ count: 1 });
    expect(chat['clear']).toHaveBeenCalled();
  });

  it('scrolls the transcript as streaming content arrives', async () => {
    const fixture = create();
    const element = fixture.nativeElement.querySelector('.message-list') as HTMLElement;
    Object.defineProperty(element, 'scrollHeight', { configurable: true, value: 1000 });
    Object.defineProperty(element, 'clientHeight', { configurable: true, value: 400 });
    element.scrollTop = 0;

    (chat['streaming'] as WritableSignal<{ content: string; tools: unknown[]; parts: unknown[] }>).set({
      content: 'streaming text',
      tools: [],
      parts: [{ kind: 'text', text: 'streaming text' }],
    });
    fixture.detectChanges();
    await new Promise(resolve => setTimeout(resolve, 0));
    expect(element.scrollTop).toBe(1000);
  });

  it('shows the context percentage from the model window', () => {
    (chat['contextUsage'] as WritableSignal<{ usedTokens: number; limitTokens: number; estimated: boolean } | null>).set({
      usedTokens: 64_000,
      limitTokens: 128_000,
      estimated: false,
    });
    const fixture = create();
    const usage = fixture.nativeElement.querySelector('[data-testid="chat-context-usage"]') as HTMLElement;
    expect(usage.textContent).toContain('50%');
  });

  it('persists the read/edit mode through the chat state', () => {
    const fixture = create();
    const element = fixture.nativeElement as HTMLElement;
    (element.querySelector('[data-testid="chat-mode-read"]') as HTMLButtonElement).click();
    (element.querySelector('[data-testid="chat-mode-edit"]') as HTMLButtonElement).click();
    expect(chat['setChatMode']).toHaveBeenCalledWith('read');
    expect(chat['setChatMode']).toHaveBeenCalledWith('edit');
  });

  it('queues with Ctrl+Enter and keeps the composer focused', () => {
    const fixture = TestBed.createComponent(ChatDrawerComponent);
    fixture.detectChanges();
    const input = fixture.nativeElement.querySelector('[data-testid="chat-input"]') as HTMLTextAreaElement;
    input.focus();
    (fixture.componentInstance as unknown as { draft: { set(value: string): void } }).draft.set('queued follow-up');
    fixture.detectChanges();

    (fixture.componentInstance as unknown as { onEnter(event: KeyboardEvent): void }).onEnter(
      new KeyboardEvent('keydown', { key: 'Enter', ctrlKey: true }),
    );
    fixture.detectChanges();

    expect(chat['queueMessage']).toHaveBeenCalledWith('queued follow-up');
    expect(chat['send']).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(input);
    expect(input.value).toBe('');
  });

  it('clears the native composer value when Enter follows typing before change detection', () => {
    const fixture = TestBed.createComponent(ChatDrawerComponent);
    fixture.detectChanges();
    const input = fixture.nativeElement.querySelector('[data-testid="chat-input"]') as HTMLTextAreaElement;
    input.focus();
    const component = fixture.componentInstance as unknown as {
      draft: { set(value: string): void };
      onEnter(event: KeyboardEvent): void;
    };
    // Simulate the DOM and signal holding typed text before Angular has bound
    // the intermediate model value: clearing only the signal leaves the old
    // value in the textarea.
    input.value = 'fast message';
    component.draft.set('fast message');
    component.onEnter(new KeyboardEvent('keydown', { key: 'Enter' }));

    expect(chat['send']).toHaveBeenCalledWith('fast message');
    expect(input.value).toBe('');
    fixture.detectChanges();
    expect(input.value).toBe('');
  });

  it('opens the dirty-target dialog naming the ADR and sends save', async () => {
    dialogOpen.mockReturnValue({ afterClosed: () => of('save') });
    const dirtyTarget = chat['dirtyTarget'] as WritableSignal<{ runId: string; adrId: string; adrTitle?: string } | null>;
    dirtyTarget.set({ runId: 'r1', adrId: 'a1', adrTitle: 'Alpha Decision' });

    const fixture = create();
    TestBed.flushEffects();

    await vi.waitFor(() => expect(chat['resolveDirtyTarget']).toHaveBeenCalledWith('save'));
    expect(dialogOpen).toHaveBeenCalledWith(
      DirtyTargetDialogComponent,
      expect.objectContaining({ data: { adrTitle: 'Alpha Decision' } }),
    );
    fixture.detectChanges();
  });

  it('sends decline when the dirty-target dialog is cancelled', async () => {
    dialogOpen.mockReturnValue({ afterClosed: () => of('decline') });
    const dirtyTarget = chat['dirtyTarget'] as WritableSignal<{ runId: string; adrId: string; adrTitle?: string } | null>;
    dirtyTarget.set({ runId: 'r1', adrId: 'a1' });

    create();
    TestBed.flushEffects();

    await vi.waitFor(() => expect(chat['resolveDirtyTarget']).toHaveBeenCalledWith('decline'));
  });

  it('pops the chat out when idle and closes the docked drawer', () => {
    const fixture = create();
    (fixture.nativeElement.querySelector('[data-testid="chat-popout"]') as HTMLButtonElement).click();

    expect(chatWindow['openPopout']).toHaveBeenCalledTimes(1);
    expect(chat['close']).toHaveBeenCalledTimes(1);
  });

  it('disables pop-out while a response is running', () => {
    (chat['running'] as WritableSignal<boolean>).set(true);
    const fixture = create();
    const button = fixture.nativeElement.querySelector('[data-testid="chat-popout"]') as HTMLButtonElement;

    expect(button.getAttribute('aria-disabled')).toBe('true');
    button.click();
    expect(chatWindow['openPopout']).not.toHaveBeenCalled();
    expect(chat['close']).not.toHaveBeenCalled();
  });

  it('renders dock-back and close in the detached window', async () => {
    const fixture = TestBed.createComponent(ChatDrawerComponent);
    fixture.componentRef.setInput('windowMode', true);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('[data-testid="chat-popout"]')).toBeNull();
    (fixture.nativeElement.querySelector('[data-testid="chat-dock"]') as HTMLButtonElement).click();
    await vi.waitFor(() => expect(chatWindow['dockBackToHost']).toHaveBeenCalledTimes(1));
    (fixture.nativeElement.querySelector('.close-drawer') as HTMLButtonElement).click();
    expect(chatWindow['closePopout']).toHaveBeenCalledTimes(1);
  });

  it('disables dock-back and close in the detached window while running', () => {
    (chat['running'] as WritableSignal<boolean>).set(true);
    const fixture = TestBed.createComponent(ChatDrawerComponent);
    fixture.componentRef.setInput('windowMode', true);
    fixture.detectChanges();
    const dock = fixture.nativeElement.querySelector('[data-testid="chat-dock"]') as HTMLButtonElement;
    const close = fixture.nativeElement.querySelector('.close-drawer') as HTMLButtonElement;

    expect(dock.getAttribute('aria-disabled')).toBe('true');
    expect(close.getAttribute('aria-disabled')).toBe('true');
    dock.click();
    close.click();
    expect(chatWindow['dockBackToHost']).not.toHaveBeenCalled();
    expect(chatWindow['closePopout']).not.toHaveBeenCalled();
  });
});
