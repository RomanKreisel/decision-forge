import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { UiStateService } from './ui-state.service';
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

function lastRequest(): Request {
  return vi.mocked(globalThis.fetch).mock.calls.at(-1)?.[0] as Request;
}

describe('UiStateService', () => {
  let service: UiStateService;

  useHttpClientBaseUrl();

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        { provide: LogService, useValue: { getInstance: () => ({ warn: () => undefined }) } },
      ],
    });
    service = TestBed.inject(UiStateService);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(mockFetchResponse({}));
  });

  afterEach(() => {
    vi.restoreAllMocks();
    TestBed.resetTestingModule();
  });

  it('loads the complete state from the server store', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValueOnce(mockFetchResponse({
      theme: 'dark',
      language: 'de',
      editorMode: 'markdown',
      editorTab: 'preview',
      chatMode: 'read',
      reviewMode: 'file',
      adrPreviewCollapsed: true,
      searchAnswerCollapsed: true,
      adrTocCollapsed: false,
    }));

    await expect(service.load()).resolves.toEqual({
      theme: 'dark',
      language: 'de',
      editorMode: 'markdown',
      editorTab: 'preview',
      chatMode: 'read',
      reviewMode: 'file',
      adrPreviewCollapsed: true,
      searchAnswerCollapsed: true,
      adrTocCollapsed: false,
    });
    const request = lastRequest();
    expect(request.method).toBe('GET');
    expect(request.url.endsWith('/api/ui-state')).toBe(true);
  });

  it('falls back to the documented defaults for invalid values', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValueOnce(mockFetchResponse({
      theme: 'neon',
      language: 'fr',
      editorMode: 'plain',
      editorTab: 'side',
      chatMode: 'ask',
      reviewMode: 'list',
    }));

    await expect(service.load()).resolves.toEqual({
      theme: 'system',
      language: 'auto',
      editorMode: 'wysiwyg',
      editorTab: 'write',
      chatMode: 'edit',
      reviewMode: 'blocks',
      adrPreviewCollapsed: false,
      searchAnswerCollapsed: false,
      adrTocCollapsed: true,
    });
  });

  it('returns null instead of failing the app when the request fails', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValueOnce(mockFetchResponse({ detail: 'boom' }, { ok: false, status: 500 }));
    await expect(service.load()).resolves.toBeNull();
  });

  it('patches only the provided keys', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValueOnce(mockFetchResponse({ theme: 'light' }));

    await expect(service.patch({ theme: 'light' })).resolves.toBe(true);
    const request = lastRequest();
    expect(request.method).toBe('PATCH');
    expect(JSON.parse(await request.text())).toEqual({ theme: 'light' });
  });

  it('reports a failed patch without throwing', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValueOnce(mockFetchResponse({ detail: 'boom' }, { ok: false, status: 500 }));
    await expect(service.patch({ chatMode: 'read' })).resolves.toBe(false);
  });
});
