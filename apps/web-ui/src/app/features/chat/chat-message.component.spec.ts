import { beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { translocoProviders } from '../../core/transloco.config';
import { ChatStateService } from './chat-state.service';
import { ChatMessageComponent } from './chat-message.component';
import type { UiChatTurn } from './chat-state.service';

function turn(overrides: Partial<UiChatTurn> = {}): UiChatTurn {
  return {
    role: 'assistant',
    content: '',
    timestamp: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

describe('ChatMessageComponent', () => {
  const openAdr = vi.fn();

  beforeEach(() => {
    openAdr.mockReset();
    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: ChatStateService, useValue: { openAdr } as unknown as ChatStateService },
      ],
    });
  });

  function render(input: UiChatTurn) {
    const fixture = TestBed.createComponent(ChatMessageComponent);
    fixture.componentRef.setInput('turn', input);
    fixture.detectChanges();
    return {
      fixture,
      element: fixture.nativeElement as HTMLElement,
    };
  }

  it('renders a user turn as a plain selectable bubble', () => {
    const { element } = render(turn({ role: 'user', content: 'What did we decide?' }));

    const bubble = element.querySelector('[data-testid="chat-turn-user"]');
    expect(bubble?.textContent).toContain('What did we decide?');
    expect(element.querySelector('[data-testid="chat-turn-assistant"]')).toBeNull();
  });

  it('renders a summary turn with the summary marker and markdown viewer', () => {
    const { element } = render(turn({ role: 'summary', content: 'Earlier discussion' }));

    expect(element.querySelector('.summary-turn')).toBeTruthy();
    expect(element.querySelector('.summary-mark')?.textContent).toContain('summarized');
    expect(element.querySelector('df-chat-markdown')).toBeTruthy();
  });

  it('groups text and tool parts chronologically for an assistant turn', () => {
    const { element } = render(
      turn({
        parts: [
          { kind: 'text', text: 'Looking it up.' },
          {
            kind: 'tool',
            tool: { name: 'decision-forge.read_adr', ok: true, summary: 'read "One"' },
          },
          { kind: 'text', text: 'Here is the answer.' },
        ],
      }),
    );

    const assistant = element.querySelector('[data-testid="chat-turn-assistant"]') as HTMLElement;
    expect(assistant.querySelectorAll('df-chat-markdown')).toHaveLength(2);
    expect(assistant.querySelectorAll('df-chat-tool-group')).toHaveLength(1);
  });

  it('does not render an empty assistant turn body', () => {
    const { element } = render(turn({ parts: null }));

    expect(element.querySelector('[data-testid="chat-turn-assistant"]')).toBeTruthy();
    expect(element.querySelector('df-chat-markdown')).toBeNull();
    expect(element.querySelector('df-chat-tool-group')).toBeNull();
  });

  it('shows cancelled and error notices with the translated failure code', () => {
    const { element } = render(
      turn({
        cancelled: true,
        error: { code: 'timeout', message: 'the provider did not respond' },
      }),
    );

    expect(element.querySelector('.cancelled-mark')?.textContent).toContain('Cancelled');
    const alert = element.querySelector('[role="alert"]');
    expect(alert?.textContent).toContain('the provider did not respond');
    expect(alert?.querySelector('strong')?.textContent?.trim()).not.toBe('');
  });
});
