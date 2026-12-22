import { Injectable, computed, inject, signal } from '@angular/core';
import {
  getAiChange,
  keepAiChange,
  keepAiChangeBlock,
  keepAiChangeGroup,
  keepAllAiChanges,
  listAiChanges,
  restoreAiChange,
  revertAiChange,
  revertAiChangeBlock,
  revertAiChangeGroup,
  revertAllAiChanges,
} from './api/generated';
import type {
  ChangeActionResultBody,
  ChangeBlockBody,
  ChangeDetailBody as ApiChangeDetailBody,
  ChangeGroupBody as ApiChangeGroupBody,
  ChangeRecordBody as ApiChangeRecordBody,
  RestoreChangeBody,
} from './api/generated';
import { DataRefreshService } from './data-refresh.service';
import { LogService } from './log.service';
import { HTTP_CONFLICT, HTTP_NOT_FOUND } from './http-status';

export type { ChangeActionResultBody, ChangeBlockBody, RestoreChangeBody };

/** Generated list record plus the detail-only content the review page merges in. */
export type ChangeRecordBody = ApiChangeRecordBody & {
  oldContent?: string;
  newContent?: string;
  diff?: string;
  reverseDiff?: string;
};

/** Generated detail body; title/blockCount are retained when merged with a list record. */
export type ChangeDetailBody = ApiChangeDetailBody & {
  title?: string;
  blockCount?: number;
};

/** Generated group with its nullable records normalized to an array for the UI. */
export type ChangeGroupBody = Omit<ApiChangeGroupBody, 'records'> & {
  records: ChangeRecordBody[];
};

export interface ChangeListBody {
  revision: number;
  groups: ChangeGroupBody[];
}

/** Derived state of a recorded change, including legacy display-only states. */
export type ChangeRecordState = ChangeRecordBody['state'] | 'pruned' | 'settled';

interface GeneratedResult {
  error?: unknown;
  response?: Response;
}

/**
 * Server-owned change journal client. The list is the single source of truth
 * for chat cards, the drawer panel, and the `/changes` page; every mutation
 * reloads it so the derived state (pending/kept/reverted/stale/blocked)
 * cannot drift between surfaces.
 */
@Injectable({ providedIn: 'root' })
export class ChangesService {
  private readonly dataRefresh = inject(DataRefreshService);
  private readonly log = inject(LogService).getInstance('ChangesService');

  private readonly listSignal = signal<ChangeListBody>({ revision: 0, groups: [] });
  private readonly detailSignal = signal<ReadonlyMap<string, ChangeDetailBody>>(new Map());
  private readonly loadingSignal = signal(false);
  private readonly errorSignal = signal<string | null>(null);
  private readonly busySignal = signal<string | null>(null);

  readonly list = this.listSignal.asReadonly();
  readonly groups = computed<ChangeGroupBody[]>(() =>
    this.list().groups.filter((group) => group.records.length > 0));
  readonly loading = this.loadingSignal.asReadonly();
  readonly error = this.errorSignal.asReadonly();
  readonly busy = this.busySignal.asReadonly();
  readonly revision = computed(() => this.list().revision);

  /** Flattens every group into record order (write order per group). */
  readonly records = computed<ChangeRecordBody[]>(() => this.groups().flatMap((group) => group.records));

  /**
   * Undecided records. `blocked` records are still undecided: the batch
   * actions plan them together and can restore a state a single record cannot.
   */
  readonly pendingRecords = computed<ChangeRecordBody[]>(() =>
    this.records().filter((record) => record.state === 'pending' || record.state === 'blocked'),
  );
  /** Number of changes a clear-conversation settles permanently. */
  readonly pendingCount = computed(() => this.pendingRecords().length);

  readonly byId = computed<ReadonlyMap<string, ChangeRecordBody>>(
    () => new Map(this.records().map((record) => [record.id, record])),
  );
  readonly groupById = computed<ReadonlyMap<string, ChangeGroupBody>>(
    () => new Map(this.groups().map((group) => [group.id, group])),
  );

  record(id: string): ChangeRecordBody | undefined {
    return this.byId().get(id);
  }

  /** Full detail for one record, if it was fetched. */
  detail(id: string): ChangeDetailBody | undefined {
    return this.detailSignal().get(id);
  }

  /** Fetches and caches the detail (blocks, diffs, preview content). */
  async loadDetail(id: string): Promise<void> {
    if (this.detailSignal().has(id)) {
      return;
    }
    try {
      const result = await getAiChange({ path: { changeId: id } });
      const status = result.response?.status;
      if (result.error || result.data === undefined) {
        this.log.warn('loading change detail failed', result.error ?? status);
        return;
      }
      if (result.data.id === id) {
        this.detailSignal.update((current) => new Map(current).set(id, result.data));
      }
    } catch (err) {
      this.log.warn('loading change detail failed', err);
    }
  }

  group(id: string): ChangeGroupBody | undefined {
    return this.groupById().get(id);
  }

  /** Records for a group, in write order. */
  recordsOf(groupId: string): ChangeRecordBody[] {
    return this.group(groupId)?.records ?? [];
  }

  /** True while a change still has undo available (no actions otherwise). */
  revertible(record: ChangeRecordBody | undefined): boolean {
    return record?.state === 'pending';
  }

  async load(): Promise<void> {
    this.loadingSignal.set(true);
    try {
      const result = await listAiChanges();
      if (result.error || result.data === undefined) {
        throw new Error('errors.chat.changesFailed', {
          cause: { status: result.response?.status },
        });
      }
      this.listSignal.set({
        revision: result.data.revision,
        groups: (result.data.groups ?? []).map(normalizeGroup).filter((group) => group.records.length > 0),
      });
      this.detailSignal.set(new Map());
      this.errorSignal.set(null);
    } catch (err) {
      this.errorSignal.set('errors.chat.changesFailed');
      this.log.warn('loading changes failed', err);
    } finally {
      this.loadingSignal.set(false);
    }
  }

