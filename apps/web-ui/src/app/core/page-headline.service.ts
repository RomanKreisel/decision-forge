import { Injectable, signal, type Signal } from '@angular/core';

@Injectable({ providedIn: 'root' })
export class PageHeadlineService {
  private readonly _headline = signal<string>('Decision Forge');
  private readonly _canRefresh = signal<boolean>(false);
  private refreshFn: (() => void) | null = null;

  readonly headline: Signal<string> = this._headline.asReadonly();
  readonly canRefresh: Signal<boolean> = this._canRefresh.asReadonly();

  setHeadline(text: string): void {
    this._headline.set(text);
  }

  registerRefresh(fn: (() => void) | null): void {
    this.refreshFn = fn;
    this._canRefresh.set(fn !== null);
  }

  refresh(): void {
    this.refreshFn?.();
  }
}
