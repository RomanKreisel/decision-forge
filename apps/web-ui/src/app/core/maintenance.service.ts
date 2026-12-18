import { Injectable, signal } from '@angular/core';
import {
  cleanupLocalData,
  getMaintenanceStatus,
  getRecalculateSidecarsJob,
  recalculateSidecars,
  type CleanupScopeResult,
  type MaintenanceStatusBody,
  type SidecarRecalculationProgressBody,
  type SidecarRecalculationResultBody,
} from './api/generated';

export type MaintenanceScope = 'cache' | 'orphans';

const RECALCULATE_POLL_MS = 500;

function delay(milliseconds: number): Promise<void> {
  return new Promise(resolve => setTimeout(resolve, milliseconds));
}

/**
 * One maintenance surface shared by the settings dialog and the CLI: the same
 * scope names, the same inventory, and the same confirmation requirement.
 */
@Injectable({ providedIn: 'root' })
export class MaintenanceService {
  private readonly statusSignal = signal<MaintenanceStatusBody | undefined>(undefined);
  private readonly runningSignal = signal(false);
  private readonly recalculatingSignal = signal(false);
  private readonly recalculateProgressSignal = signal<SidecarRecalculationProgressBody | undefined>(undefined);
  private readonly errorSignal = signal<string | null>(null);

  readonly status = this.statusSignal.asReadonly();
  readonly running = this.runningSignal.asReadonly();
  readonly recalculating = this.recalculatingSignal.asReadonly();
  readonly recalculateProgress = this.recalculateProgressSignal.asReadonly();
  readonly error = this.errorSignal.asReadonly();

  async load(): Promise<void> {
    try {
      const result = await getMaintenanceStatus();
      if (result.error || !result.data) {
        this.errorSignal.set('settings.localData.loadFailed');
        return;
      }
      this.errorSignal.set(null);
      this.statusSignal.set(result.data);
    } catch {
      this.errorSignal.set('settings.localData.loadFailed');
    }
  }

  /** Deletes the given scopes after the dialog confirmed the listed counts. */
  async cleanup(scopes: MaintenanceScope[]): Promise<CleanupScopeResult[]> {
    this.runningSignal.set(true);
    try {
      const result = await cleanupLocalData({ body: { scopes, dryRun: false, confirm: true } });
      if (result.error || !result.data) {
        this.errorSignal.set('settings.localData.cleanupFailed');
        return [];
      }
      this.errorSignal.set(null);
      await this.load();
      return result.data.results ?? [];
    } catch {
      this.errorSignal.set('settings.localData.cleanupFailed');
      return [];
    } finally {
      this.runningSignal.set(false);
    }
  }

  /** Starts a full sidecar rebuild; the cache is cleared first. */
  async recalculate(): Promise<SidecarRecalculationResultBody | undefined> {
    return this.updateSidecars('all');
  }

  /** Creates only missing or outdated sidecars without clearing the cache. */
  async updateMissing(): Promise<SidecarRecalculationResultBody | undefined> {
    return this.updateSidecars('missing');
  }

  /**
   * Starts a background sidecar update and polls it until it finishes. Every
   * poll carries the refreshed inventory, so the cache counts and size update
   * while the percentage advances.
   */
  private async updateSidecars(mode: 'all' | 'missing'): Promise<SidecarRecalculationResultBody | undefined> {
    this.recalculatingSignal.set(true);
    this.recalculateProgressSignal.set({ percent: 0, completed: 0, total: 0, message: 'waiting to start' });
    try {
      const started = await recalculateSidecars({ query: { mode } });
      if (started.error || !started.data) {
        this.errorSignal.set('settings.localData.recalculateFailed');
        return undefined;
      }
      for (;;) {
        await delay(RECALCULATE_POLL_MS);
        const polled = await getRecalculateSidecarsJob({ path: { jobId: started.data.jobId } });
        if (polled.error || !polled.data) {
          this.errorSignal.set('settings.localData.recalculateFailed');
          return undefined;
        }
        const job = polled.data;
        if (job.status?.scopes?.length) {
          this.statusSignal.set(job.status);
        }
        this.recalculateProgressSignal.set(job.progress);
        if (job.state === 'succeeded') {
          this.errorSignal.set(null);
          return job.result ?? { embeddings: 0, summaries: 0 };
        }
        if (job.state === 'failed') {
          this.errorSignal.set('settings.localData.recalculateFailed');
          return undefined;
        }
      }
    } catch {
      this.errorSignal.set('settings.localData.recalculateFailed');
      return undefined;
    } finally {
      this.recalculatingSignal.set(false);
    }
  }

  scopeCount(scope: MaintenanceScope): number {
    return this.statusSignal()?.scopes?.find(entry => entry.scope === scope)?.count ?? 0;
  }

  scopeBytes(scope: MaintenanceScope): number {
    return this.statusSignal()?.scopes?.find(entry => entry.scope === scope)?.bytes ?? 0;
  }
}
