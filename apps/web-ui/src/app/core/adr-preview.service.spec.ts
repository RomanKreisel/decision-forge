import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { AdrPreviewService } from './adr-preview.service';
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

describe('AdrPreviewService', () => {
  let service: AdrPreviewService;
  let debug: ReturnType<typeof vi.fn>;

  useHttpClientBaseUrl();

  beforeEach(() => {
    debug = vi.fn();
    TestBed.configureTestingModule({
      providers: [
        { provide: LogService, useValue: { getInstance: () => ({ debug }) } },
      ],
    });
    service = TestBed.inject(AdrPreviewService);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(mockFetchResponse({ preview: 'short' }));
  });

  afterEach(() => {
    vi.restoreAllMocks();
    TestBed.resetTestingModule();
  });

  it('loads the preview for the requested ADR', async () => {
    await expect(service.preview('adr-1')).resolves.toBe('short');

    const request = vi.mocked(globalThis.fetch).mock.calls.at(-1)?.[0] as unknown as Request;
    expect(request.method).toBe('GET');
    expect(new URL(request.url).pathname).toBe('/api/adrs/adr-1/preview');
    expect(debug).not.toHaveBeenCalled();
  });

  it('surfaces the server detail and HTTP status on failure', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'preview unavailable' }, { ok: false, status: 503 }),
    );

    await expect(service.preview('adr-1')).rejects.toMatchObject({
      message: 'preview unavailable',
      cause: { status: 503 },
    });
    expect(debug).toHaveBeenCalledWith('loading ADR preview failed', expect.any(Error));
  });

  it('falls back to an unknown-error message when the server has no detail', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({}, { ok: false, status: 500 }),
    );

    await expect(service.preview('adr-1')).rejects.toMatchObject({
      message: 'unknown error',
      cause: { status: 500 },
    });
  });
});
