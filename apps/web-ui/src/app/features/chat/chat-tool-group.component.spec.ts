import { TestBed } from '@angular/core/testing';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ChatToolGroupComponent } from './chat-tool-group.component';
import { ChatStateService } from './chat-state.service';
import type { ChatToolEntry } from './chat-timeline';
import { translocoProviders } from '../../core/transloco.config';
import type { ChatToolBody, ChatTurnPartBody } from '../../core/api/generated';

function entry(index: number, summary: string, options: { ok?: boolean; error?: string; detail?: string; durationMs?: number; results?: ChatToolBody['results'] } = {}): ChatToolEntry {
  const part: ChatTurnPartBody = {
    kind: 'tool',
    tool: {
      name: 'decision-forge.read_adr',
      ok: options.ok ?? true,
      summary,
      error: options.error,
      detail: options.detail,
      durationMs: options.durationMs,
      results: options.results,
    },
  };
  return { part, index };
}

describe('ChatToolGroupComponent', () => {
  beforeEach(() => {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        ...translocoProviders,
        provideNoopAnimations(),
        { provide: ChatStateService, useValue: { openAdr: vi.fn() } as unknown as ChatStateService },
      ],
    });
  });

  function render(entries: ChatToolEntry[], running = false) {
    const fixture = TestBed.createComponent(ChatToolGroupComponent);
    fixture.componentRef.setInput('entries', entries);
    fixture.componentRef.setInput('running', running);
    fixture.detectChanges();
    return fixture;
  }

  it('collapses even a single tool call behind the group header', () => {
    const fixture = render([entry(0, 'read "One"')]);
    const element = fixture.nativeElement as HTMLElement;
    const toggle = element.querySelector('[data-testid="chat-tool-group-toggle"]') as HTMLButtonElement;
    expect(toggle).toBeTruthy();
    expect(toggle.textContent).toContain('1 tool call');
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    expect(element.querySelector('[data-testid="chat-tool-chip"]')).toBeNull();

    toggle.click();
    fixture.detectChanges();
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(element.querySelector('[data-testid="chat-tool-chip"]')).toBeTruthy();
  });

  it('shows the plural count without a last-tool label', () => {
    const fixture = render([entry(0, 'read "One"'), entry(1, 'read "Two"')]);
    const toggle = (fixture.nativeElement as HTMLElement).querySelector('[data-testid="chat-tool-group-toggle"]') as HTMLButtonElement;
    expect(toggle.textContent).toContain('2 tool calls');
    expect(toggle.textContent).not.toContain('Read the ADR');
  });

  it('opens a group containing a failed tool, with the message behind the chip', () => {
    const fixture = render([
      entry(0, 'read "One"'),
      entry(1, 'read "Missing"', { ok: false, error: 'no ADR with UUID prefix' }),
    ]);
    const element = fixture.nativeElement as HTMLElement;
    const toggle = element.querySelector('[data-testid="chat-tool-group-toggle"]') as HTMLButtonElement;
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    expect(element.querySelector('[data-testid="chat-tool-error"]')).toBeNull();
    expect(element.querySelector('.tool-group-failure')).toBeTruthy();

    const failedChip = element.querySelector('[data-testid="chat-tool-chip"].failed .chip-button') as HTMLButtonElement;
    failedChip.click();
    fixture.detectChanges();
    expect(element.querySelector('[data-testid="chat-tool-error"]')?.textContent).toContain('no ADR with UUID prefix');
  });

  it('expands search results from a chip inside a group', () => {
    const fixture = render([
      entry(0, 'query=wal', { results: [{ reference: 'adr://a', title: 'ADR A' }] }),
      entry(1, 'query=etag'),
    ]);
    const element = fixture.nativeElement as HTMLElement;
    (element.querySelector('[data-testid="chat-tool-group-toggle"]') as HTMLButtonElement).click();
    fixture.detectChanges();

    (element.querySelector('[data-testid="chat-tool-chip"] .chip-button') as HTMLButtonElement).click();
    fixture.detectChanges();

    expect(element.querySelector('[data-testid="chat-tool-results"]')?.textContent).toContain('ADR A');
  });

  it('expands durable tool detail from a chip inside a group', () => {
    const fixture = render([
      entry(0, 'answered "Which option?"', { detail: 'Question: Which option?\nSelected: Alpha' }),
      entry(1, 'query=etag'),
    ]);
    const element = fixture.nativeElement as HTMLElement;
    (element.querySelector('[data-testid="chat-tool-group-toggle"]') as HTMLButtonElement).click();
    fixture.detectChanges();

    (element.querySelector('[data-testid="chat-tool-chip"] .chip-button') as HTMLButtonElement).click();
    fixture.detectChanges();

    expect(element.querySelector('[data-testid="chat-tool-detail"]')?.textContent).toContain('Selected: Alpha');
  });

  it('shows a live timer while running and freezes the total when finished', () => {
    vi.useFakeTimers();
    try {
      vi.setSystemTime(new Date('2026-01-01T00:00:00Z'));
      const fixture = render([entry(0, 'read "One"')], true);
      const element = fixture.nativeElement as HTMLElement;
      expect(element.querySelector('[data-testid="chat-tool-group-timer"]')?.textContent).toContain('0s');

      vi.advanceTimersByTime(3_000);
      fixture.detectChanges();
      expect(element.querySelector('[data-testid="chat-tool-group-timer"]')?.textContent).toContain('3s');

      fixture.componentRef.setInput('running', false);
      fixture.detectChanges();
      expect(element.querySelector('[data-testid="chat-tool-group-timer"]')?.textContent).toContain('3s');
    } finally {
      vi.useRealTimers();
    }
  });

  it('shows frozen per-tool durations only inside the expanded group', () => {
    const fixture = render([
      entry(0, 'read "One"', { durationMs: 2_000 }),
      entry(1, 'read "Two"', { durationMs: 1_500 }),
    ]);
    const element = fixture.nativeElement as HTMLElement;
    expect(element.querySelector('[data-testid="chat-tool-timer"]')).toBeNull();
    expect(element.querySelector('[data-testid="chat-tool-group-timer"]')?.textContent).toContain('4s');

    (element.querySelector('[data-testid="chat-tool-group-toggle"]') as HTMLButtonElement).click();
    fixture.detectChanges();

    const timers = Array.from(element.querySelectorAll('[data-testid="chat-tool-timer"]')).map((node) => node.textContent?.trim());
    expect(timers).toEqual(['2s', '2s']);
  });
});
