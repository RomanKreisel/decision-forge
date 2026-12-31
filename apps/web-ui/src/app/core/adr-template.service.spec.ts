import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { signal } from '@angular/core';
import { AdrTemplateService } from './adr-template.service';
import { AdrValidationRejectedError, PreconditionFailedError } from './errors';
import { useHttpClientBaseUrl } from './api/testing';
import { CLOCK, SystemClock } from './clock.token';
import { LogService, ConsoleLogService } from './log.service';
import { SettingsService } from './settings.service';
import { NetworkStatusService, NetworkStatusServiceImpl } from './network-status.service';
import type { AdrTemplate } from './model/adr.model';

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

function lastRequest(path: string, method?: string): Request {
  const matches = vi
    .mocked(globalThis.fetch)
    .mock.calls.map(call => call[0] as unknown as Request)
    .filter(
      request => typeof request?.url === 'string' && request.url.includes(path) && (method === undefined || request.method === method),
    );
  if (matches.length === 0) {
    throw new Error(`No request to ${path} was made`);
  }
  return matches.at(-1)!;
}

const template: AdrTemplate = {
  name: 'Default ADR template',
  path: 'templates/adr-template.md',
  content: '---\nid: "<uuid-v4>"\n---\n\n# <concise statement of what was decided>\n',
};

describe('AdrTemplateService', () => {
  let service: AdrTemplateService;

  useHttpClientBaseUrl();

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        { provide: CLOCK, useExisting: SystemClock },
        { provide: SettingsService, useValue: { apiBaseUrl: signal('http://localhost'), loaded: signal(true) } as unknown as SettingsService },
        { provide: LogService, useClass: ConsoleLogService },
        AdrTemplateService,
        { provide: NetworkStatusService, useExisting: NetworkStatusServiceImpl },
      ],
    });
    vi.spyOn(globalThis, 'fetch').mockResolvedValue({ ok: false, status: 404 } as Response);
    service = TestBed.inject(AdrTemplateService);
    vi.mocked(globalThis.fetch).mockClear();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('loads the template and surfaces its ETag', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(template, { headers: { etag: '"template-etag"' } }));

    service.template.reload();
    await vi.waitFor(() => {
      expect(service.template.value()?.template.content).toBe(template.content);
    });

    expect(lastRequest('/api/adr-template').url.endsWith('/api/adr-template')).toBe(true);
    expect(service.template.value()?.etag).toBe('"template-etag"');
  });

  it('loads the selected configured template by name', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(template, { headers: { etag: '"template-etag"' } }));

    service.select('Second');
    service.template.reload();
    await vi.waitFor(() => {
      expect(service.template.value()?.template.content).toBe(template.content);
    });

    expect(new URL(lastRequest('/api/adr-template').url).searchParams.get('name')).toBe('Second');
  });

  it('sends the selected template name when updating and resetting', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(template, { headers: { etag: '"new-etag"' } }));

    service.select('Second');
    await service.updateTemplate(template.content, '"old-etag"');
    expect(new URL(lastRequest('/api/adr-template', 'PUT').url).searchParams.get('name')).toBe('Second');

    await service.resetTemplate();
    expect(new URL(lastRequest('/api/adr-template/reset', 'POST').url).searchParams.get('name')).toBe('Second');
  });

  it('validates a draft through the template validate endpoint', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse([]));

    const findings = await service.validateTemplate(template.content);

    expect(findings).toEqual([]);
    expect(lastRequest('/api/adr-template/validate', 'POST').url.endsWith('/api/adr-template/validate')).toBe(true);
    expect(lastRequest('/api/adr-template/validate', 'POST').method).toBe('POST');
  });

  it('sends If-Match when updating and returns the new ETag', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(template, { headers: { etag: '"new-etag"' } }));

    const result = await service.updateTemplate(template.content, '"old-etag"');

    expect(result.etag).toBe('"new-etag"');
    expect(lastRequest('/api/adr-template', 'PUT').url.endsWith('/api/adr-template')).toBe(true);
    expect(lastRequest('/api/adr-template', 'PUT').method).toBe('PUT');
    expect(lastRequest('/api/adr-template', 'PUT').headers.get('If-Match')).toBe('"old-etag"');
  });

  it('maps a stale ETag to PreconditionFailedError', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue({ ok: false, status: 412 } as Response);

    await expect(service.updateTemplate(template.content, '"old-etag"')).rejects.toBeInstanceOf(PreconditionFailedError);
  });

  it('maps a rejected template to AdrValidationRejectedError', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue({ ok: false, status: 400 } as Response);

    await expect(service.updateTemplate(template.content, '"old-etag"')).rejects.toBeInstanceOf(AdrValidationRejectedError);
  });

  it('resets the template and returns the new ETag', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(template, { headers: { etag: '"reset-etag"' } }));

    const result = await service.resetTemplate();

    expect(result.template).toEqual(template);
    expect(result.etag).toBe('"reset-etag"');
    expect(lastRequest('/api/adr-template/reset', 'POST').url.endsWith('/api/adr-template/reset')).toBe(true);
    expect(lastRequest('/api/adr-template/reset', 'POST').method).toBe('POST');
  });
});
