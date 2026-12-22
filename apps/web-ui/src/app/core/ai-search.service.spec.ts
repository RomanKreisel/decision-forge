import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { AiSearchService } from './ai-search.service';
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

function lastRequest(): Request {
  return vi.mocked(globalThis.fetch).mock.calls.at(-1)?.[0] as unknown as Request;
}

describe('AiSearchService', () => {
  let service: AiSearchService;

  useHttpClientBaseUrl();

  beforeEach(() => {
    TestBed.configureTestingModule({});
    service = TestBed.inject(AiSearchService);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      mockFetchResponse({ hits: [{ reference: 'adr://1', title: 'One' }], answer: 'because' }),
    );
  });

  afterEach(() => {
    vi.restoreAllMocks();
    TestBed.resetTestingModule();
  });

  it('sends the query and selected statuses and returns the ranked hits', async () => {
    const result = await service.search('caching', ['accepted', 'proposed']);

    expect(result.hits).toHaveLength(1);
    expect(result.answer).toBe('because');
    const url = new URL(lastRequest().url);
    expect(url.pathname).toBe('/api/ai/search');
    expect(url.searchParams.get('q')).toBe('caching');
    expect(url.searchParams.getAll('status')).toEqual(['accepted', 'proposed']);
  });

  it('omits the status filter when no status is selected', async () => {
    await service.search('caching', []);

    const url = new URL(lastRequest().url);
    expect(url.searchParams.get('q')).toBe('caching');
    expect(url.searchParams.has('status')).toBe(false);
  });

  it('surfaces the server detail and status on failure', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ detail: 'no embedding model configured' }, { ok: false, status: 422 }),
    );

    await expect(service.search('caching', [])).rejects.toMatchObject({
      message: 'no embedding model configured',
      cause: { status: 422 },
    });
  });

  it('uses a stable fallback message when the server detail is empty', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({}, { ok: false, status: 500 }),
    );

    await expect(service.search('caching', [])).rejects.toMatchObject({
      message: 'search request failed',
      cause: { status: 500 },
    });
  });
});