  async keep(recordId: string): Promise<boolean> {
    return this.mutate(recordId, () => keepAiChange({ path: { changeId: recordId } }));
  }

  async revert(recordId: string): Promise<boolean> {
    return this.mutate(recordId, () => revertAiChange({ path: { changeId: recordId } }));
  }

  async keepBlock(recordId: string, blockId: string): Promise<boolean> {
    return this.mutate(recordId, () =>
      keepAiChangeBlock({ path: { changeId: recordId, blockId } }));
  }

  async revertBlock(recordId: string, blockId: string): Promise<boolean> {
    return this.mutate(recordId, () =>
      revertAiChangeBlock({ path: { changeId: recordId, blockId } }));
  }

  async keepGroup(groupId: string): Promise<boolean> {
    return this.mutate(groupId, () => keepAiChangeGroup({ path: { groupId } }));
  }

  async revertGroup(groupId: string): Promise<boolean> {
    return this.mutate(groupId, () => revertAiChangeGroup({ path: { groupId } }));
  }

  /** Keeps every stored change and drops all undo records. */
  async keepAll(): Promise<boolean> {
    return this.mutate(
      '__all__',
      () => keepAllAiChanges(),
      this.allAdrUuids(),
    );
  }

  /** Reverts every stored change newest-first, stopping on the first conflict. */
  async revertAll(): Promise<boolean> {
    const affected = this.allAdrUuids();
    let partial = false;
    this.busySignal.set('__all__');
    try {
      const result = await revertAllAiChanges();
      const status = result.response?.status;
      if (result.error || result.data === undefined) {
        this.errorSignal.set(this.mutationErrorKey(status));
        this.log.warn('revert all failed', result.error ?? status);
        return false;
      }
      if ((result.data.failed?.length ?? 0) > 0) {
        partial = true;
      }
    } catch (err) {
      this.errorSignal.set(this.mutationErrorKey(undefined));
      this.log.warn('revert all failed', err);
      return false;
    } finally {
      this.busySignal.set(null);
    }
    this.dataRefresh.notifyChangesChange();
    await this.load();
    // load() clears the error on success; keep the partial-revert warning so
    // the user sees which conflicts remain. A load failure keeps its own error.
    if (partial && this.errorSignal() === null) {
      this.errorSignal.set('changes.partialRevert');
    }
    this.notifyAdrWrites(affected);
    return true;
  }

  /** Restores the target file to its state before this record. */
  async restore(recordId: string, body: RestoreChangeBody): Promise<boolean> {
    return this.mutate(recordId, () => restoreAiChange({
      path: { changeId: recordId },
      body,
    }));
  }

  /** Records of the same target written after `record`. */
  laterRecords(record: ChangeRecordBody): ChangeRecordBody[] {
    return this.records().filter((candidate) => {
      if (candidate.path !== record.path) {
        return false;
      }
      return candidate.sequence > record.sequence;
    });
  }

  /**
   * A later record the user explicitly kept. Restoring past it must be a
   * second, explicit confirmation (`discardKept`).
   */
  keptAfter(record: ChangeRecordBody): ChangeRecordBody | undefined {
    return this.laterRecords(record).find((candidate) => candidate.state === 'kept');
  }

  private async mutate(
    key: string,
    request: () => Promise<GeneratedResult>,
    affected = this.uuidsForKey(key),
  ): Promise<boolean> {
    this.busySignal.set(key);
    try {
      const result = await request();
      if (result.error) {
        this.errorSignal.set(this.mutationErrorKey(result.response?.status));
        this.log.warn('change mutation failed', result.error);
        return false;
      }
      this.errorSignal.set(null);
    } catch (err) {
      this.errorSignal.set(this.mutationErrorKey(undefined));
      this.log.warn('change mutation failed', err);
      return false;
    } finally {
      this.busySignal.set(null);
    }
    this.dataRefresh.notifyChangesChange();
    await this.load();
    this.notifyAdrWrites(affected);
    return true;
  }

  /** ADR UUIDs a record or group mutation can write. */
  private uuidsForKey(key: string): string[] {
    const record = this.record(key);
    if (record !== undefined) {
      return record.adrUuid === undefined || record.adrUuid === '' ? [] : [record.adrUuid];
    }
    const group = this.group(key);
    return (group?.records ?? [])
      .map((candidate) => candidate.adrUuid)
      .filter((uuid): uuid is string => typeof uuid === 'string' && uuid !== '');
  }

  private allAdrUuids(): string[] {
    return this.records()
      .map((record) => record.adrUuid)
      .filter((uuid): uuid is string => typeof uuid === 'string' && uuid !== '');
  }

  /** Tells open views that the changed ADR files moved on disk. */
  private notifyAdrWrites(uuids: readonly string[]): void {
    if (uuids.length > 0) {
      this.dataRefresh.notifyAdrWrite(uuids);
    }
  }

  private mutationErrorKey(status: number | undefined): string {
    if (status === HTTP_NOT_FOUND) {
      return 'errors.chat.changeGone';
    }
    if (status === HTTP_CONFLICT) {
      return 'errors.chat.changeConflict';
    }
    return 'errors.chat.revertFailed';
  }
}

function normalizeGroup(group: ApiChangeGroupBody): ChangeGroupBody {
  return {
    ...group,
    records: (group.records ?? []).map((record) => ({
      ...record,
      blocks: record.blocks ?? [],
    })),
  };
}
