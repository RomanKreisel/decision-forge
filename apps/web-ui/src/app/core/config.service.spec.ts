import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { signal } from '@angular/core';
import { ConfigService } from './config.service';
import { ConfigValidationError, PreconditionFailedError } from './errors';
import { useHttpClientBaseUrl } from './api/testing';
import { CLOCK, SystemClock } from './clock.token';
import { LogService, ConsoleLogService } from './log.service';
import { SettingsService } from './settings.service';
import { NetworkStatusService, NetworkStatusServiceImpl } from './network-status.service';
import type { AiKeyStatus, ProjectConfig } from './model/config.model';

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

function lastRequest(): Request {
  return vi.mocked(globalThis.fetch).mock.calls.at(-1)?.[0] as unknown as Request;
}

const config: ProjectConfig = {
  version: 1,
  adrDir: 'docs/adr',
  attachments: { maxFileBytes: 10485760 },
  labels: ['Process', 'Technology'],
  templates: [{ name: 'Default', path: 'templates/adr-template.md' }],
  aiProvider: 'openrouter',
  aiEnabled: false,
  sidecarAutoUpdate: true,
  aiAutoKeepOldestChanges: false,
  aiEmbeddingModel: 'openai/text-embedding-3-small',
  aiChatModel: 'openai/gpt-6-luna',
  aiSummaryModel: 'openai/gpt-6-luna',
  aiChatSystemPrompt: 'You are a decision-record assistant.',
  aiSearchModel: 'openai/gpt-6-luna',
  aiSearchPrompt: 'Rank the candidates.',
  aiSearchAnswerPrompt: 'Answer from the candidates.',
  aiCostCapUsd: 0.5,
  aiRunTimeoutSeconds: 600,
  aiWebSearchProvider: 'wikipedia',
  serverPrompts: [],
  aiProviderDescriptors: [
    {
      id: 'openrouter',
      labelKey: 'settings.providerOpenrouter',
      keyURL: 'https://openrouter.ai/keys',
      selectable: true,
      defaults: {
        chatModel: 'openai/gpt-6-luna',
        summaryModel: 'openai/gpt-6-luna',
        searchModel: 'openai/gpt-6-luna',
        embeddingModel: 'openai/text-embedding-3-small',
      },
    },
  ],
  supportedAiProviders: ['openrouter'],
  webSearchProviders: ['wikipedia', 'tavily'],
  webSearchProviderDescriptors: [
    {
      id: 'wikipedia',
      labelKey: 'settings.webSearchProvider.wikipedia',
      requiresKey: false,
    },
    {
      id: 'tavily',
      labelKey: 'settings.webSearchProvider.tavily',
      keyURL: 'https://app.tavily.com/home',
      requiresKey: true,
    },
  ],
};

const keyStatus: AiKeyStatus = { provider: 'openrouter', scope: 'global', configured: true };
const webSearchKeyStatus = { provider: 'tavily', configured: true };

const update = {
  adrDir: 'docs/decisions',
  attachments: { maxFileBytes: 10485760 },
  labels: ['Process', 'Technology'],
  templates: config.templates,
  aiProvider: 'openrouter',
  aiEnabled: false,
  sidecarAutoUpdate: true,
  aiAutoKeepOldestChanges: false,
  aiEmbeddingModel: 'openai/text-embedding-3-small',
  aiChatModel: 'openai/gpt-6-luna',
  aiSummaryModel: 'openai/gpt-6-luna',
  aiChatSystemPrompt: 'You are a decision-record assistant.',
  aiSearchModel: 'openai/gpt-6-luna',
  aiSearchPrompt: 'Rank the candidates.',
  aiSearchAnswerPrompt: 'Answer from the candidates.',
  aiWebSearchProvider: 'tavily',
  aiCostCapUsd: 2.5,
  aiRunTimeoutSeconds: 120,
};

