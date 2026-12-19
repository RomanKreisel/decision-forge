import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { ExportService } from './export.service';
import { LogService, type Logger } from './log.service';
import { useHttpClientBaseUrl } from './api/testing';
import type { ExportSiteRequest } from './model/export.model';

function jsonResponse(
  body: unknown,
  status = 200,
  headers: Record<string, string> = {},
): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  });
}

function request(partial: Partial<ExportSiteRequest> = {}): ExportSiteRequest {
  return {
    statuses: ['accepted'],
    include: [],
    exclude: [],
    summaries: 'auto',
    language: 'en',
    search: true,
    ...partial,
  };
}

const logger: Logger = {
  trace: vi.fn(),
  debug: vi.fn(),
  info: vi.fn(),
  warn: vi.fn(),
  error: vi.fn(),
};

describe('ExportService', () => {
  let service: ExportService;
  let fetchMock: ReturnType<typeof vi.fn>;

  useHttpClientBaseUrl();

  function requestAt(index: number): Request {
    return fetchMock.mock.calls[index]?.[0] as Request;
  }

  async function requestJson(index: number): Promise<unknown> {
    return JSON.parse(await requestAt(index).clone().text()) as unknown;
  }

  beforeEach(() => {
    fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);
    TestBed.configureTestingModule({
      providers: [
        ExportService,
        { provide: LogService, useValue: { getInstance: () => logger } as unknown as LogService },
      ],
    });
    service = TestBed.inject(ExportService);
  });

  afterEach(() => {
    service.resetJob();
    vi.useRealTimers();
    vi.unstubAllGlobals();
    TestBed.resetTestingModule();
  });

  it('loads and normalizes the catalog once', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse({
        items: [
          {
            id: 'a1',
            title: 'Alpha',
            status: 'accepted',
            date: '2026-01-01',
            hasSummary: true,
            summaryState: 'cached',
          },
          {
            id: 'b1',
            title: 'Beta',
            status: 'proposed',
            date: '2026-02-01',
            summaryState: 'missing',
          },
        ],
        edges: [
          { from: 'b1', to: 'a1', kind: 'body' },
          { from: 'b1', to: 'a1', kind: 'unknown' },
        ],
        unresolved: [{ from: 'a1', kind: 'body', destination: 'gone.md' }],
        summaries: { model: 'test-model', aiAvailable: true, cached: 1, missing: 1 },
      }),
    );

    await service.loadCatalog();

    expect(requestAt(0).url.endsWith('/api/export/catalog')).toBe(true);
    expect(requestAt(0).method).toBe('GET');
    expect(service.catalogLoaded()).toBe(true);
    expect(service.catalogError()).toBeNull();
    expect(service.catalog().items).toHaveLength(2);
    expect(service.catalog().items[0]?.summaryState).toBe('current');
    expect(service.catalog().items[1]?.summaryState).toBe('missing');
    expect(service.catalog().edges.map((edge) => edge.kind)).toEqual(['body', 'body']);
    expect(service.catalog().unresolved).toHaveLength(1);
    expect(service.catalog().aiAvailable).toBe(true);
    expect(service.catalog().summaryModel).toBe('test-model');
  });

  it('maps a catalog failure to a localized failure key', async () => {
    fetchMock.mockResolvedValueOnce(jsonResponse({ detail: 'down' }, 503));

    await service.loadCatalog();

    expect(service.catalogLoaded()).toBe(false);
    expect(service.catalogError()?.key).toBe('export.errors.unavailable');
    expect(service.catalogError()?.status).toBe(503);
    expect(service.catalogError()?.message).toBe('down');
  });

  it('starts a job, polls to success, and exposes progress', async () => {
    vi.useFakeTimers();
    fetchMock
      .mockResolvedValueOnce(
        jsonResponse({ jobId: 'job-1', statusUrl: '/api/export/jobs/job-1' }, 202),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          jobId: 'job-1',
          state: 'running',
          progress: { stage: 'render', completed: 2, total: 4, message: 'Rendering' },
          warnings: [{ code: 'unresolvedReference', message: 'missing target' }],
        }),
      )
      .mockResolvedValueOnce(
        jsonResponse({
          jobId: 'job-1',
          state: 'succeeded',
          progress: { stage: 'done', completed: 4, total: 4 },
          warnings: [],
          downloadUrl: '/api/export/jobs/job-1/download',
        }),
      );

    const started = await service.start(request());

    expect(started?.jobId).toBe('job-1');
    expect(service.jobActive()).toBe(true);
    expect(service.job()?.status).toBe('queued');

    await vi.runAllTimersAsync();

    expect(service.job()?.status).toBe('succeeded');
    expect(service.job()?.progress.completed).toBe(4);
    expect(service.job()?.downloadUrl).toBe('/api/export/jobs/job-1/download');
    expect(service.jobActive()).toBe(false);
    expect(service.canDownload()).toBe(true);
    expect(requestAt(0).url.endsWith('/api/export/site')).toBe(true);
    expect(requestAt(0).method).toBe('POST');
  });

  it('exposes a failed job as data with its stable error code', async () => {
    vi.useFakeTimers();
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ jobId: 'job-2', statusUrl: '/api/export/jobs/job-2' }, 202))
      .mockResolvedValueOnce(
        jsonResponse({
          jobId: 'job-2',
          state: 'failed',
          progress: { stage: 'summaries', completed: 1, total: 3 },
          warnings: [],
          error: { code: 'summaries_required', message: 'no provider' },
        }),
      );

    await service.start(request({ summaries: 'require' }));
    await vi.runAllTimersAsync();

    expect(service.job()?.status).toBe('failed');
    expect(service.job()?.error?.code).toBe('summaries_required');
    expect(service.canDownload()).toBe(false);
  });

  it('turns a 404 while polling into the expired/restart state', async () => {
    vi.useFakeTimers();
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ jobId: 'job-3', statusUrl: '/api/export/jobs/job-3' }, 202))
      .mockResolvedValueOnce(jsonResponse({ detail: 'unknown' }, 404));

    await service.start(request());
    await vi.runAllTimersAsync();

    expect(service.expired()).toBe(true);
    expect(service.job()).toBeNull();
    expect(service.jobError()).toBeNull();
  });

  it('cancels the job and stops polling', async () => {
    vi.useFakeTimers();
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ jobId: 'job-4', statusUrl: '/api/export/jobs/job-4' }, 202))
      .mockResolvedValueOnce(jsonResponse({ canceled: true }));

    await service.start(request());
    await service.cancel();

    expect(service.job()?.status).toBe('canceled');
    expect(requestAt(1).url.endsWith('/api/export/jobs/job-4')).toBe(true);
    expect(requestAt(1).method).toBe('DELETE');

    const callsAfterCancel = fetchMock.mock.calls.length;
    await vi.runAllTimersAsync();
    expect(fetchMock.mock.calls.length).toBe(callsAfterCancel);
  });

  it('downloads the ZIP blob and parses the filename', async () => {
    vi.useFakeTimers();
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ jobId: 'job-5', statusUrl: '/api/export/jobs/job-5' }, 202))
      .mockResolvedValueOnce(
        jsonResponse({
          jobId: 'job-5',
          state: 'succeeded',
          progress: { stage: 'done', completed: 1, total: 1 },
          warnings: [],
        }),
      )
      .mockResolvedValueOnce(
        new Response('PK', {
          status: 200,
          headers: { 'Content-Disposition': 'attachment; filename="adr-site.zip"' },
        }),
      );

    await service.start(request());
    await vi.runAllTimersAsync();
    const download = await service.download();

    expect(download?.filename).toBe('adr-site.zip');
    expect(await download?.blob.text()).toBe('PK');
    expect(fetchMock.mock.calls[2]?.[0]).toBe('/api/export/jobs/job-5/download');
  });

  it('parses an extended Content-Disposition filename and falls back to the API path', async () => {
    vi.useFakeTimers();
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ jobId: 'job-6', statusUrl: '/api/export/jobs/job-6' }, 202))
      .mockResolvedValueOnce(
        jsonResponse({
          jobId: 'job-6',
          state: 'succeeded',
          progress: { stage: 'done', completed: 1, total: 1 },
          warnings: [],
        }),
      )
      .mockResolvedValueOnce(
        new Response('PK', {
          status: 200,
          headers: { 'Content-Disposition': "attachment; filename*=UTF-8''adr%20site.zip" },
        }),
      );

    await service.start(request());
    await vi.runAllTimersAsync();
    const download = await service.download();

    expect(download?.filename).toBe('adr site.zip');
  });

  it('turns a 410 download into the expired state', async () => {
    vi.useFakeTimers();
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ jobId: 'job-7', statusUrl: '/api/export/jobs/job-7' }, 202))
      .mockResolvedValueOnce(
        jsonResponse({
          jobId: 'job-7',
          state: 'succeeded',
          progress: { stage: 'done', completed: 1, total: 1 },
          warnings: [],
        }),
      )
      .mockResolvedValueOnce(jsonResponse({ detail: 'gone' }, 410));

    await service.start(request());
    await vi.runAllTimersAsync();
    const download = await service.download();

    expect(download).toBeUndefined();
    expect(service.expired()).toBe(true);
  });

  it('reports locked selection details from a rejected start', async () => {
    fetchMock.mockResolvedValueOnce(
      jsonResponse(
        {
          detail: 'cannot exclude',
          code: 'selection_locked',
          referrers: ['b1'],
        },
        422,
      ),
    );

    const started = await service.start(request({ exclude: ['a1'] }));

    expect(started).toBeUndefined();
    expect(service.jobError()?.key).toBe('export.errors.selection');
    expect(service.jobError()?.code).toBe('selection_locked');
    expect(service.jobError()?.referrers).toEqual(['b1']);
  });

  it('normalizes a print URL and opens the print view', async () => {
    vi.useFakeTimers();
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ jobId: 'job-8', statusUrl: '/api/export/jobs/job-8' }, 202))
      .mockResolvedValueOnce(
        jsonResponse({
          jobId: 'job-8',
          state: 'succeeded',
          progress: { stage: 'done', completed: 1, total: 1 },
          warnings: [],
          printUrl: '/api/export/jobs/job-8/print',
          result: { format: 'print', included: 1, files: 1, attachments: 0, outputBytes: 10 },
        }),
      )
      .mockResolvedValueOnce(new Response('<!doctype html>', { status: 200 }));

    await service.start(request({ format: 'print' }));
    await vi.runAllTimersAsync();
    expect(service.job()?.printUrl).toBe('/api/export/jobs/job-8/print');
    expect(service.job()?.result?.format).toBe('print');

    const url = await service.openPrint();
    expect(url).toBe('/api/export/jobs/job-8/print');
    expect(fetchMock).toHaveBeenNthCalledWith(
      3,
      '/api/export/jobs/job-8/print',
      expect.objectContaining({ headers: { Accept: 'text/html' } }),
    );
  });

  it('turns a 410 print view into the expired state', async () => {
    vi.useFakeTimers();
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ jobId: 'job-9', statusUrl: '/api/export/jobs/job-9' }, 202))
      .mockResolvedValueOnce(
        jsonResponse({
          jobId: 'job-9',
          state: 'succeeded',
          progress: { stage: 'done', completed: 1, total: 1 },
          warnings: [],
          printUrl: '/api/export/jobs/job-9/print',
        }),
      )
      .mockResolvedValueOnce(jsonResponse({ detail: 'gone' }, 410));

    await service.start(request({ format: 'print' }));
    await vi.runAllTimersAsync();
    const url = await service.openPrint();

    expect(url).toBeUndefined();
    expect(service.expired()).toBe(true);
  });

  it('prepares one ADR for print without touching the shared job state', async () => {
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ jobId: 'print-1', statusUrl: '/api/export/jobs/print-1' }, 202))
      .mockResolvedValueOnce(
        jsonResponse({
          jobId: 'print-1',
          state: 'succeeded',
          progress: { stage: 'done', completed: 1, total: 1 },
          warnings: [],
          printUrl: '/api/export/jobs/print-1/print',
        }),
      );

    const url = await service.printOne('a1', 'de');

    expect(url).toBe('/api/export/jobs/print-1/print');
    const body = await requestJson(0);
    expect(body).toMatchObject({
      statuses: [],
      include: ['a1'],
      exclude: [],
      exact: true,
      summaries: 'auto',
      language: 'de',
      search: false,
      format: 'print',
    });
    expect(service.job()).toBeNull();
    expect(service.printStarting()).toBe(false);
    expect(service.printError()).toBeNull();
  });

  it('maps a failed single-ADR print job without clobbering the export job', async () => {
    fetchMock
      .mockResolvedValueOnce(jsonResponse({ jobId: 'print-2', statusUrl: '/api/export/jobs/print-2' }, 202))
      .mockResolvedValueOnce(
        jsonResponse({
          jobId: 'print-2',
          state: 'failed',
          progress: { stage: 'complete', completed: 1, total: 1 },
          warnings: [],
          error: { code: 'print_too_large', message: 'too large' },
        }),
      );

    const url = await service.printOne('a1', 'en');

    expect(url).toBeUndefined();
    expect(service.printError()?.key).toBe('export.errors.printTooLarge');
    expect(service.job()).toBeNull();
  });

  it('does not download before the job succeeds', async () => {
    await expect(service.download()).resolves.toBeUndefined();
    expect(fetchMock).not.toHaveBeenCalled();
  });
});
