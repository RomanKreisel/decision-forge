import { adrReadPathFromSlug } from '../../core/adr-route';
import { isAdrShapedHref, parseAdrLinkTarget, type AdrLinkTarget } from '../../core/adr-reference';

export interface AdrLinkClickHandlerDeps {
  navigate: (target: AdrLinkTarget) => void;
  notify: () => void;
}

/**
 * Rewrites ADR-shaped anchor hrefs to their SPA destination
 * (`/adrs/<uuid>_<slug>`) so the browser status tooltip, copy-link and
 * open-in-new-tab show the real target instead of a raw `adr://` or
 * relative-filename reference. Clicks are still intercepted by the handler.
 */
/** Returns the SPA destination for an ADR-shaped href, or the href unchanged. */
export function adrDisplayHref(href: string): string {
  const target = parseAdrLinkTarget(href);
  if (!target) {
    return href;
  }
  return adrReadPathFromSlug(target.uuid, target.slug);
}

export function rewriteAdrAnchorHrefs(root: ParentNode): void {
  for (const anchor of root.querySelectorAll<HTMLAnchorElement>('a[href]')) {
    const href = anchor.getAttribute('href');
    if (!href) {
      continue;
    }
    const path = adrDisplayHref(href);
    if (path !== href) {
      anchor.setAttribute('href', path);
    }
    if (path.startsWith('/adrs/') && !anchor.hasAttribute('title')) {
      anchor.setAttribute('title', path);
    }
  }
}

export function createAdrLinkClickHandler(deps: AdrLinkClickHandlerDeps) {
  return (event: MouseEvent) => {
    if (event.button !== 0) {
      return;
    }
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
      return;
    }
    const target = event.target as HTMLElement | null;
    if (!target) {
      return;
    }
    const anchor = target.closest('a');
    if (!anchor) {
      return;
    }
    // In-page table-of-contents links are component-owned navigation, even
    // when they point at an ADR route with a fragment.
    if (anchor.hasAttribute('data-toc')) {
      return;
    }
    const href = anchor.getAttribute('href');
    if (!href) {
      return;
    }
    const parsed = parseAdrLinkTarget(href);
    if (parsed) {
      event.preventDefault();
      event.stopPropagation();
      deps.navigate(parsed);
      return;
    }
    if (isAdrShapedHref(href)) {
      event.preventDefault();
      event.stopPropagation();
      deps.notify();
    }
  };
}