describe('ConfigService', () => {
  let service: ConfigService;

  useHttpClientBaseUrl();

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        { provide: CLOCK, useExisting: SystemClock },
        { provide: SettingsService, useValue: { apiBaseUrl: signal('http://localhost'), loaded: signal(true) } as unknown as SettingsService },
        { provide: LogService, useClass: ConsoleLogService },
        ConfigService,
        { provide: NetworkStatusService, useExisting: NetworkStatusServiceImpl },
      ],
    });
    vi.spyOn(globalThis, 'fetch').mockResolvedValue({ ok: false, status: 404 } as Response);
    service = TestBed.inject(ConfigService);
    vi.mocked(globalThis.fetch).mockClear();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('loads the config and surfaces its ETag', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(config, { headers: { etag: '"config-etag"' } }));

    service.config.reload();
    await vi.waitFor(() => {
      expect(service.config.value()?.config.adrDir).toBe(config.adrDir);
    });

    const configRequest = vi.mocked(globalThis.fetch).mock.calls
      .map(([request]) => new URL((request as unknown as Request).url))
      .find(url => url.pathname === '/api/config');
    expect(configRequest).toBeDefined();
    expect(service.config.value()?.etag).toBe('"config-etag"');
  });

  it('surfaces a 422 load message from the server', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse(
        { title: 'Unprocessable Entity', status: 422, detail: 'adr_dir is required' },
        { ok: false, status: 422 },
      ),
    );

    service.config.reload();
    await vi.waitFor(() => {
      expect((service.config.error() as Error | undefined)?.message).toBe('adr_dir is required');
    });
  });

  it('guards display reads after a failed config load', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse({ title: 'Not Found', status: 404 }, { ok: false, status: 404 }));

    service.config.reload();
    await vi.waitFor(() => {
      expect(service.config.error()).toBeDefined();
    });

    // A raw resource read throws in the error state and would abort the render
    // of any view that reads it; the guarded accessors return undefined.
    expect(() => service.config.value()).toThrow();
    expect(service.currentConfig()).toBeUndefined();
    expect(service.currentConfigResource()).toBeUndefined();
    expect(service.currentKeyStatus()).toBeUndefined();
  });

  it('normalizes null list fields from the API', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse({ ...config, templates: null, supportedAiProviders: null, webSearchProviders: null, webSearchProviderDescriptors: null, aiProviderDescriptors: null }));

    service.config.reload();
    await vi.waitFor(() => {
      expect(service.config.value()?.config.templates).toEqual([]);
    });

    expect(service.config.value()?.config.supportedAiProviders).toEqual([]);
    expect(service.config.value()?.config.webSearchProviders).toEqual([]);
    expect(service.config.value()?.config.webSearchProviderDescriptors).toEqual([]);
    expect(service.config.value()?.config.aiProviderDescriptors).toEqual([]);
  });

  it('sends If-Match when updating and returns the new ETag', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(config, { headers: { etag: '"new-etag"' } }));

    const result = await service.updateConfig(update, '"old-etag"');

    expect(result.etag).toBe('"new-etag"');
    expect(lastRequest().url.endsWith('/api/config')).toBe(true);
    expect(lastRequest().method).toBe('PUT');
    expect(lastRequest().headers.get('If-Match')).toBe('"old-etag"');
    expect(JSON.parse(await lastRequest().clone().text())).toMatchObject({
      aiEnabled: false,
          aiAutoKeepOldestChanges: false,
      aiEmbeddingModel: 'openai/text-embedding-3-small',
      aiChatModel: 'openai/gpt-6-luna',
      aiSummaryModel: 'openai/gpt-6-luna',
      aiChatSystemPrompt: 'You are a decision-record assistant.',
      aiSearchModel: 'openai/gpt-6-luna',
      aiSearchPrompt: 'Rank the candidates.',
      aiSearchAnswerPrompt: 'Answer from the candidates.',
      aiCostCapUsd: 2.5,
      aiRunTimeoutSeconds: 120,
      aiWebSearchProvider: 'tavily',
    });
  });

  it('loads role-compatible model options from the API', async () => {
    const models = [{
      id: 'vendor/embed-v1',
      name: 'Embedding V1',
      contextLength: 32_000,
      promptPricePerToken: '0.000001',
      completionPricePerToken: '0',
    }];
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(models));

    await expect(service.listAiModels('embedding')).resolves.toEqual(models);
    const url = new URL(lastRequest().url);
    expect(url.searchParams.get('role')).toBe('embedding');
    expect(url.searchParams.get('provider')).toBeNull();
  });

  it('passes a staged provider and plan to the catalog request', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse([]));

    await service.listAiModels('chat', { provider: 'opencode', plan: 'payg' });

    const url = new URL(lastRequest().url);
    expect(url.searchParams.get('role')).toBe('chat');
    expect(url.searchParams.get('provider')).toBe('opencode');
    expect(url.searchParams.get('plan')).toBe('payg');
  });

  it('maps a stale ETag to PreconditionFailedError', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue({ ok: false, status: 412 } as Response);

    await expect(service.updateConfig(update, '"old-etag"')).rejects.toBeInstanceOf(PreconditionFailedError);
  });

  it('maps a rejected config to ConfigValidationError with the server message', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse(
        { title: 'Unprocessable Entity', status: 422, detail: 'adr_dir is required', errors: [{ message: 'adr_dir is required' }] },
        { ok: false, status: 422 },
      ),
    );

    await expect(service.updateConfig(update, '"old-etag"')).rejects.toMatchObject({
      name: 'ConfigValidationError',
      message: 'adr_dir is required',
    });
  });

  it('maps other update failures to a translated error', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue({ ok: false, status: 500 } as Response);

    await expect(service.updateConfig(update, '"old-etag"')).rejects.toThrow('errors.config.updateFailed');
  });

  it('loads the key status', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(keyStatus));

    service.keyStatus.reload();
    await vi.waitFor(() => {
      expect(service.keyStatus.value()).toEqual(keyStatus);
    });

    const requests = vi.mocked(globalThis.fetch).mock.calls
      .map(([request]) => request as unknown as Request);
    expect(requests.some(request =>
      new URL(request.url).pathname === '/api/config/ai-key' && request.method === 'GET')).toBe(true);
  });

  it('stores the key and refreshes the status', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(keyStatus));

    const result = await service.setAiKey('secret-value');

    expect(result).toEqual(keyStatus);
    const requests = vi.mocked(globalThis.fetch).mock.calls;
    expect(requests.some(([request]) => (request as unknown as Request).method === 'PUT')).toBe(true);
    await vi.waitFor(() => {
      expect(requests.some(([request]) => (request as unknown as Request).method === 'GET')).toBe(true);
    });
  });

  it('maps an empty-key rejection to ConfigValidationError', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ title: 'Unprocessable Entity', status: 422, detail: 'apiKey is required' }, { ok: false, status: 422 }),
    );

    await expect(service.setAiKey(' ')).rejects.toBeInstanceOf(ConfigValidationError);
  });

  it('removes the key and refreshes the status', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse({ provider: 'openrouter', scope: 'global', configured: false }));

    const result = await service.deleteAiKey();

    expect(result.configured).toBe(false);
    const requests = vi.mocked(globalThis.fetch).mock.calls;
    expect(requests.some(([request]) => (request as unknown as Request).method === 'DELETE')).toBe(true);
    await vi.waitFor(() => {
      expect(requests.some(([request]) => (request as unknown as Request).method === 'GET')).toBe(true);
    });
  });

  it('refreshes the key status after a config save so a provider change re-binds it', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(config, { headers: { etag: '"new-etag"' } }));

    await service.updateConfig(update, '"old-etag"');

    const requests = vi.mocked(globalThis.fetch).mock.calls;
    await vi.waitFor(() => {
      expect(requests.some(([request]) => (request as unknown as Request).url.endsWith('/api/config/ai-key'))).toBe(true);
    });
  });

  it('loads the web-search key status', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(webSearchKeyStatus));

    service.webSearchKeyStatus.reload();
    await vi.waitFor(() => {
      expect(service.webSearchKeyStatus.value()).toEqual(webSearchKeyStatus);
    });

    const requests = vi.mocked(globalThis.fetch).mock.calls
      .map(([request]) => request as unknown as Request);
    expect(requests.some(request =>
      new URL(request.url).pathname === '/api/config/web-search-key' && request.method === 'GET')).toBe(true);
  });

  it('stores the web-search key and refreshes the status', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse(webSearchKeyStatus));

    const result = await service.setWebSearchKey('tavily-secret-value');

    expect(result).toEqual(webSearchKeyStatus);
    const requests = vi.mocked(globalThis.fetch).mock.calls
      .map(([request]) => request as unknown as Request);
    const put = requests.find(request =>
      new URL(request.url).pathname === '/api/config/web-search-key' && request.method === 'PUT');
    expect(put).toBeDefined();
    expect(await put?.clone().text()).toBe('{"apiKey":"tavily-secret-value"}');
    const putIndex = requests.indexOf(put as Request);
    await vi.waitFor(() => {
      const current = vi.mocked(globalThis.fetch).mock.calls
        .map(([request]) => request as unknown as Request);
      expect(current.slice(putIndex + 1).some(request =>
        new URL(request.url).pathname === '/api/config/web-search-key' && request.method === 'GET')).toBe(true);
    });
  });

  it('maps an empty web-search key rejection to ConfigValidationError', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(
      mockFetchResponse({ title: 'Unprocessable Entity', status: 422, detail: 'apiKey is required' }, { ok: false, status: 422 }),
    );

    await expect(service.setWebSearchKey(' ')).rejects.toBeInstanceOf(ConfigValidationError);
  });

  it('removes the web-search key and refreshes the status', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue(mockFetchResponse({ provider: 'tavily', configured: false }));

    const result = await service.deleteWebSearchKey();

    expect(result.configured).toBe(false);
    const requests = vi.mocked(globalThis.fetch).mock.calls
      .map(([request]) => request as unknown as Request);
    const deleteRequest = requests.find(request =>
      new URL(request.url).pathname === '/api/config/web-search-key' && request.method === 'DELETE');
    expect(deleteRequest).toBeDefined();
    const deleteIndex = requests.indexOf(deleteRequest as Request);
    await vi.waitFor(() => {
      const current = vi.mocked(globalThis.fetch).mock.calls
        .map(([request]) => request as unknown as Request);
      expect(current.slice(deleteIndex + 1).some(request =>
        new URL(request.url).pathname === '/api/config/web-search-key' && request.method === 'GET')).toBe(true);
    });
  });
});
