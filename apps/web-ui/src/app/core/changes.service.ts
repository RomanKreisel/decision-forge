import { Injectable, computed, inject, signal } from '@angular/core';
import { HttpClient, HttpErrorResponse } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';
import { DataRefreshService } from './data-refresh.service';
import { LogService } from './log.service';
import { HTTP_CONFLICT, HTTP_NOT_FOUND } from './http-status';

/** One keep/revert decision unit inside a change record. */
export interface ChangeBlockBody {
  id: string;
  path?: string;
  oldStartLine: number;
  oldLineCount: number;
  newStartLine: number;
  newLineCount: number;
  oldText: string;
  newText: string;
  /** Up to two unchanged lines above the block. */
  beforeText?: string;
  /** Up to two unchanged lines below the block. */
  afterText?: string;
  state?: ChangeRecordState;
}

/** Derived state of a recorded change (server-computed, never stored verbatim). */
export type ChangeRecordState = 'pending' | 'kept' | 'reverted' | 'stale' | 'blocked' | 'pruned' | 'settled';

/** One tool call's write to one file. */
export interface ChangeRecordBody {
  id: string;
  groupId: string;
  runId: string;
  turnId: string;
  timestamp: string;
  sequence?: number;
  target: 'adr' | 'template';
  operation: 'create' | 'update' | 'delete';
  path: string;
  /** Current ADR title, or the template name. */
  title?: string;
  adrUuid?: string;
  templateName?: string;
  state: ChangeRecordState;
  added: number;
  removed: number;
  /** Number of reviewable blocks; the list does not carry the blocks themselves. */
  blockCount?: number;
  blocks?: ChangeBlockBody[];
  diff?: string;
  reverseDiff?: string;
  oldContent?: string;
  newContent?: string;
  /** Records that block this record's revert (state `blocked`). */
  blockedBy?: string[];
  /** Why restoring this record alone would leave the corpus invalid. */
  blockedReason?: string;
  /** Non-fatal consequence of reverting this record (e.g. a dangling link). */
  restoreWarning?: string;
  /** Human-readable reason key or text for a withdrawn undo. */
  staleReason?: string;
}

/** Every record produced by one tool call. */
export interface ChangeGroupBody {
  id: string;
  summary: string;
  runId: string;
  turnId: string;
  timestamp: string;
  records: ChangeRecordBody[];
  autoKept?: number;
}

export interface ChangeListBody {
  revision: number;
  groups: ChangeGroupBody[];
}

/** Full detail of one record: list records carry no diff or content. */
export interface ChangeDetailBody extends ChangeRecordBody {
  blocks: ChangeBlockBody[];
  diff: string;
  reverseDiff: string;
  oldContent: string;
  newContent: string;
}

export interface RestoreChangeBody {
  confirm: boolean;
  discardKept: boolean;
}

export interface ChangeActionResultBody {
  recordIds: string[];
  kept?: string[];
  reverted?: string[];
  failed?: string[];
}

/**
 * Server-owned change journal client. The list is the single source of truth
 * for chat cards, the drawer panel, and the `/changes` page; every mutation
 * reloads it so the derived state (pending/kept/reverted/stale/blocked)
 * cannot drift between surfaces.
 */
@Injectable({ providedIn: 'root' })
export class ChangesService {
  private readonly http = inject(HttpClient);
  private readonly dataRefresh = inject(DataRefreshService);
  private readonly log = inject(LogService).getInstance('ChangesService');

  private readonly listSignal = signal<ChangeListBody>({ revision: 0, groups: [] });
  private readonly detailSignal = signal<ReadonlyMap<string, ChangeDetailBody>>(new Map());
  private readonly loadingSignal = signal(false);
  private readonly errorSignal = signal<string | null>(null);
  private readonly busySignal = signal<string | null>(null);

  readonly list = this.listSignal.asReadonly();
  readonly groups = computed<ChangeGroupBody[]>(() => this.list().groups.filter((group) => (group.records ?? []).length > 0));
  readonly loading = this.loadingSignal.asReadonly();
  readonly error = this.errorSignal.asReadonly();
  readonly busy = this.busySignal.asReadonly();
  readonly revision = computed(() => this.list().revision);

