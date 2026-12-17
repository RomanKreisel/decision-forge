/**
 * Route-change focus management (plan B3). Focuses main content after navigation
 * unless a fragment, dialog/overlay, or in-dialog focus is active.
 */
export function focusMainContent(urlAfterRedirects: string): void {
  try {
    if (urlAfterRedirects.includes('#')) return;
    const active = globalThis.document?.activeElement;
    if (active?.closest?.('.cdk-overlay-container')) return;
    if (globalThis.document?.querySelector('.cdk-overlay-pane')) return;
    const main = globalThis.document?.getElementById('main-content');
    if (!main) return;
    main.focus({ preventScroll: true });
    main.scrollTo?.({ top: 0, behavior: 'auto' });
  } catch {
    // no-op in non-browser/test environments
  }
}
