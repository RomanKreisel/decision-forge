import { Injectable, computed, effect, inject, signal } from '@angular/core';
import { fixAdrLint, lintAdrs } from './api/generated';
import type { FixLintBody, LintReportBody } from './api/generated';
import { DataRefreshService } from './data-refresh.service';
import { LogService } from './log.service';

const DEBOUNCE_MS = 300;

/**
 * Corpus lint state: the badge count, the /lint page, and the editor filename
 * banner read this one report. Refreshes are event-driven (revision signals,
 * window focus, explicit calls after apply/discard/revert/fix), debounced, and
 * coalesced to one in-flight request; stale responses are ignored by sequence.
 */
@Injectable({ providedIn: 'root' })
export class LintService {
  private readonly refresh = inject(DataRefreshService);
  private readonly log = inject(LogService).getInstance('LintService');

  private readonly reportSignal = signal<LintReportBody | undefined>(undefined);
  private readonly fixReportSignal = signal<FixLintBody | undefined>(undefined);
  private readonly fixingSignal = signal(false);
  private readonly staleSignal = signal(false);
  private readonly loadedSignal = signal(false);

  private timer: ReturnType<typeof setTimeout> | undefined;
  private inFlight = false;
  private queued = false;
  private sequence = 0;

  readonly report = this.reportSignal.asReadonly();
  readonly lastFixReport = this.fixReportSignal.asReadonly();
  readonly fixing = this.fixingSignal.asReadonly();
  readonly stale = this.staleSignal.asReadonly();
  readonly loaded = this.loadedSignal.asReadonly();

  readonly files = computed(() => this.report()?.files ?? []);
  readonly errorCount = computed(() => this.report()?.errorCount ?? 0);
  readonly warningCount = computed(() => this.report()?.warningCount ?? 0);
  readonly fixableCount = computed(() => this.report()?.fixableCount ?? 0);
  readonly totalCount = computed(() => this.errorCount() + this.warningCount());
  readonly clean = computed(() => this.loaded() && this.totalCount() === 0);

  constructor() {
    effect(() => {
      this.refresh.adrRevision();
      this.refresh.corpusRevision();
      this.schedule();
    });
    if (typeof window !== 'undefined') {
      window.addEventListener('focus', () => this.schedule());
    }
  }

  start(): void {
    this.schedule();
  }

  refreshNow(): void {
    this.schedule(0);
  }

  private schedule(delay = DEBOUNCE_MS): void {
    if (this.timer !== undefined) {
      clearTimeout(this.timer);
    }
    this.timer = setTimeout(() => {
      this.timer = undefined;
      void this.load();
    }, delay);
  }

  private async load(): Promise<void> {
    if (this.inFlight) {
      this.queued = true;
      return;
    }
    this.inFlight = true;
    const seq = ++this.sequence;
    try {
      const result = await lintAdrs();
      if (seq !== this.sequence) {
        this.staleSignal.set(true);
        return;
      }
      if (result.error || !result.data) {
        this.staleSignal.set(true);
        return;
      }
      this.reportSignal.set(result.data);
      this.loadedSignal.set(true);
      this.staleSignal.set(false);
    } catch (err) {
      this.staleSignal.set(true);
      this.log.warn('lint report failed', err);
    } finally {
      this.inFlight = false;
      if (this.queued) {
        this.queued = false;
        this.schedule(0);
      }
    }
  }

  async fix(): Promise<FixLintBody | undefined> {
    if (this.fixingSignal()) {
      return undefined;
    }
    this.fixingSignal.set(true);
    try {
      const result = await fixAdrLint();
      if (result.error || !result.data) {
        return undefined;
      }
      this.fixReportSignal.set(result.data);
      this.refresh.notifyCorpusChange();
      await this.load();
      return result.data;
    } catch (err) {
      this.log.warn('lint fix failed', err);
      return undefined;
    } finally {
      this.fixingSignal.set(false);
    }
  }
}
