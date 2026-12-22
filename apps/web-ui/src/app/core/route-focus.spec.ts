import { afterEach, describe, expect, it, vi } from 'vitest';
import { focusMainContent } from './route-focus';

describe('focusMainContent', () => {
  afterEach(() => {
    document.body.innerHTML = '';
  });

  function appendMain(): HTMLElement {
    const main = document.createElement('main');
    main.id = 'main-content';
    main.tabIndex = -1;
    main.scrollTo = vi.fn();
    document.body.appendChild(main);
    return main;
  }

  it('focuses and scrolls to the top of main content after navigation', () => {
    const main = appendMain();

    focusMainContent('/adrs');

    expect(document.activeElement).toBe(main);
    expect(main.scrollTo).toHaveBeenCalledWith({ top: 0, behavior: 'auto' });
  });

  it('leaves focus alone when navigating to a fragment', () => {
    const main = appendMain();
    const outside = document.createElement('button');
    document.body.appendChild(outside);
    outside.focus();

    focusMainContent('/adrs#section');

    expect(document.activeElement).toBe(outside);
    expect(main.scrollTo).not.toHaveBeenCalled();
  });

  it('leaves focus inside an open dialog overlay', () => {
    const main = appendMain();
    const overlay = document.createElement('div');
    overlay.className = 'cdk-overlay-container';
    const focused = document.createElement('button');
    overlay.appendChild(focused);
    document.body.appendChild(overlay);
    focused.focus();

    focusMainContent('/adrs');

    expect(document.activeElement).toBe(focused);
    expect(main.scrollTo).not.toHaveBeenCalled();
  });

  it('does not steal focus while a dialog pane is open elsewhere', () => {
    const main = appendMain();
    const pane = document.createElement('div');
    pane.className = 'cdk-overlay-pane';
    document.body.appendChild(pane);
    const outside = document.createElement('button');
    document.body.appendChild(outside);
    outside.focus();

    focusMainContent('/adrs');

    expect(document.activeElement).toBe(outside);
    expect(main.scrollTo).not.toHaveBeenCalled();
  });

  it('does nothing when the page has no main content element', () => {
    expect(() => focusMainContent('/adrs')).not.toThrow();
  });
});
