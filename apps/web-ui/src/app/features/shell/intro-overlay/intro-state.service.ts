import { Injectable, signal } from '@angular/core';

/**
 * Session storage is intentional: the intro is shown once per tab session.
 * `localStorage` would suppress it across sessions instead of only within one.
 */
const SEEN_KEY = 'df.intro.seen';

function wasSeen(): boolean {
  try {
    return globalThis.sessionStorage?.getItem(SEEN_KEY) === '1';
  } catch {
    return false;
  }
}

/** The intro belongs to the main ADR list only; deep links skip it. */
function isMainEntryPath(): boolean {
  try {
    const path = globalThis.location?.pathname ?? '/';
    return path === '' || path === '/';
  } catch {
    return true;
  }
}

@Injectable({ providedIn: 'root' })
export class IntroStateService {
  readonly done = signal(wasSeen());

  constructor() {
    if (!this.done() && !isMainEntryPath()) {
      this.markDone();
    }
  }

  markDone(): void {
    try {
      globalThis.sessionStorage?.setItem(SEEN_KEY, '1');
    } catch {
      // ignore
    }
    this.done.set(true);
  }
}
