import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { signal } from '@angular/core';
import { AdrService, AdrServiceImpl } from './adr.service';
import { DataRefreshService } from './data-refresh.service';
import { AdrSchemaRejectedError, PreconditionFailedError } from './errors';
import { useHttpClientBaseUrl } from './api/testing';
import { LogService, ConsoleLogService } from './log.service';
import { SettingsService } from './settings.service';
import { CLOCK, SystemClock } from './clock.token';
import { NetworkStatusService, NetworkStatusServiceImpl } from './network-status.service';
import type { AdrListItem, AdrDetail } from './model/adr.model';

function mockFetchResponse(body: unknown, { ok = true, status = 200, headers = {} }: { ok?: boolean; status?: number; headers?: Record<string, string> } = {}): Response {
  const h = new Headers({ 'content-type': 'application/json' });
  for (const [key, value] of Object.entries(headers)) {
    h.set(key, value);
  }
  return {
    ok,
    status,
    headers: h,
    text: () => Promise.resolve(typeof body === 'string' ? body : JSON.stringify(body)),
  } as unknown as Response;
}

function fetchUrls(): string[] {
  return vi.mocked(globalThis.fetch).mock.calls.map(([input]) =>
    typeof input === 'string' ? input : (input as Request).url,
  );
}

function expectFetchUrl(index: number, path: string): void {
  const urls = fetchUrls();
  expect(urls[urls.length - 1 - index]?.endsWith(path)).toBe(true);
}

const mockAdrList: AdrListItem[] = [
  { id: 'adr-1', title: 'First ADR', status: 'accepted', date: '2024-01-01' },
  { id: 'adr-2', title: 'Second ADR', status: 'proposed', date: '2024-02-01' },
];

const mockDetail: AdrDetail = {
  id: 'adr-1',
  title: 'Test ADR',
  status: 'accepted',
  supersededBy: '',
  date: '2024-01-01',
  'decision-makers': [],
  notes: '',
  body: '# Test\nBody content',
};

