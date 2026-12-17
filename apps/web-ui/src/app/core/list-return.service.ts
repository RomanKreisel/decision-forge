import { DestroyRef, Injectable, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router } from '@angular/router';
import { filter } from 'rxjs';

/**
 * Remembers the last full ADR list/search URL (path and query) so the ADRs tab
 * and brand return to the filtered list instead of a reset one. A cold deep
 * link has no list history and falls back to `/`.
 */
@Injectable({ providedIn: 'root' })
export class ListReturnService {
  private readonly router = inject(Router);
  private readonly destroyRef = inject(DestroyRef);
  private readonly lastListUrl = signal<string | null>(this.asListUrl(this.router.url));

  constructor() {
    this.router.events
      .pipe(
        filter((event): event is NavigationEnd => event instanceof NavigationEnd),
        takeUntilDestroyed(this.destroyRef),
      )
      .subscribe((event) => {
        const url = this.asListUrl(event.urlAfterRedirects);
        if (url !== null) {
          this.lastListUrl.set(url);
        }
      });
  }

  /** The last list URL with its filters/search, or `/` without list history. */
  target(): string {
    return this.lastListUrl() ?? '/';
  }

  private asListUrl(url: string): string | null {
    const path = url.split('?')[0]?.split('#')[0] ?? '';
    if (path === '/') {
      return url;
    }
    return path === '' ? '/' : null;
  }
}
