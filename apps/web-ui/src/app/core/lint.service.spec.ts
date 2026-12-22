import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { LintService } from './lint.service';
import { DataRefreshService } from './data-refresh.service';
import { LogService } from './log.service';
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

const report = {
  errorCount: 2,
  warningCount: 1,
  fixableCount: 3,
  files: [{ path: 'docs/adr/a.md', findings: [] }],
};

const fixReport = {
  renamed: [{ uuid: 'u-1', from: 'old.md', to: 'new.md' }],
  referencesRewritten: ['docs/adr/b.md'],
};

describe('LintService', () => {
  let service: LintService;
  let warn: ReturnType<typeof vi.fn>;

  useHttpClientBaseUrl();

  beforeEach(() => {
    vi.useFakeTimers();
    warn = vi.fn();
    TestBed.configureTestingModule({
      providers: [{ provide: LogService, useValue: { getInstance: () => ({ warn }) } }],
    });
    service = TestBed.inject(LintService);
    // Flush the constructor effect so only the action under test schedules a load.
    TestBed.flushEffects();
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(mockFetchResponse(report));
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.restoreAllMocks();
    TestBed.resetTestingModule();
  });

  async function settle(): Promise<void> {
    await vi.advanceTimersByTimeAsync(0);
    for (let i = 0; i < 20; i += 1) {
      await Promise.resolve();
    }
  }

  it('debounces refresh requests and exposes the loaded report', async () => {
    service.refreshNow();
    expect(globalThis.fetch).not.toHaveBeenCalled();

    await settle();

    expect(service.loaded()).toBe(true);
    expect(service.stale()).toBe(false);
    expect(service.errorCount()).toBe(2);
    expect(service.warningCount()).toBe(1);
    expect(service.fixableCount()).toBe(3);
    expect(service.totalCount()).toBe(3);
    expect(service.clean()).toBe(false);
    expect(service.files()).toHaveLength(1);
  });

  it('treats a loaded report without findings as clean', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ errorCount: 0, warningCount: 0, fixableCount: 0, files: [] }),
    );

    service.refreshNow();
    await settle();

    expect(service.clean()).toBe(true);
  });

  it('waits for the debounce window before the first request', async () => {
    service.start();
    await vi.advanceTimersByTimeAsync(299);
    expect(globalThis.fetch).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(1);

    expect(globalThis.fetch).toHaveBeenCalledTimes(1);
  });

  it('marks the report stale when the request fails', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'failed' }, { ok: false, status: 500 }),
    );

    service.refreshNow();
    await settle();

    expect(service.stale()).toBe(true);
    expect(service.loaded()).toBe(false);
  });

  it('coalesces overlapping loads into one follow-up request', async () => {
    let releaseFirst: ((response: Response) => void) | undefined;
    const firstResponse = new Promise<Response>((resolve) => {
      releaseFirst = resolve;
    });
    const fetchMock = vi.mocked(globalThis.fetch);
    fetchMock.mockImplementationOnce(() => firstResponse);
    fetchMock.mockResolvedValue(mockFetchResponse(report));

    service.refreshNow();
    await settle();
    expect(fetchMock).toHaveBeenCalledTimes(1);

    service.refreshNow();
    await settle();
    expect(fetchMock).toHaveBeenCalledTimes(1);

    releaseFirst?.(mockFetchResponse(report));
    await settle();
    await settle();

    expect(fetchMock).toHaveBeenCalledTimes(2);
    expect(service.loaded()).toBe(true);
  });

  it('reloads the report after a successful fix and notifies watchers', async () => {
    const refresh = TestBed.inject(DataRefreshService);
    const corpusBefore = refresh.corpusRevision();
    vi.mocked(globalThis.fetch).mockImplementation((async (input: RequestInfo | URL) => {
      const request = input as Request;
      if (request.method === 'POST' && request.url.endsWith('/api/adr/lint/fix')) {
        return mockFetchResponse(fixReport);
      }
      return mockFetchResponse(report);
    }) as typeof fetch);

    const result = await service.fix();

    expect(result).toEqual(fixReport);
    expect(service.lastFixReport()).toEqual(fixReport);
    expect(service.fixing()).toBe(false);
    expect(refresh.corpusRevision()).toBe(corpusBefore + 1);
    expect(service.loaded()).toBe(true);
  });

  it('returns undefined and keeps the previous report when fix fails', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'failed' }, { ok: false, status: 500 }),
    );

    await expect(service.fix()).resolves.toBeUndefined();

    expect(service.fixing()).toBe(false);
    expect(service.lastFixReport()).toBeUndefined();
  });

  it('ignores a second fix request while one is running', async () => {
    let release: ((response: Response) => void) | undefined;
    const fetchMock = vi.mocked(globalThis.fetch);
    fetchMock.mockImplementationOnce(
      () =>
        new Promise<Response>((resolve) => {
          release = resolve;
        }),
    );

    const first = service.fix();
    const second = service.fix();

    expect(service.fixing()).toBe(true);
    await expect(second).resolves.toBeUndefined();
    expect(fetchMock).toHaveBeenCalledTimes(1);

    release?.(mockFetchResponse(fixReport));
    await expect(first).resolves.toEqual(fixReport);
    expect(service.fixing()).toBe(false);
  });
});
