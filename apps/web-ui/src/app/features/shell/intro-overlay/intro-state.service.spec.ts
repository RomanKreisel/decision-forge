import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { IntroStateService } from './intro-state.service';

function memoryStorage(): Storage {
  const m = new Map<string, string>();
  return { get length() { return m.size; }, clear: () => m.clear(), getItem: (k) => m.get(k) ?? null, key: (i) => [...m.keys()][i] ?? null, removeItem: (k) => m.delete(k), setItem: (k, v) => m.set(k, String(v)) } as Storage;
}

describe('IntroStateService', () => {
  beforeEach(() => vi.stubGlobal('sessionStorage', memoryStorage()));
  afterEach(() => { sessionStorage.clear(); vi.unstubAllGlobals(); TestBed.resetTestingModule(); });

  it('starts not done when session flag is absent', () => {
    sessionStorage.removeItem('df.intro.seen');
    const svc = TestBed.inject(IntroStateService);
    expect(svc.done()).toBe(false);
  });

  it('marks done and persists the session flag', () => {
    const svc = TestBed.inject(IntroStateService);
    svc.markDone();
    expect(svc.done()).toBe(true);
    expect(sessionStorage.getItem('df.intro.seen')).toBe('1');
  });
});
