import { Injectable, signal } from '@angular/core';

/**
 * Broadcasts writes that happen outside the normal list/editor flows — agent
 * changes kept or reverted by the chat — so open views refresh immediately
 * instead of showing stale data.
 *
 * Readers subscribe by reading `adrRevision()` inside an effect; the touched
 * ADR UUIDs let the editor reload only when its own document changed.
 */
@Injectable({ providedIn: 'root' })
export class DataRefreshService {
  private readonly revision = signal(0);
  private readonly corpus = signal(0);
  private readonly adrIds = signal<ReadonlySet<string>>(new Set());
  private readonly changes = signal(0);

  /** Increments after each external ADR write. */
  readonly adrRevision = this.revision.asReadonly();
  /** Increments when a watcher report says the corpus changed outside the app. */
  readonly corpusRevision = this.corpus.asReadonly();
  /** Increments when the change journal changes (apply, keep, revert, settle). */
  readonly changesRevision = this.changes.asReadonly();
  /** ADR UUIDs touched by the most recent write. */
  readonly changedAdrIds = this.adrIds.asReadonly();

  notifyAdrWrite(uuids: readonly string[]): void {
    this.adrIds.set(new Set(uuids));
    this.revision.update((value) => value + 1);
    this.changes.update((value) => value + 1);
  }

  /** The change journal gained, kept, or reverted a change. */
  notifyChangesChange(): void {
    this.changes.update((value) => value + 1);
  }

  /** A watcher report: any file in the corpus may have changed. */
  notifyCorpusChange(): void {
    this.corpus.update((value) => value + 1);
  }
}
