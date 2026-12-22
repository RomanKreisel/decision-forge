import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { ChangesService } from './changes.service';
import { DataRefreshService } from './data-refresh.service';
import { LogService } from './log.service';
import { useHttpClientBaseUrl } from './api/testing';
import type { ChangeRecordBody } from './changes.service';

function mockFetchResponse(
  body: unknown,
  { ok = true, status = 200 }: { ok?: boolean; status?: number } = {},
): Response {
  const text = JSON.stringify(body);
  return {
    ok,
    status,
    headers: new Headers({ 'content-type': 'application/json' }),
    text: async () => text,
    json: async () => body,
  } as unknown as Response;
}

function record(overrides: Partial<ChangeRecordBody> = {}): ChangeRecordBody {
  return {
    id: 'rec-1',
    chainId: 'chain-1',
    timestamp: '2026-01-01T00:00:00Z',
    sequence: 1,
    operation: 'update',
    target: 'adr',
    path: 'docs/adr/one.md',
    adrUuid: 'adr-1',
    added: 1,
    removed: 0,
    state: 'pending',
    stale: false,
    blocked: false,
    blockCount: 1,
    revertible: true,
    oldContent: '',
    newContent: '',
    diff: '',
    ...overrides,
  };
}

const listBody = {
  revision: 7,
  groups: [
    {
      id: 'group-1',
      timestamp: '2026-01-01T00:00:00Z',
      records: [record()],
    },
    {
      id: 'group-empty',
      timestamp: '2026-01-01T00:00:00Z',
      records: [],
    },
    {
      id: 'group-null',
      timestamp: '2026-01-01T00:00:00Z',
      records: null,
    },
  ],
};