  /** Flattens every group into record order (write order per group). */
  readonly records = computed<ChangeRecordBody[]>(() => this.groups().flatMap((group) => group.records ?? []));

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
      const body = await firstValueFrom(
        this.http.get<ChangeDetailBody>(`/api/ai/changes/${encodeURIComponent(id)}`),
      );
      if (body?.id === id) {
        this.detailSignal.update((current) => new Map(current).set(id, body));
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
      const body = await firstValueFrom(this.http.get<ChangeListBody>('/api/ai/changes'));
      this.listSignal.set({
        revision: body?.revision ?? 0,
        groups: (body?.groups ?? []).map(normalizeGroup).filter((group) => group.records.length > 0),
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
    return this.mutate(recordId, this.http.post(`/api/ai/changes/${encodeURIComponent(recordId)}/keep`, {}));
  }

  async revert(recordId: string): Promise<boolean> {
    return this.mutate(recordId, this.http.post(`/api/ai/changes/${encodeURIComponent(recordId)}/revert`, {}));
  }

  async keepBlock(recordId: string, blockId: string): Promise<boolean> {
    return this.mutate(
      recordId,
      this.http.post(`/api/ai/changes/${encodeURIComponent(recordId)}/blocks/${encodeURIComponent(blockId)}/keep`, {}),
    );
  }

  async revertBlock(recordId: string, blockId: string): Promise<boolean> {
    return this.mutate(
      recordId,
      this.http.post(`/api/ai/changes/${encodeURIComponent(recordId)}/blocks/${encodeURIComponent(blockId)}/revert`, {}),
    );
  }

  async keepGroup(groupId: string): Promise<boolean> {
    return this.mutate(
      groupId,
      this.http.post(`/api/ai/changes/groups/${encodeURIComponent(groupId)}/keep`, {}),
    );
  }

  async revertGroup(groupId: string): Promise<boolean> {
    return this.mutate(
      groupId,
      this.http.post(`/api/ai/changes/groups/${encodeURIComponent(groupId)}/revert`, {}),
    );
  }

  /** Keeps every stored change and drops all undo records. */
  async keepAll(): Promise<boolean> {
    return this.mutate(
      '__all__',
      this.http.post('/api/ai/changes/keep-all', {}),
      this.allAdrUuids(),
    );
  }

  /** Reverts every stored change newest-first, stopping on the first conflict. */
  async revertAll(): Promise<boolean> {
    const affected = this.allAdrUuids();
    this.busySignal.set('__all__');
    try {
      const body = await firstValueFrom(
        this.http.post<ChangeActionResultBody>('/api/ai/changes/revert-all', {}),
      );
      this.errorSignal.set((body.failed?.length ?? 0) > 0 ? 'changes.partialRevert' : null);
    } catch (err) {
      this.errorSignal.set(this.mutationErrorKey(err));
      this.log.warn('revert all failed', err);
      return false;
    } finally {
      this.busySignal.set(null);
    }
    this.dataRefresh.notifyChangesChange();
    await this.load();
    this.notifyAdrWrites(affected);
    return true;
  }

  /** Restores the target file to its state before this record. */
  async restore(recordId: string, body: RestoreChangeBody): Promise<boolean> {
    return this.mutate(
      recordId,
      this.http.post(`/api/ai/changes/${encodeURIComponent(recordId)}/restore`, body),
    );
  }

  /** Records of the same target written after `record`. */
  laterRecords(record: ChangeRecordBody): ChangeRecordBody[] {
    return this.records().filter((candidate) => {
      if (candidate.path !== record.path) {
        return false;
      }
      if (candidate.sequence !== undefined && record.sequence !== undefined) {
        return candidate.sequence > record.sequence;
      }
      return candidate.timestamp > record.timestamp;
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
    request: ReturnType<HttpClient['post']>,
    affected = this.uuidsForKey(key),
  ): Promise<boolean> {
    this.busySignal.set(key);
    try {
      await firstValueFrom(request);
      this.errorSignal.set(null);
    } catch (err) {
      this.errorSignal.set(this.mutationErrorKey(err));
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

  private mutationErrorKey(err: unknown): string {
    if (err instanceof HttpErrorResponse) {
      if (err.status === HTTP_NOT_FOUND) {
        return 'errors.chat.changeGone';
      }
      if (err.status === HTTP_CONFLICT) {
        return 'errors.chat.changeConflict';
      }
    }
    return 'errors.chat.revertFailed';
  }
}

function normalizeGroup(group: ChangeGroupBody): ChangeGroupBody {
  return {
    id: group.id ?? '',
    summary: group.summary ?? '',
    runId: group.runId ?? '',
    turnId: group.turnId ?? '',
    timestamp: group.timestamp ?? '',
    autoKept: group.autoKept ?? 0,
    records: (group.records ?? []).map((record) => ({
      ...record,
      state: record.state ?? 'pending',
      blocks: record.blocks ?? [],
    })),
  };
}
