const PRINT_POLL_INTERVAL_MS = 100;
const PRINT_POLL_TIMEOUT_MS = 15_000;

/**
 * Open the browser print dialog once the tab shows the print document.
 *
 * A `load` listener attached before navigation is lost with the old inner
 * window, so poll the same-origin WindowProxy instead. The caller owns the
 * returned cancel function (e.g. for component destruction).
 */
export function printWhenReady(
  tab: Window,
  intervalMs = PRINT_POLL_INTERVAL_MS,
  timeoutMs = PRINT_POLL_TIMEOUT_MS,
): () => void {
  const startedAt = Date.now();
  const timer = window.setInterval(() => {
    try {
      if (tab.closed) {
        window.clearInterval(timer);
        return;
      }
      const doc = tab.document;
      if (doc?.readyState === 'complete' && doc.querySelector('.df-print-document') !== null) {
        window.clearInterval(timer);
        tab.focus();
        tab.print();
        return;
      }
    } catch {
      // Cross-origin or closed: stop polling; the toolbar instruction remains.
      window.clearInterval(timer);
      return;
    }
    if (Date.now() - startedAt >= timeoutMs) {
      window.clearInterval(timer);
    }
  }, intervalMs);
  return () => window.clearInterval(timer);
}
