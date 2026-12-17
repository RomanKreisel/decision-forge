import { afterEach, describe, expect, it, vi } from 'vitest';
import { printWhenReady } from './print-view';

function fakeTab(ready: boolean): Window & {
  focus: ReturnType<typeof vi.fn>;
  print: ReturnType<typeof vi.fn>;
} {
  return {
    closed: false,
    focus: vi.fn(),
    print: vi.fn(),
    document: {
      readyState: 'complete',
      querySelector: vi.fn(() => (ready ? {} : null)),
    },
  } as unknown as Window & {
    focus: ReturnType<typeof vi.fn>;
    print: ReturnType<typeof vi.fn>;
  };
}

describe('printWhenReady', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('prints once the print document is ready', () => {
    vi.useFakeTimers();
    const tab = fakeTab(true);
    const cancel = printWhenReady(tab);

    vi.advanceTimersByTime(100);

    expect(tab.focus).toHaveBeenCalledOnce();
    expect(tab.print).toHaveBeenCalledOnce();
    cancel();
  });

  it('does not print the preparing placeholder', () => {
    vi.useFakeTimers();
    const tab = fakeTab(false);
    const cancel = printWhenReady(tab);

    vi.advanceTimersByTime(300);

    expect(tab.print).not.toHaveBeenCalled();
    cancel();
  });

  it('stops when the tab is closed', () => {
    vi.useFakeTimers();
    const tab = fakeTab(true);
    Object.defineProperty(tab, 'closed', { value: true });
    const cancel = printWhenReady(tab);

    vi.advanceTimersByTime(300);

    expect(tab.print).not.toHaveBeenCalled();
    cancel();
  });
});
