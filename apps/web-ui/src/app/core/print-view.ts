const PRINT_POLL_INTERVAL_MS = 100;
const PRINT_POLL_TIMEOUT_MS = 15_000;

function preparePrintTab(tab: Window, message: string): void {
  try {
    const doc = tab.document;
    if (!doc?.body) {
      return;
    }
    doc.title = 'DecisionForge';
    const status = doc.createElement('p');
    status.textContent = message;
    status.style.cssText = 'font: 16px/1.5 system-ui, sans-serif; padding: 2rem; color: #333;';
    doc.body.replaceChildren(status);
  } catch {
    // Blocked or cross-origin: the tab still navigates when the request ends.
  }
}

/**
 * Opens a print tab synchronously inside the user gesture, shows `message`
 * while `loadURL` runs, and navigates to the print view when it resolves.
 * Returns the cancel function for `printWhenReady`, if a tab was opened.
 */
export async function openPrintTab(
  message: string,
  loadURL: () => Promise<string | undefined>,
): Promise<(() => void) | undefined> {
  const tab = typeof window === 'undefined' ? null : window.open('', '_blank');
  if (tab) {
    tab.opener = null;
    preparePrintTab(tab, message);
  }
  const url = await loadURL();
  if (url === undefined) {
    tab?.close();
    return undefined;
  }
  if (tab === null) {
    if (typeof window === 'undefined') {
      return undefined;
    }
    const opened = window.open(url, '_blank');
    if (!opened) {
      return undefined;
    }
    opened.opener = null;
    return printWhenReady(opened);
  }
  const cancel = printWhenReady(tab);
  tab.location.href = url;
  return cancel;
}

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
