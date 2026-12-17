import { TestBed } from '@angular/core/testing';
import { describe, expect, it, vi } from 'vitest';
import { initializeApp } from './app.config';
import { UiPreferencesService } from './core/ui-preferences.service';
import { WebLifecycleService } from './core/web-lifecycle.service';

/**
 * Regression: a fresh `dfcli web` start carries a one-time `#bootstrap=`
 * fragment. `GET /api/ui-state` must not be issued until the cookie exchange
 * has finished, otherwise it answers 401 and the app always warns that the
 * defaults were used.
 */
describe('initializeApp', () => {
  function setup(lifecycleInit: () => Promise<void>) {
    const calls: string[] = [];
    const lifecycle = {
      init: vi.fn(async () => {
        calls.push('lifecycle:start');
        await lifecycleInit();
        calls.push('lifecycle:end');
      }),
    };
    const preferences = {
      init: vi.fn(async () => {
        calls.push('preferences');
      }),
    };
    TestBed.configureTestingModule({
      providers: [
        { provide: WebLifecycleService, useValue: lifecycle },
        { provide: UiPreferencesService, useValue: preferences },
      ],
    });
    return { calls, lifecycle, preferences };
  }

  it('loads preferences only after the session bootstrap completed', async () => {
    let finishBootstrap: () => void = () => undefined;
    const bootstrapped = new Promise<void>((resolve) => {
      finishBootstrap = resolve;
    });
    const { calls, lifecycle, preferences } = setup(() => bootstrapped);

    const running = TestBed.runInInjectionContext(initializeApp);
    await Promise.resolve();

    expect(lifecycle.init).toHaveBeenCalledTimes(1);
    expect(preferences.init).not.toHaveBeenCalled();

    finishBootstrap();
    await running;

    expect(preferences.init).toHaveBeenCalledTimes(1);
    expect(calls).toEqual(['lifecycle:start', 'lifecycle:end', 'preferences']);
  });

  it('still loads preferences when the session probe fails', async () => {
    const { preferences } = setup(() => Promise.reject(new Error('backend unreachable')));

    await expect(TestBed.runInInjectionContext(initializeApp)).resolves.toBeUndefined();

    expect(preferences.init).toHaveBeenCalledTimes(1);
  });
});
