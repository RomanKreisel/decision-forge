/**
 * Prompts before the browser unloads the tab while `isDirty()` reports unsaved
 * changes. The router guard only runs on in-app navigation; a refresh or tab
 * close bypasses it, so editors register this alongside their canDeactivate
 * logic.
 */
export function installBeforeUnloadPrompt(isDirty: () => boolean): () => void {
  if (typeof window === 'undefined') {
    return () => undefined;
  }
  const handler = (event: BeforeUnloadEvent): void => {
    if (!isDirty()) {
      return;
    }
    event.preventDefault();
    event.returnValue = '';
  };
  window.addEventListener('beforeunload', handler);
  return () => window.removeEventListener('beforeunload', handler);
}