describe('AdrServiceImpl', () => {
  let service: AdrServiceImpl;

  useHttpClientBaseUrl();

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        { provide: CLOCK, useExisting: SystemClock },
        { provide: SettingsService, useValue: { apiBaseUrl: signal('http://localhost'), loaded: signal(true) } as unknown as SettingsService },
        { provide: LogService, useClass: ConsoleLogService },
        AdrServiceImpl,
        { provide: AdrService, useExisting: AdrServiceImpl },
        { provide: NetworkStatusService, useExisting: NetworkStatusServiceImpl },
      ],
    });
    vi.spyOn(globalThis, 'fetch').mockResolvedValue({ ok: false, status: 404 } as Response);
    service = TestBed.inject(AdrServiceImpl);
    // The list resource resolves eagerly on injection; ignore that initial request.
    vi.mocked(globalThis.fetch).mockClear();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('loads the ADR list from the single-project endpoint', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse({ items: mockAdrList, diagnostics: [], generation: 1 }));

    service.adrs.reload();
    await vi.waitFor(() => {
      expect(service.adrs.value().length).toBe(2);
    });

    expectFetchUrl(0, '/api/adrs');
    expect(service.adrs.value()[0]?.title).toBe('First ADR');
  });

  it('keeps the current list while a corpus-change reload is in flight', async () => {
    const payload = { items: mockAdrList, diagnostics: [], generation: 1 };
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(payload));
    service.adrs.reload();
    await vi.waitFor(() => {
      expect(service.adrs.value().length).toBe(2);
    });

    let resolveReload: (response: Response) => void = () => undefined;
    vi.mocked(globalThis.fetch).mockReturnValueOnce(
      new Promise<Response>((resolve) => {
        resolveReload = resolve;
      }),
    );
    TestBed.inject(DataRefreshService).notifyCorpusChange();
    TestBed.flushEffects();
    await vi.waitFor(() => {
      expect(vi.mocked(globalThis.fetch)).toHaveBeenCalledTimes(2);
    });

    // The reload keeps the previous rows mounted while the request is pending.
    expect(service.adrs.value().length).toBe(2);
    resolveReload(mockFetchResponse({ items: [mockAdrList[0]], diagnostics: [], generation: 2 }));
    await vi.waitFor(() => {
      expect(service.adrs.value().length).toBe(1);
    });
  });

  it('reports an error when the list request fails', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue({ ok: false, status: 500 } as Response);

    service.adrs.reload();
    await vi.waitFor(() => {
      expect(service.adrs.error()).toBeTruthy();
    });

    expect((service.adrs.error() as Error).message).toBe('errors.adr.loadFailed');
  });

  it('fetches a single ADR detail via getAdrResource and surfaces the ETag', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(mockDetail, { headers: { etag: '"abc123"' } }));

    const detail = TestBed.runInInjectionContext(() => service.getAdrResource(signal('adr-1')));
    detail.value();
    TestBed.flushEffects();
    await vi.waitFor(() => {
      expect(detail.value()?.detail.title).toBe('Test ADR');
    });

    expect(fetchUrls().some(url => url.endsWith('/api/adrs/adr-1'))).toBe(true);
    expect(detail.value()?.detail.body).toBe('# Test\nBody content');
    expect(detail.value()?.etag).toBe('"abc123"');
  });

  it('does not fetch a detail for an empty uuid', async () => {
    const detail = TestBed.runInInjectionContext(() => service.getAdrResource(signal('')));
    detail.value();
    TestBed.flushEffects();
    await vi.waitFor(() => {
      expect(detail.value()).toBeUndefined();
    });

    expect(fetchUrls().some(url => /\/api\/adrs\/[^/]+$/.test(url))).toBe(false);
  });

  it('reports a stable error code when the detail fetch fails', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue({ ok: false, status: 404 } as Response);

    const detail = TestBed.runInInjectionContext(() => service.getAdrResource(signal('adr-1')));
    detail.value();
    TestBed.flushEffects();
    await vi.waitFor(() => {
      expect(detail.error()).toBeTruthy();
    });

    expect(detail.error()).toBeInstanceOf(Error);
    expect((detail.error() as Error).message).toBe('errors.adr.loadDetailFailed');
  });

  it('surfaces the settingsNotLoaded code when the API base path is empty', async () => {
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      providers: [
        { provide: CLOCK, useExisting: SystemClock },
        { provide: SettingsService, useValue: { apiBaseUrl: signal(''), loaded: signal(true) } as unknown as SettingsService },
        { provide: LogService, useClass: ConsoleLogService },
        AdrServiceImpl,
        { provide: AdrService, useExisting: AdrServiceImpl },
        { provide: NetworkStatusService, useExisting: NetworkStatusServiceImpl },
      ],
    });
    const svc = TestBed.inject(AdrServiceImpl);

    const detail = TestBed.runInInjectionContext(() => svc.getAdrResource(signal('adr-1')));
    detail.value();
    TestBed.flushEffects();
    await vi.waitFor(() => {
      expect(detail.error()).toBeTruthy();
    });

    expect((detail.error() as Error).message).toBe('errors.adr.settingsNotLoaded');
  });

  it('resolves a single instance across the abstract and impl tokens', () => {
    expect(TestBed.inject(AdrService)).toBe(TestBed.inject(AdrServiceImpl));
  });

  describe('createAdr', () => {
    it('creates an ADR with the full body and returns its ETag', async () => {
      const payload: AdrDetail = { ...mockDetail, id: 'adr-new', title: 'New ADR', status: 'proposed' };
      vi.mocked(globalThis.fetch).mockResolvedValue(
        mockFetchResponse(payload, { headers: { etag: '"created-etag"' } }),
      );

      const created = await service.createAdr(payload);

      expect(created).toEqual({ detail: payload, etag: '"created-etag"' });
      const request = vi.mocked(globalThis.fetch).mock.calls[0]?.[0] as unknown as Request;
      expect(request.url.endsWith('/api/adrs')).toBe(true);
      expect(request.method).toBe('POST');
      await expect(request.text()).resolves.toContain('"id":"adr-new"');
    });

    it('maps a schema rejection (422) to its field detail', async () => {
      vi.mocked(globalThis.fetch).mockResolvedValue({
        ok: false,
        status: 422,
        text: async () =>
          JSON.stringify({
            title: 'Unprocessable Entity',
            status: 422,
            detail: 'validation failed',
            errors: [{ location: 'body.decision-makers[0].email', message: 'invalid email' }],
          }),
      } as Response);

      await expect(service.createAdr(mockDetail)).rejects.toBeInstanceOf(AdrSchemaRejectedError);
    });

    it('throws a stable error code on failure', async () => {
      vi.mocked(globalThis.fetch).mockResolvedValue({ ok: false, status: 500 } as Response);

      await expect(service.createAdr(mockDetail)).rejects.toMatchObject({
        message: 'errors.adr.createFailed',
        cause: { status: 500 },
      });
    });
  });

  describe('updateAdr', () => {
    it('sends If-Match and returns the new detail with its ETag', async () => {
      const updated: AdrDetail = { ...mockDetail, title: 'Updated ADR', body: '# Updated' };
      vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(updated, { headers: { etag: '"new-etag"' } }));

      const result = await service.updateAdr('adr-1', updated, '"old-etag"');

      expect(result.detail).toEqual(updated);
      expect(result.etag).toBe('"new-etag"');
      const request = vi.mocked(globalThis.fetch).mock.calls[0]?.[0] as unknown as Request;
      expect(request.url.endsWith('/api/adrs/adr-1')).toBe(true);
      expect(request.method).toBe('PUT');
      expect(request.headers.get('If-Match')).toBe('"old-etag"');
    });

    it('throws PreconditionFailedError on a 412', async () => {
      vi.mocked(globalThis.fetch).mockResolvedValue({ ok: false, status: 412 } as Response);

      await expect(service.updateAdr('adr-1', mockDetail, '"old-etag"')).rejects.toBeInstanceOf(PreconditionFailedError);
    });

    it('maps a schema rejection (422) to its field detail', async () => {
      vi.mocked(globalThis.fetch).mockResolvedValue({
        ok: false,
        status: 422,
        text: async () =>
          JSON.stringify({
            title: 'Unprocessable Entity',
            status: 422,
            detail: 'validation failed',
            errors: [
              {
                location: 'body.decision-makers[0].email',
                message: 'expected value to be an email',
              },
            ],
          }),
      } as Response);

      await expect(service.updateAdr('adr-1', mockDetail, '"old-etag"')).rejects.toMatchObject({
        name: 'AdrSchemaRejectedError',
        detail: 'body.decision-makers[0].email: expected value to be an email',
      });
    });

    it('throws a stable error code on network failure', async () => {
      vi.mocked(globalThis.fetch).mockResolvedValue({ ok: false, status: 500 } as Response);

      await expect(service.updateAdr('adr-1', mockDetail, '"old-etag"')).rejects.toMatchObject({
        message: 'errors.adr.updateFailed',
        cause: { adrUuid: 'adr-1', status: 500 },
      });
    });
  });

  describe('validation', () => {
    it('posts a draft to the validate endpoint', async () => {
      vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse([]));

      const findings = await service.validateAdr(mockDetail);

      expect(findings).toEqual([]);
      const request = vi.mocked(globalThis.fetch).mock.calls[0]?.[0] as unknown as Request;
      expect(request.url.endsWith('/api/adrs/validate')).toBe(true);
      expect(request.method).toBe('POST');
    });

    it('posts an existing draft to the edit validate endpoint', async () => {
      vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse([]));

      const findings = await service.validateAdrEdit('adr-1', mockDetail);

      expect(findings).toEqual([]);
      const request = vi.mocked(globalThis.fetch).mock.calls[0]?.[0] as unknown as Request;
      expect(request.url.endsWith('/api/adrs/adr-1/validate')).toBe(true);
      expect(request.method).toBe('POST');
    });
  });
});
