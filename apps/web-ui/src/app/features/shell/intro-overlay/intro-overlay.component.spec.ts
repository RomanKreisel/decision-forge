import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { signal, type Signal } from '@angular/core';
import {
  IntroOverlayComponent,
  INTRO_FLYOUT_MS,
  INTRO_MIN_DISPLAY_MS,
  INTRO_TIMER_BUFFER_MS,
} from './intro-overlay.component';
import { IntroStateService } from './intro-state.service';
import { SettingsService } from '../../../core/settings.service';
import { AdrService } from '../../../core/adr.service';
import { VERSION } from '../../../core/version.token';

type Status = 'loading' | 'resolved' | 'error';

describe('IntroOverlayComponent', () => {
  let settingsLoaded: ReturnType<typeof signal<boolean>>;
  let adrStatus: ReturnType<typeof signal<Status>>;
  let introState: IntroStateService;

  beforeEach(() => {
    vi.useFakeTimers();
    try { sessionStorage.removeItem('df.intro.seen'); } catch {}
    vi.stubGlobal('matchMedia', vi.fn().mockReturnValue({
      matches: false,
      media: '',
      onchange: null,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
      dispatchEvent: vi.fn(),
    }));
    settingsLoaded = signal(false);
    adrStatus = signal<Status>('loading');

    TestBed.configureTestingModule({
      providers: [
        { provide: VERSION, useValue: signal('0.1.0') },
        { provide: SettingsService, useValue: { loaded: settingsLoaded, apiBaseUrl: signal('') } as unknown as SettingsService },
        {
          provide: AdrService,
          useValue: {
            adrs: {
              status: adrStatus as Signal<Status>,
              hasValue: () => adrStatus() === 'resolved',
              isLoading: () => adrStatus() === 'loading',
            },
          } as unknown as AdrService,
        },
      ],
    });
    introState = TestBed.inject(IntroStateService);
    introState.done.set(false);
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllGlobals();
  });

  function create(): IntroOverlayComponent {
    const fixture = TestBed.createComponent(IntroOverlayComponent);
    fixture.detectChanges();
    return fixture.componentInstance;
  }

  it('stays visible while settings or the corpus are still loading', () => {
    const component = create();
    vi.advanceTimersByTime(INTRO_MIN_DISPLAY_MS);
    TestBed.flushEffects();
    expect(component.leaving()).toBe(false);

    settingsLoaded.set(true);
    adrStatus.set('loading');
    TestBed.flushEffects();
    expect(component.leaving()).toBe(false);
  });

  it('flies out once settings and the corpus are resolved', () => {
    const component = create();
    vi.advanceTimersByTime(INTRO_MIN_DISPLAY_MS);
    settingsLoaded.set(true);
    adrStatus.set('resolved');
    TestBed.flushEffects();

    expect(component.leaving()).toBe(true);
    expect(introState.done()).toBe(false);

    vi.advanceTimersByTime(INTRO_FLYOUT_MS + INTRO_TIMER_BUFFER_MS);
    expect(introState.done()).toBe(true);
  });

  it('flies out on a load error so the overlay cannot trap the user', () => {
    const component = create();
    vi.advanceTimersByTime(INTRO_MIN_DISPLAY_MS);
    settingsLoaded.set(true);
    adrStatus.set('error');
    TestBed.flushEffects();

    expect(component.leaving()).toBe(true);
  });

  it('dismisses immediately when the overlay is clicked', () => {
    const fixture = TestBed.createComponent(IntroOverlayComponent);
    fixture.detectChanges();
    const overlay = fixture.nativeElement.querySelector('.intro-overlay') as HTMLElement;
    overlay.click();
    expect(introState.done()).toBe(true);
  });
});
