import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { signal } from '@angular/core';
import { ApiTransportService } from './api-transport.service';
import { SettingsService } from './settings.service';
import { NetworkStatusService } from './network-status.service';
import { WebLifecycleService } from './web-lifecycle.service';
import { listAdrs } from './api/generated';
import { client } from './api/generated/client.gen';
import { resolveApiUrl } from './api/transport';

describe('ApiTransportService', () => {
  let service: ApiTransportService;
  let markReachable: ReturnType<typeof vi.fn>;
  let markUnreachable: ReturnType<typeof vi.fn>;
  let setAuthRequired: ReturnType<typeof vi.fn>;
  let fetchMock: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    markReachable = vi.fn();
    markUnreachable = vi.fn();
    setAuthRequired = vi.fn();
    fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);
    TestBed.configureTestingModule({
      providers: [
        {
          provide: SettingsService,
          useValue: { apiBaseUrl: signal('https://api.test'), loaded: signal(true) } as unknown as SettingsService,
        },
        {
          provide: NetworkStatusService,
          useValue: { markReachable, markUnreachable } as unknown as NetworkStatusService,
        },
        {
          provide: WebLifecycleService,
          useValue: { setAuthRequired } as unknown as WebLifecycleService,
        },
      ],
    });
    service = TestBed.inject(ApiTransportService);
  });

  afterEach(() => {
    client.setConfig({ baseUrl: '', fetch: undefined });
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    TestBed.resetTestingModule();
  });

  it('resolves API paths against the runtime base URL with credentials', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({ ok: true }), { status: 200 }));

    const response = await service.fetch('/api/adrs');

    expect(response.ok).toBe(true);
    expect(fetchMock).toHaveBeenCalledWith(
      'https://api.test/api/adrs',
      expect.objectContaining({ credentials: 'include' }),
    );
    expect(markReachable).toHaveBeenCalled();
    expect(setAuthRequired).toHaveBeenCalledWith(false);
  });

  it('reports a protected 401/403 as auth-required and public probes as reachable only', async () => {
    fetchMock.mockResolvedValueOnce(new Response('', { status: 401 }));
    await service.fetch('/api/config');
    expect(setAuthRequired).toHaveBeenCalledWith(true);

    setAuthRequired.mockClear();
    fetchMock.mockResolvedValueOnce(new Response('', { status: 401 }));
    await service.fetch('/api/auth/session');
    expect(setAuthRequired).not.toHaveBeenCalled();
    expect(markReachable).toHaveBeenCalled();
  });

  it('reports network failures but does not treat an abort as unreachable', async () => {
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    await expect(service.fetch('/api/adrs')).rejects.toThrow('Failed to fetch');
    expect(markUnreachable).toHaveBeenCalledTimes(1);

    markUnreachable.mockClear();
    fetchMock.mockRejectedValueOnce(Object.assign(new Error('aborted'), { name: 'AbortError' }));
    await expect(service.fetch('/api/adrs')).rejects.toThrow('aborted');
    expect(markUnreachable).not.toHaveBeenCalled();
  });

  it('drives the generated client through the same auth handling and base URL', async () => {
    fetchMock.mockResolvedValueOnce(new Response(JSON.stringify({ detail: 'auth required' }), {
      status: 401,
      headers: { 'Content-Type': 'application/json' },
    }));

    const result = await listAdrs();

    expect(result.error).toBeDefined();
    const request = fetchMock.mock.calls[0]?.[0] as Request;
    expect(request.url).toBe('https://api.test/api/adrs');
    expect(setAuthRequired).toHaveBeenCalledWith(true);
  });
});

describe('resolveApiUrl', () => {
  it('prefixes relative paths and leaves absolute URLs alone', () => {
    expect(resolveApiUrl('http://localhost:4200/', '/api/adrs')).toBe('http://localhost:4200/api/adrs');
    expect(resolveApiUrl('', '/api/adrs')).toBe('/api/adrs');
    expect(resolveApiUrl('http://localhost', 'https://example.com/api')).toBe('https://example.com/api');
  });
});
