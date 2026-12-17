import { Injectable, computed, inject, signal, type Signal } from '@angular/core';
import { AdrService } from './adr.service';

@Injectable({ providedIn: 'root' })
export class LoadingIndicatorService {
  private readonly adrs = inject(AdrService);
  private readonly tracked = signal<readonly Signal<boolean>[]>([]);

  readonly anyLoading = computed(() => {
    if (this.adrs.adrs.isLoading()) {
      return true;
    }
    return this.tracked().some(s => s());
  });

  track(s: Signal<boolean>): () => void {
    let removed = false;
    this.tracked.update(arr => [...arr, s]);
    return () => {
      if (removed) {
        return;
      }
      removed = true;
      this.tracked.update(arr => {
        const idx = arr.indexOf(s);
        return idx < 0 ? arr : [...arr.slice(0, idx), ...arr.slice(idx + 1)];
      });
    };
  }
}
