import { afterEach, describe, expect, it, vi } from 'vitest';
import { createAdrLinkClickHandler, rewriteAdrAnchorHrefs } from './adr-link-click';
import type { AdrLinkTarget } from '../../core/adr-reference';

const UUID = '115e5844-3282-4851-b646-b0697c0786c2';

function clickOn(href: string, init: MouseEventInit = {}): { event: MouseEvent; prevented: boolean } {
  const anchor = document.createElement('a');
  anchor.setAttribute('href', href);
  document.body.appendChild(anchor);
  const event = new MouseEvent('click', { bubbles: true, cancelable: true, button: 0, ...init });
  anchor.dispatchEvent(event);
  return { event, prevented: event.defaultPrevented };
}

function install(handler: (event: MouseEvent) => void): () => void {
  document.addEventListener('click', handler, { capture: true });
  return () => document.removeEventListener('click', handler, { capture: true });
}

describe('createAdrLinkClickHandler', () => {
  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('navigates for a relative ADR link', () => {
    const navigate = vi.fn<(target: AdrLinkTarget) => void>();
    const notify = vi.fn();
    const remove = install(createAdrLinkClickHandler({ navigate, notify }));

    const { prevented } = clickOn(`some-slug_${UUID}.md`);

    expect(prevented).toBe(true);
    expect(navigate).toHaveBeenCalledWith({ uuid: UUID, slug: 'some-slug' });
    expect(notify).not.toHaveBeenCalled();
    remove();
  });

  it('navigates for an adr:// link', () => {
    const navigate = vi.fn<(target: AdrLinkTarget) => void>();
    const remove = install(createAdrLinkClickHandler({ navigate, notify: vi.fn() }));

    clickOn(`adr://${UUID}/canonical.md`);

    expect(navigate).toHaveBeenCalledWith({ uuid: UUID, slug: 'canonical' });
    remove();
  });

  it('blocks an unresolvable .md link and notifies', () => {
    const navigate = vi.fn();
    const notify = vi.fn();
    const remove = install(createAdrLinkClickHandler({ navigate, notify }));

    const { prevented } = clickOn('missing.md');

    expect(prevented).toBe(true);
    expect(navigate).not.toHaveBeenCalled();
    expect(notify).toHaveBeenCalledTimes(1);
    remove();
  });

  it('leaves external and anchor links alone', () => {
    const navigate = vi.fn();
    const notify = vi.fn();
    const remove = install(createAdrLinkClickHandler({ navigate, notify }));

    expect(clickOn('https://example.com/a.md').prevented).toBe(false);
    expect(clickOn('#heading').prevented).toBe(false);
    expect(navigate).not.toHaveBeenCalled();
    expect(notify).not.toHaveBeenCalled();
    remove();
  });

  it('navigates for an already-rewritten SPA edit path', () => {
    const navigate = vi.fn<(target: AdrLinkTarget) => void>();
    const remove = install(createAdrLinkClickHandler({ navigate, notify: vi.fn() }));

    clickOn(`/adrs/${UUID}_some-slug`);

    expect(navigate).toHaveBeenCalledWith({ uuid: UUID, slug: 'some-slug' });
    remove();
  });

  it('ignores modified clicks', () => {
    const navigate = vi.fn();
    const remove = install(createAdrLinkClickHandler({ navigate, notify: vi.fn() }));

    const { prevented } = clickOn(`some-slug_${UUID}.md`, { ctrlKey: true });

    expect(prevented).toBe(false);
    expect(navigate).not.toHaveBeenCalled();
    remove();
  });

  it('leaves attachment links for the viewer download handler', () => {
    const navigate = vi.fn();
    const notify = vi.fn();
    const remove = install(createAdrLinkClickHandler({ navigate, notify }));

    const { prevented } = clickOn(`attachments/${UUID}/notes.md`);

    expect(prevented).toBe(false);
    expect(navigate).not.toHaveBeenCalled();
    expect(notify).not.toHaveBeenCalled();
    remove();
  });

  it('leaves table-of-contents links to their component handler', () => {
    const navigate = vi.fn();
    const remove = install(createAdrLinkClickHandler({ navigate, notify: vi.fn() }));
    const anchor = document.createElement('a');
    anchor.setAttribute('href', `/adrs/${UUID}_some-slug#decision`);
    anchor.setAttribute('data-toc', '');
    document.body.appendChild(anchor);

    const event = new MouseEvent('click', { bubbles: true, cancelable: true, button: 0 });
    anchor.dispatchEvent(event);

    expect(event.defaultPrevented).toBe(false);
    expect(navigate).not.toHaveBeenCalled();
    remove();
  });
});

describe('rewriteAdrAnchorHrefs', () => {
  function anchor(href: string): HTMLAnchorElement {
    const a = document.createElement('a');
    a.setAttribute('href', href);
    return a;
  }

  afterEach(() => {
    document.body.innerHTML = '';
  });

  it('rewrites relative and adr:// references to the SPA route', () => {
    const relative = anchor(`some-slug_${UUID}.md`);
    const canonical = anchor(`adr://${UUID}/canonical.md`);
    const container = document.createElement('div');
    container.append(relative, canonical);
    document.body.appendChild(container);

    rewriteAdrAnchorHrefs(container);

    expect(relative.getAttribute('href')).toBe(`/adrs/${UUID}_some-slug`);
    expect(relative.getAttribute('title')).toBe(`/adrs/${UUID}_some-slug`);
    expect(canonical.getAttribute('href')).toBe(`/adrs/${UUID}_canonical`);
    expect(canonical.getAttribute('title')).toBe(`/adrs/${UUID}_canonical`);
  });

  it('leaves external, anchor, and unknown links untouched', () => {
    const external = anchor('https://example.com/a.md');
    const hash = anchor('#heading');
    const unknown = anchor('missing.md');
    const container = document.createElement('div');
    container.append(external, hash, unknown);
    document.body.appendChild(container);

    rewriteAdrAnchorHrefs(container);

    expect(external.getAttribute('href')).toBe('https://example.com/a.md');
    expect(hash.getAttribute('href')).toBe('#heading');
    expect(unknown.getAttribute('href')).toBe('missing.md');
  });
});
