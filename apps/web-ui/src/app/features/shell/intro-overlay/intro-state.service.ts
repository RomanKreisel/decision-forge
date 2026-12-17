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

@Injectable({ providedIn: 'root' })
export class IntroStateService {
  readonly done = signal(wasSeen());

  markDone(): void {
    try {
      globalThis.sessionStorage?.setItem(SEEN_KEY, '1');
    } catch {
      // ignore
    }
    this.done.set(true);
  }
}
