import { Component, DestroyRef, ElementRef, effect, inject, signal } from '@angular/core';
import { NgOptimizedImage, DOCUMENT } from '@angular/common';
import { AdrService } from '../../../core/adr.service';
import { SettingsService } from '../../../core/settings.service';
import { IntroStateService } from './intro-state.service';
import { VERSION } from '../../../core/version.token';

/** Minimum time the intro stays visible before it may fly out. */
export const INTRO_MIN_DISPLAY_MS = 300;
/** Minimum fallback before the overlay is removed if no transitionend arrives; the visual transition is 2080 ms. */
export const INTRO_FLYOUT_MS = 600;
/** Extra time after the longest CSS transition before the fallback removes the overlay. */
export const INTRO_TIMER_BUFFER_MS = 100;
/** A length divided by this yields the offset from an edge to the center of a rectangle. */
const HALF = 2;
/** Milliseconds in one second, for parsing computed CSS durations. */
const MS_PER_SECOND = 1000;

function prefersReducedMotion(): boolean {
  try {
    return typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  } catch {
    return false;
  }
}

/** The longest duration in a computed `transition-duration` list, in milliseconds. */
function maxTransitionMs(value: string): number {
  let max = 0;
  for (const part of value.split(',')) {
    const token = part.trim();
    const numeric = Number.parseFloat(token);
    if (!Number.isFinite(numeric)) continue;
    max = Math.max(max, token.endsWith('ms') ? numeric : numeric * MS_PER_SECOND);
  }
  return max;
}

@Component({
  selector: 'df-intro-overlay',
  imports: [NgOptimizedImage],
  templateUrl: './intro-overlay.component.html',
  styles: [`
    /* The intro flight runs at quarter speed (2080ms = 8 × the 260ms motion token) so the logo movement reads clearly. */
    :host { --df-intro-motion: calc(var(--df-motion-slow, 260ms) * 8); }
    .intro-overlay { position: fixed; inset: 0; z-index: 1000; display: flex; align-items: center; justify-content: center; transition: opacity var(--df-intro-motion) var(--df-ease-standard); cursor: pointer; }
    .intro-overlay--leaving { opacity: 0; }
    .intro-backdrop { position: absolute; inset: 0; background: var(--mat-sys-surface); transition: opacity var(--df-intro-motion) var(--df-ease-standard); }
    .intro-backdrop--hidden { opacity: 0; }
    .intro-content { display: flex; flex-direction: column; align-items: center; transition: transform var(--df-intro-motion) var(--df-ease-standard), opacity var(--df-intro-motion) var(--df-ease-standard); }
    .intro-content--leaving { opacity: 0; }
    .intro-logo { width: 256px; height: 256px; }
    .intro-brand { margin: 20px 0 0; font: var(--mat-sys-headline-medium); color: var(--mat-sys-on-surface); }
    .intro-version { font: var(--mat-sys-title-large); color: var(--mat-sys-on-surface-variant); margin-left: 10px; }
    @media (prefers-reduced-motion: reduce) {
      .intro-overlay, .intro-backdrop, .intro-content { transition: none; }
    }
  `],
})
export class IntroOverlayComponent {
  private readonly settings = inject(SettingsService);
  private readonly adrService = inject(AdrService);
  private readonly introState = inject(IntroStateService);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);
  private readonly document = inject(DOCUMENT);
  private readonly destroyRef = inject(DestroyRef);
  readonly version = inject(VERSION);

  readonly leaving = signal(false);
  readonly transform = signal('translate(0,0) scale(1)');

  private readonly minDisplayElapsed = signal(false);
  private played = false;

  constructor() {
    // Plan G1: first-visit only and reduced-motion friendly.
    if (prefersReducedMotion()) {
      this.introState.markDone();
      return;
    }
    const timer = setTimeout(() => this.minDisplayElapsed.set(true), INTRO_MIN_DISPLAY_MS);
    this.destroyRef.onDestroy(() => clearTimeout(timer));

    effect(() => {
      if (this.played) return;
      const status = this.adrService.adrs.status();
      const settled = this.settings.loaded() && (status === 'resolved' || status === 'error');
      if (!settled || !this.minDisplayElapsed()) return;
      this.played = true;
      this.fly();
    });
  }

  /** Clicking or tapping the splash skips the rest of the animation. */
  dismiss(): void {
    if (this.played && this.introState.done()) {
      return;
    }
    this.played = true;
    this.introState.markDone();
  }

  private fly(): void {
    const headerLogo = this.document.querySelector<HTMLElement>('.df-app-header .logo');
    const img = this.host.nativeElement.querySelector('img');
    if (headerLogo && img) {
      try {
        const target = headerLogo.getBoundingClientRect();
        const source = img.getBoundingClientRect();
        if (source.width > 0) {
          const scale = target.width / source.width;
          const x = target.left + target.width / HALF - (source.left + source.width / HALF);
          const y = target.top + target.height / HALF - (source.top + source.height / HALF);
          this.transform.set(`translate(${x}px, ${y}px) scale(${scale})`);
        }
      } catch {
        // ignore measurement failures
      }
    }
    this.leaving.set(true);

    const content = this.host.nativeElement.querySelector<HTMLElement>('.intro-content');
    let finished = false;
    const finish = () => {
      if (finished) return;
      finished = true;
      this.introState.markDone();
    };
    const onTransitionEnd = (event: TransitionEvent) => {
      if (event.target === content) finish();
    };
    content?.addEventListener('transitionend', onTransitionEnd);

    // Mark done when the visual flight ends, with a timeout as a fallback for
    // browsers that do not fire transitionend. The fallback follows the actual
    // CSS duration so a theme change cannot cut the animation short.
    const transitionMs = content ? maxTransitionMs(getComputedStyle(content).transitionDuration) : 0;
    const fallback = setTimeout(finish, Math.max(INTRO_FLYOUT_MS, transitionMs + INTRO_TIMER_BUFFER_MS));
    this.destroyRef.onDestroy(() => {
      content?.removeEventListener('transitionend', onTransitionEnd);
      clearTimeout(fallback);
    });
  }
}