describe('ChangesService', () => {
  let service: ChangesService;
  let warn: ReturnType<typeof vi.fn>;

  useHttpClientBaseUrl();

  beforeEach(() => {
    warn = vi.fn();
    TestBed.configureTestingModule({
      providers: [{ provide: LogService, useValue: { getInstance: () => ({ warn }) } }],
    });
    service = TestBed.inject(ChangesService);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(mockFetchResponse(listBody));
  });

  afterEach(() => {
    vi.restoreAllMocks();
    TestBed.resetTestingModule();
  });

  function requests(): Request[] {
    return vi.mocked(globalThis.fetch).mock.calls.map(([input]) => input as unknown as Request);
  }

  it('loads the journal, drops empty groups, and normalizes nullable fields', async () => {
    await service.load();

    expect(service.loading()).toBe(false);
    expect(service.error()).toBeNull();
    expect(service.revision()).toBe(7);
    expect(service.groups().map((group) => group.id)).toEqual(['group-1']);
    expect(service.records()).toHaveLength(1);
    expect(service.records()[0]?.blocks).toEqual([]);
    expect(service.pendingCount()).toBe(1);
    expect(service.record('rec-1')?.path).toBe('docs/adr/one.md');
    expect(service.recordsOf('group-1')).toHaveLength(1);
    expect(service.recordsOf('missing')).toEqual([]);
    expect(service.group('group-1')?.id).toBe('group-1');
    expect(service.record('missing')).toBeUndefined();
  });

  it('reports a stable error key when the journal cannot be loaded', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'unavailable' }, { ok: false, status: 500 }),
    );

    await service.load();

    expect(service.error()).toBe('errors.chat.changesFailed');
    expect(service.loading()).toBe(false);
    expect(warn).toHaveBeenCalled();
  });

  it('counts blocked records as pending but only pending records as revertible', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({
        revision: 1,
        groups: [
          {
            id: 'g',
            timestamp: '2026-01-01T00:00:00Z',
            records: [record({ id: 'a', state: 'pending' }), record({ id: 'b', state: 'blocked', sequence: 2 })],
          },
        ],
      }),
    );

    await service.load();

    expect(service.pendingRecords().map((entry) => entry.id)).toEqual(['a', 'b']);
    expect(service.revertible(service.record('a'))).toBe(true);
    expect(service.revertible(service.record('b'))).toBe(false);
    expect(service.revertible(undefined)).toBe(false);
  });

  it('loads and caches change detail without refetching', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ ...record(), blocks: [] }),
    );

    await service.loadDetail('rec-1');
    await service.loadDetail('rec-1');

    expect(service.detail('rec-1')?.id).toBe('rec-1');
    expect(vi.mocked(globalThis.fetch)).toHaveBeenCalledTimes(1);
    expect(new URL(requests()[0]?.url ?? '').pathname).toBe('/api/ai/changes/rec-1');
  });

  it('ignores a detail payload for a different record id', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse({ id: 'other' }));

    await service.loadDetail('rec-1');

    expect(service.detail('rec-1')).toBeUndefined();
  });

  it('logs and leaves detail empty when the detail request fails', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'gone' }, { ok: false, status: 404 }),
    );

    await service.loadDetail('rec-1');

    expect(service.detail('rec-1')).toBeUndefined();
    expect(warn).toHaveBeenCalled();
  });

  it('returns later records for the same path sorted by sequence order', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({
        revision: 1,
        groups: [
          {
            id: 'g',
            timestamp: '2026-01-01T00:00:00Z',
            records: [
              record({ id: 'a', sequence: 1 }),
              record({ id: 'b', sequence: 2, state: 'kept' }),
              record({ id: 'c', sequence: 3, path: 'docs/adr/other.md' }),
            ],
          },
        ],
      }),
    );
    await service.load();
    const first = service.record('a');
    expect(first).toBeDefined();

    expect(service.laterRecords(first as ChangeRecordBody).map((entry) => entry.id)).toEqual(['b']);
    expect(service.keptAfter(first as ChangeRecordBody)?.id).toBe('b');
  });

  it('keeps, reverts, and restores records through their endpoints and refreshes state', async () => {
    const refresh = TestBed.inject(DataRefreshService);
    const handler = async (input: RequestInfo | URL): Promise<Response> => {
      const request = input as Request;
      if (request.method === 'GET') {
        return mockFetchResponse(listBody);
      }
      return mockFetchResponse({ recordIds: ['rec-1'] });
    };
    vi.mocked(globalThis.fetch).mockImplementation(handler as typeof fetch);
    await service.load();
    vi.mocked(globalThis.fetch).mockClear();
    const changesBefore = refresh.changesRevision();

    await expect(service.keep('rec-1')).resolves.toBe(true);
    expect(service.busy()).toBeNull();
    expect(refresh.changesRevision()).toBeGreaterThan(changesBefore);
    expect(refresh.changedAdrIds().has('adr-1')).toBe(true);
    expect(requests().some((request) => request.method === 'POST' && request.url.endsWith('/api/ai/changes/rec-1/keep'))).toBe(true);

    const requestsBeforeRevert = requests().length;
    await expect(service.revert('rec-1')).resolves.toBe(true);
    expect(
      requests()
        .slice(requestsBeforeRevert)
        .some((request) => request.method === 'POST' && request.url.endsWith('/api/ai/changes/rec-1/revert')),
    ).toBe(true);

    await expect(service.restore('rec-1', { confirm: true, discardKept: true })).resolves.toBe(true);
    const restoreRequest = requests().filter((request) => request.url.endsWith('/api/ai/changes/rec-1/restore')).at(-1);
    expect(restoreRequest?.method).toBe('POST');
    expect(await restoreRequest?.clone().json()).toMatchObject({ discardKept: true });
  });

  it('keeps and reverts blocks and groups through their endpoints', async () => {
    vi.mocked(globalThis.fetch).mockImplementation((async (input: RequestInfo | URL) => {
      const request = input as Request;
      return request.method === 'GET'
        ? mockFetchResponse(listBody)
        : mockFetchResponse({ recordIds: [] });
    }) as typeof fetch);
    await service.load();
    vi.mocked(globalThis.fetch).mockClear();

    await expect(service.keepBlock('rec-1', 'block-1')).resolves.toBe(true);
    await expect(service.revertBlock('rec-1', 'block-1')).resolves.toBe(true);
    await expect(service.keepGroup('group-1')).resolves.toBe(true);
    await expect(service.revertGroup('group-1')).resolves.toBe(true);

    const urls = requests().map((request) => `${request.method} ${new URL(request.url).pathname}`);
    expect(urls).toContain('POST /api/ai/changes/rec-1/blocks/block-1/keep');
    expect(urls).toContain('POST /api/ai/changes/rec-1/blocks/block-1/revert');
    expect(urls).toContain('POST /api/ai/changes/groups/group-1/keep');
    expect(urls).toContain('POST /api/ai/changes/groups/group-1/revert');
  });

  it.each([
    [404, 'errors.chat.changeGone'],
    [409, 'errors.chat.changeConflict'],
    [500, 'errors.chat.revertFailed'],
  ])('maps a failed mutation (%s) to %s without refreshing', async (status, key) => {
    const refresh = TestBed.inject(DataRefreshService);
    const changesBefore = refresh.changesRevision();
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'failed' }, { ok: false, status }),
    );

    await expect(service.keep('rec-1')).resolves.toBe(false);

    expect(service.error()).toBe(key);
    expect(service.busy()).toBeNull();
    expect(refresh.changesRevision()).toBe(changesBefore);
  });

  it('keeps all changes and announces every affected ADR', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(listBody));
    await service.load();
    const refresh = TestBed.inject(DataRefreshService);
    vi.mocked(globalThis.fetch).mockImplementation((async (input: RequestInfo | URL) => {
      const request = input as Request;
      return request.method === 'GET'
        ? mockFetchResponse(listBody)
        : mockFetchResponse({ recordIds: ['rec-1'] });
    }) as typeof fetch);

    await expect(service.keepAll()).resolves.toBe(true);

    expect(refresh.changedAdrIds().has('adr-1')).toBe(true);
    expect(requests().some((request) => request.method === 'POST' && request.url.endsWith('/api/ai/changes/keep-all'))).toBe(true);
  });

  it('flags a partial revert-all but still treats the batch as applied', async () => {
    await service.load();
    vi.mocked(globalThis.fetch).mockImplementation((async (input: RequestInfo | URL) => {
      const request = input as Request;
      if (request.method === 'GET') {
        return mockFetchResponse(listBody);
      }
      return mockFetchResponse({ recordIds: ['rec-1'], failed: ['rec-1'] });
    }) as typeof fetch);

    await expect(service.revertAll()).resolves.toBe(true);

    expect(service.error()).toBe('changes.partialRevert');
    expect(service.busy()).toBeNull();
  });

  it('reports a failed revert-all without refreshing', async () => {
    const refresh = TestBed.inject(DataRefreshService);
    const changesBefore = refresh.changesRevision();
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'failed' }, { ok: false, status: 500 }),
    );

    await expect(service.revertAll()).resolves.toBe(false);

    expect(service.error()).toBe('errors.chat.revertFailed');
    expect(service.busy()).toBeNull();
    expect(refresh.changesRevision()).toBe(changesBefore);
  });
});
