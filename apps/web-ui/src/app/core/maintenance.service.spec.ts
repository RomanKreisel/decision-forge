import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { MaintenanceService } from './maintenance.service';
import { useHttpClientBaseUrl } from './api/testing';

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

const status = {
  adrDir: 'docs/adr',
  diagnostics: [],
  scopes: [
    { scope: 'cache', count: 3, bytes: 1024 },
    { scope: 'orphans', count: 1, bytes: 12 },
  ],
};

const progress = { percent: 50, completed: 1, total: 2, message: 'working' };

function job(overrides: Record<string, unknown>): Record<string, unknown> {
  return {
    jobId: 'job-1',
    state: 'running',
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:01Z',
    expiresAt: '2026-01-01T01:00:00Z',
    progress,
    status,
    ...overrides,
  };
}

describe('MaintenanceService', () => {
  let service: MaintenanceService;

  useHttpClientBaseUrl();

  beforeEach(() => {
    vi.useFakeTimers();
    TestBed.configureTestingModule({});
    service = TestBed.inject(MaintenanceService);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(mockFetchResponse(status));
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    TestBed.resetTestingModule();
  });

  function requests(): Request[] {
    return vi.mocked(globalThis.fetch).mock.calls.map(([input]) => input as unknown as Request);
  }

  it('loads the inventory and reports per-scope counts and bytes', async () => {
    await service.load();

    expect(service.error()).toBeNull();
    expect(service.status()).toEqual(status);
    expect(service.scopeCount('cache')).toBe(3);
    expect(service.scopeBytes('cache')).toBe(1024);
    expect(service.scopeCount('orphans')).toBe(1);
    expect(service.scopeCount('missing' as never)).toBe(0);
    expect(service.scopeBytes('missing' as never)).toBe(0);
  });

  it('reports a stable error key when the inventory cannot be loaded', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'failed' }, { ok: false, status: 500 }),
    );

    await service.load();

    expect(service.error()).toBe('settings.localData.loadFailed');
  });

  it('cleans the selected scopes only after confirmation and reloads the inventory', async () => {
    const cleanupResult = {
      results: [{ scope: 'cache', deleted: 3, bytes: 1024, settled: 1 }],
    };
    vi.mocked(globalThis.fetch).mockImplementation((async (input: RequestInfo | URL) => {
      const request = input as Request;
      if (request.method === 'POST' && request.url.endsWith('/api/maintenance/cleanup')) {
        return mockFetchResponse(cleanupResult);
      }
      return mockFetchResponse(status);
    }) as typeof fetch);

    const results = await service.cleanup(['cache']);

    expect(results).toEqual(cleanupResult.results);
    expect(service.running()).toBe(false);
    expect(service.error()).toBeNull();
    const cleanupRequest = requests().find((request) => request.method === 'POST');
    expect(await cleanupRequest?.clone().json()).toEqual({
      scopes: ['cache'],
      dryRun: false,
      confirm: true,
    });
    expect(requests().filter((request) => request.method === 'GET')).toHaveLength(1);
  });

  it('reports a failed cleanup and returns no results', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'failed' }, { ok: false, status: 500 }),
    );

    await expect(service.cleanup(['orphans'])).resolves.toEqual([]);

    expect(service.error()).toBe('settings.localData.cleanupFailed');
    expect(service.running()).toBe(false);
  });

  it('polls a sidecar recalculation until it succeeds and exposes progress', async () => {
    let pollCount = 0;
    vi.mocked(globalThis.fetch).mockImplementation((async (input: RequestInfo | URL) => {
      const request = input as Request;
      if (request.method === 'POST') {
        return mockFetchResponse({ jobId: 'job-1' });
      }
      pollCount += 1;
      if (pollCount === 1) {
        return mockFetchResponse(job({ state: 'running', progress }));
      }
      return mockFetchResponse(
        job({
          state: 'succeeded',
          progress: { percent: 100, completed: 2, total: 2, message: 'done' },
          result: { embeddings: 4, summaries: 2 },
        }),
      );
    }) as typeof fetch);

    const promise = service.recalculate();
    await vi.advanceTimersByTimeAsync(1000);
    const result = await promise;

    expect(result).toEqual({ embeddings: 4, summaries: 2 });
    expect(service.recalculating()).toBe(false);
    expect(service.error()).toBeNull();
    expect(service.recalculateProgress()).toEqual({
      percent: 100,
      completed: 2,
      total: 2,
      message: 'done',
    });
    expect(service.status()).toEqual(status);
    expect(requests().some((request) => request.method === 'POST' && request.url.endsWith('/api/maintenance/recalculate-sidecars?mode=all'))).toBe(true);
  });

  it('uses the missing mode for updateMissing', async () => {
    vi.mocked(globalThis.fetch).mockImplementation((async (input: RequestInfo | URL) => {
      const request = input as Request;
      if (request.method === 'POST') {
        return mockFetchResponse({ jobId: 'job-1' });
      }
      return mockFetchResponse(
        job({ state: 'succeeded', result: { embeddings: 1, summaries: 0 } }),
      );
    }) as typeof fetch);

    const promise = service.updateMissing();
    await vi.advanceTimersByTimeAsync(500);
    await expect(promise).resolves.toEqual({ embeddings: 1, summaries: 0 });

    expect(requests().some((request) => request.method === 'POST' && request.url.endsWith('/api/maintenance/recalculate-sidecars?mode=missing'))).toBe(true);
  });

  it('stops polling and reports an error when a job fails', async () => {
    vi.mocked(globalThis.fetch).mockImplementation((async (input: RequestInfo | URL) => {
      const request = input as Request;
      if (request.method === 'POST') {
        return mockFetchResponse({ jobId: 'job-1' });
      }
      return mockFetchResponse(job({ state: 'failed' }));
    }) as typeof fetch);

    const promise = service.recalculate();
    await vi.advanceTimersByTimeAsync(500);
    await expect(promise).resolves.toBeUndefined();

    expect(service.error()).toBe('settings.localData.recalculateFailed');
    expect(service.recalculating()).toBe(false);
  });

  it('reports an error when the job cannot be started', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'failed' }, { ok: false, status: 500 }),
    );

    await expect(service.recalculate()).resolves.toBeUndefined();

    expect(service.error()).toBe('settings.localData.recalculateFailed');
    expect(service.recalculating()).toBe(false);
  });

  it('reports an error when polling fails', async () => {
    let call = 0;
    vi.mocked(globalThis.fetch).mockImplementation((async () => {
      call += 1;
      if (call === 1) {
        return mockFetchResponse({ jobId: 'job-1' });
      }
      return mockFetchResponse({ detail: 'failed' }, { ok: false, status: 500 });
    }) as typeof fetch);

    const promise = service.recalculate();
    await vi.advanceTimersByTimeAsync(500);
    await expect(promise).resolves.toBeUndefined();

    expect(service.error()).toBe('settings.localData.recalculateFailed');
  });
});
