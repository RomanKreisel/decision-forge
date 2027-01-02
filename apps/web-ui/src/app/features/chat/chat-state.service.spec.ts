import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { signal } from '@angular/core';
import { ChatStateService, chatRunErrorKey, chatToolKey, chatToolObject, isChangeTool, type ChatStreamEvent } from './chat-state.service';
import { SettingsService } from '../../core/settings.service';
import { NetworkStatusService } from '../../core/network-status.service';
import { LogService } from '../../core/log.service';
import { ConfigService } from '../../core/config.service';
import { ChangesService, type ChangeGroupBody, type ChangeRecordBody } from '../../core/changes.service';
import { EditorStateService } from '../../core/editor-state.service';
import { UiPreferencesService } from '../../core/ui-preferences.service';
import { client } from '../../core/api/generated/client.gen';
import { PreconditionFailedError } from '../../core/errors';
import type { ProjectConfig } from '../../core/model/config.model';

/** Config resource stub: `value()` is a signal, `reload` a spy. */
function chatConfigMock(aiChatModel = 'openai/gpt-6-luna') {
  const config: ProjectConfig = {
    adrDir: 'docs/adr',
    attachments: { maxFileBytes: 10485760 },
    labels: [],
    templates: [],
    aiProvider: 'openrouter',
    aiEnabled: true,
    sidecarAutoUpdate: true,
    aiEmbeddingModel: 'openai/text-embedding-3-small',
    aiChatModel,
    aiSummaryModel: 'openai/gpt-6-luna',
    aiChatSystemPrompt: 'Be concise.',
    aiSearchModel: 'openai/gpt-6-luna',
    aiSearchPrompt: 'Rank the candidates.',
    aiSearchAnswerPrompt: 'Answer from the candidates.',
    aiWebSearchProvider: 'wikipedia',
    aiCostCapUsd: 5,
    aiRunTimeoutSeconds: 600,
    version: 1,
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
    webSearchProviders: ['wikipedia'],
    webSearchProviderDescriptors: [
      {
        id: 'wikipedia',
        labelKey: 'settings.webSearchProvider.wikipedia',
        requiresKey: false,
      },
    ],
  };
  const value = signal<{ config: ProjectConfig; etag: string } | undefined>({ config, etag: '"1"' });
  return {
    resource: { value, hasValue: () => value() !== undefined, reload: vi.fn() },
    currentConfigResource: () => value(),
    currentConfig: () => value()?.config,
    updateConfig: vi.fn().mockResolvedValue({ config, etag: '"2"' }),
    listAiModels: vi.fn().mockResolvedValue([]),
  };
}

function chatMockServices() {
  const groups = signal<ChangeGroupBody[]>([]);
  const records = signal<ChangeRecordBody[]>([]);
  const pending = signal(0);
  const error = signal<string | null>(null);
  const changesStore = {
    groups,
    records,
    pendingCount: pending,
    error,
    load: vi.fn(async () => {
      records.set(groups().flatMap((group) => group.records));
      pending.set(records().filter((record) => record.state === 'pending').length);
    }),
    keep: vi.fn(async () => true),
    revert: vi.fn(async () => true),
    keepGroup: vi.fn(async () => true),
    revertGroup: vi.fn(async () => true),
  };
  const dirtyAdrId = signal<string | null>(null);
  const hasDirtyForm = signal(false);
  const editorState = {
    dirtyAdrId,
    hasDirtyForm,
    saveForChat: vi.fn(async () => true),
  };
  const chatMode = signal<'read' | 'edit'>('edit');
  const prefs = {
    chatMode,
    setChatMode: vi.fn((mode: 'read' | 'edit') => chatMode.set(mode)),
  };
  return { changesStore, editorState, prefs };
}

function chatServiceProviders(config: ReturnType<typeof chatConfigMock>, mocks: ReturnType<typeof chatMockServices>) {
  return [
    { provide: SettingsService, useValue: { apiBaseUrl: signal('') } as unknown as SettingsService },
    {
      provide: NetworkStatusService,
      useValue: { markReachable: vi.fn(), markUnreachable: vi.fn() } as unknown as NetworkStatusService,
    },
    { provide: LogService, useValue: { getInstance: () => ({ debug: vi.fn(), info: vi.fn(), warn: vi.fn(), error: vi.fn() }) } as unknown as LogService },
    { provide: Router, useValue: { navigateByUrl: vi.fn().mockResolvedValue(true), url: '/' } as unknown as Router },
    { provide: ConfigService, useValue: { config: config.resource, currentConfigResource: config.currentConfigResource, currentConfig: config.currentConfig, updateConfig: config.updateConfig, listAiModels: config.listAiModels } as unknown as ConfigService },
    { provide: ChangesService, useValue: mocks.changesStore as unknown as ChangesService },
    { provide: EditorStateService, useValue: mocks.editorState as unknown as EditorStateService },
    { provide: UiPreferencesService, useValue: mocks.prefs as unknown as UiPreferencesService },
  ];
}

function record(id: string, state: ChangeRecordBody['state'] = 'pending'): ChangeRecordBody {
  return {
    id,
    chainId: `chain-${id}`,
    groupId: 'g1',
    runId: 'r1',
    turnId: 't1',
    timestamp: '2026-11-21T10:00:00Z',
    target: 'adr',
    operation: 'update',
    path: `docs/adr/${id}.md`,
    adrUuid: id,
    state,
    blocked: state === 'blocked',
    blockCount: 0,
    revertible: state === 'pending',
    sequence: 1,
    stale: state === 'stale',
    added: 2,
    removed: 1,
    blocks: [],
  };
}

function group(id: string, records: ChangeRecordBody[]): ChangeGroupBody {
  return {
    id,
    summary: 'Update the WAL decision',
    runId: 'r1',
    turnId: 't1',
    timestamp: '2026-11-21T10:00:00Z',
    records,
  };
}

describe('chatRunErrorKey', () => {
  it('maps key_rejected and unsaved targets to their messages', () => {
    expect(chatRunErrorKey('key_rejected')).toBe('errors.chat.keyRejected');
    expect(chatRunErrorKey('unsaved_target')).toBe('errors.chat.unsavedChanges');
    expect(chatRunErrorKey('dirty_target')).toBe('errors.chat.unsavedChanges');
  });

  it('maps known and unknown codes consistently', () => {
    expect(chatRunErrorKey('budget_exceeded')).toBe('errors.chat.budgetExceeded');
    expect(chatRunErrorKey('context_budget')).toBe('errors.chat.contextBudget');
    expect(chatRunErrorKey('unavailable')).toBe('errors.chat.unavailable');
    expect(chatRunErrorKey('tool_limit')).toBe('errors.chat.toolLimit');
    expect(chatRunErrorKey(undefined)).toBe('errors.chat.providerError');
    expect(chatRunErrorKey('mystery_code')).toBe('errors.chat.providerError');
  });
});

describe('chatToolKey', () => {
  it('maps the immediate-write and navigation tools', () => {
    expect(chatToolKey('decision-forge.create_adr')).toBe('chat.tool.createAdr');
    expect(chatToolKey('decision-forge.update_adr')).toBe('chat.tool.updateAdr');
    expect(chatToolKey('decision-forge.supersede_adr')).toBe('chat.tool.supersedeAdr');
    expect(chatToolKey('decision-forge.delete_adr')).toBe('chat.tool.deleteAdr');
    expect(chatToolKey('decision-forge.change_template')).toBe('chat.tool.changeTemplate');
    expect(chatToolKey('decision-forge.search_adrs_keyword')).toBe('chat.tool.searchAdrsKeyword');
    expect(chatToolKey('decision-forge.open_changes')).toBe('chat.tool.openChanges');
    expect(chatToolKey('decision-forge.open_search_results')).toBe('chat.tool.openSearchResults');
    expect(chatToolKey('decision-forge.read_adr')).toBe('chat.tool.readAdr');
  });

  it('keeps a readable label for the legacy batch tool in history', () => {
    expect(chatToolKey('decision-forge.change_adrs')).toBe('chat.tool.changeAdrs');
  });

  it('falls back to a generic phrase for unknown names', () => {
    expect(chatToolKey('decision-forge.future_tool')).toBe('chat.tool.unknown');
    expect(chatToolKey('read_adr')).toBe('chat.tool.readAdr');
  });
});

describe('isChangeTool', () => {
  it('recognises every immediate write tool', () => {
    expect(isChangeTool('decision-forge.create_adr')).toBe(true);
    expect(isChangeTool('decision-forge.update_adr')).toBe(true);
    expect(isChangeTool('decision-forge.supersede_adr')).toBe(true);
    expect(isChangeTool('decision-forge.delete_adr')).toBe(true);
    expect(isChangeTool('change_template')).toBe(true);
    expect(isChangeTool('decision-forge.change_adrs')).toBe(true);
    expect(isChangeTool('decision-forge.read_adr')).toBe(false);
    expect(isChangeTool(undefined)).toBe(false);
  });
});

describe('chatToolObject', () => {
  it('prefers the quoted title and skips numeric values', () => {
    expect(chatToolObject('read "AI as a gated capability"')).toBe('AI as a gated capability');
    expect(chatToolObject('provider=tavily, query=decision records')).toBe('decision records');
    expect(chatToolObject('limit=5, query=locking')).toBe('locking');
  });

  it('returns empty for count-style summaries and legacy dumps', () => {
    expect(chatToolObject('search: 5 results')).toBe('');
    expect(chatToolObject('changes=[map[operation:update]]')).toBe('');
    expect(chatToolObject('summary="Add the WAL rationale"')).toBe('Add the WAL rationale');
    expect(chatToolObject(undefined)).toBe('');
  });
});

function sseResponse(frames: { event: string; data: unknown }[]): Response {
  const encoder = new TextEncoder();
  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const frame of frames) {
        controller.enqueue(encoder.encode(`event: ${frame.event}\ndata: ${JSON.stringify(frame.data)}\n\n`));
      }
      controller.close();
    },
  });
  return { ok: true, body: stream } as unknown as Response;
}

function lastRequestBody(): { message?: string; context?: { adrId?: string }; mode?: string; dirtyAdrId?: string } {
  const call = vi.mocked(globalThis.fetch).mock.calls.at(-1)?.[1] as RequestInit | undefined;
  return JSON.parse(String(call?.body ?? '{}'));
}

function requestUrl(input: RequestInfo | URL): string {
  if (typeof input === 'string') return input;
  if (input instanceof URL) return input.toString();
  return input.url;
}

function requestBody(input: RequestInfo | URL): Promise<unknown> {
  return (input as Request).clone().json() as Promise<unknown>;
}

function deferredResponse(): {
  promise: Promise<Response>;
  resolve: (response: Response) => void;
} {
  let resolve: (response: Response) => void = () => undefined;
  const promise = new Promise<Response>((done) => {
    resolve = done;
  });
  return { promise, resolve };
}

describe('ChatStateService model availability', () => {
  let mocks: ReturnType<typeof chatMockServices>;

  beforeEach(() => {
    TestBed.resetTestingModule();
    mocks = chatMockServices();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('blocks chat until an available model is chosen', async () => {
    const config = chatConfigMock('retired/chat');
    config.listAiModels.mockResolvedValue([
      { id: 'gpt-6-luna', name: 'Luna', contextLength: 1000, promptPricePerToken: '0', completionPricePerToken: '0', available: true },
      { id: 'free-model', name: 'Free', contextLength: 1000, promptPricePerToken: '0', completionPricePerToken: '0', available: false },
    ]);
    TestBed.configureTestingModule({ providers: chatServiceProviders(config, mocks) });
    const fetchSpy = vi.spyOn(globalThis, 'fetch');
    const service = TestBed.inject(ChatStateService);

    await service.refreshModelOptions();
    expect(service.chatModelUnavailable()).toBe(true);

    await service.send('hello');
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(service.runNotice()).toBe('errors.chat.modelUnavailable');

    expect(await service.setChatModel('free-model')).toBe(false);
    expect(service.modelNotice()).toBe('errors.chat.modelUnavailable');
    expect(config.updateConfig).not.toHaveBeenCalled();

    expect(await service.setChatModel('gpt-6-luna')).toBe(true);
    expect(config.updateConfig).toHaveBeenCalledWith(
      expect.objectContaining({ aiChatModel: 'gpt-6-luna', modelValidation: 'changed' }),
      '"1"',
    );
  });

  it('offers chat for a keyless provider and still validates its catalog', async () => {
    const config = chatConfigMock('llama3.2:1b');
    const current = config.resource.value();
    current!.config.aiProvider = 'ollama';
    current!.config.aiProviderDescriptors = [{
      id: 'ollama',
      labelKey: 'settings.providerOllama',
      selectable: true,
      keyless: true,
      hasCatalog: true,
      defaults: {
        chatModel: 'llama3.2:1b',
        summaryModel: 'llama3.2:1b',
        searchModel: 'llama3.2:1b',
        embeddingModel: 'nomic-embed-text',
      },
    }];
    config.listAiModels.mockResolvedValue([
      { id: 'llama3.2:1b', name: 'llama3.2:1b', contextLength: 131072, promptPricePerToken: '0', completionPricePerToken: '0', available: true },
    ]);
    TestBed.configureTestingModule({ providers: chatServiceProviders(config, mocks) });
    const service = TestBed.inject(ChatStateService);

    expect(service.available()).toBe(true);
    await service.refreshModelOptions();
    expect(service.chatModelUnavailable()).toBe(false);
    expect(await service.setChatModel('missing-model')).toBe(false);
    expect(service.modelNotice()).toBe('errors.chat.modelUnavailable');
  });

  it('does not block chat when the catalog cannot be read', async () => {
    const config = chatConfigMock('retired/chat');
    config.listAiModels.mockRejectedValue(new Error('offline'));
    TestBed.configureTestingModule({ providers: chatServiceProviders(config, mocks) });
    vi.spyOn(globalThis, 'fetch').mockResolvedValue({ ok: false, status: 503, body: null } as unknown as Response);
    const service = TestBed.inject(ChatStateService);

    await service.refreshModelOptions();
    expect(service.chatModelUnavailable()).toBe(false);
    expect(service.modelCatalogError()).toBe(true);
  });
});

describe('ChatStateService run context', () => {
  let mocks: ReturnType<typeof chatMockServices>;

  beforeEach(() => {
    TestBed.resetTestingModule();
    mocks = chatMockServices();
    TestBed.configureTestingModule({ providers: chatServiceProviders(chatConfigMock(), mocks) });
    vi.spyOn(globalThis, 'fetch').mockResolvedValue({ ok: false, status: 503, body: null } as unknown as Response);
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('openAdr opens the drawer and navigates to the reader', () => {
    const router = TestBed.inject(Router) as unknown as { navigateByUrl: ReturnType<typeof vi.fn> };
    const service = TestBed.inject(ChatStateService);

    service.openAdr('11111111-1111-4111-8111-111111111111');

    expect(service.drawerOpen()).toBe(true);
    expect(router.navigateByUrl).toHaveBeenCalledWith('/adrs/11111111-1111-4111-8111-111111111111');
  });

  it('sends mode and the dirty ADR id with every run', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue({ ok: false, status: 503, body: null } as unknown as Response);
    const router = TestBed.inject(Router) as unknown as { url: string };
    router.url = '/adrs/11111111-1111-4111-8111-111111111111_ai-as-an-optional-feature/edit';
    mocks.editorState.dirtyAdrId.set('11111111-1111-4111-8111-111111111111');
    mocks.editorState.hasDirtyForm.set(true);
    const service = TestBed.inject(ChatStateService);

    await service.send('what is open?');

    expect(lastRequestBody()).toEqual({
      message: 'what is open?',
      stream: true,
      context: { view: 'editor', adrId: '11111111-1111-4111-8111-111111111111' },
      mode: 'edit',
      dirtyAdrId: '11111111-1111-4111-8111-111111111111',
    });
  });

  it('derives the read view and settings surface', async () => {
    vi.mocked(globalThis.fetch).mockResolvedValue({ ok: false, status: 503, body: null } as unknown as Response);
    const router = TestBed.inject(Router) as unknown as { url: string };
    router.url = '/settings';
    const service = TestBed.inject(ChatStateService);

    await service.send('plain question');

    expect(lastRequestBody()).toEqual({
      message: 'plain question',
      stream: true,
      context: { view: 'settings' },
      mode: 'edit',
    });
  });

  it('persists the composer chat mode through preferences', () => {
    const service = TestBed.inject(ChatStateService);
    service.setChatMode('read');
    expect(mocks.prefs.setChatMode).toHaveBeenCalledWith('read');
    expect(service.chatMode()).toBe('read');
  });
});

describe('ChatStateService message queue', () => {
  let mocks: ReturnType<typeof chatMockServices>;

  beforeEach(() => {
    TestBed.resetTestingModule();
    mocks = chatMockServices();
    TestBed.configureTestingModule({ providers: chatServiceProviders(chatConfigMock(), mocks) });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('queues while a run is active, caps at ten, and sends immediately when idle', () => {
    const service = TestBed.inject(ChatStateService);
    const send = vi.spyOn(service, 'send').mockResolvedValue(undefined);
    service.running.set(true);

    for (let index = 0; index < service.queueLimit; index++) {
      expect(service.queueMessage(`queued ${index}`)).toBe('queued');
    }
    expect(service.queuedMessages()).toHaveLength(service.queueLimit);
    expect(service.queueMessage('overflow')).toBe('full');

    service.removeQueued(0);
    expect(service.queuedMessages()).toHaveLength(service.queueLimit - 1);
    expect(service.queuedMessages()[0]).toBe('queued 1');

    service.queuedMessages.set([]);
    service.running.set(false);
    expect(service.queueMessage('now')).toBe('sent');
    expect(send).toHaveBeenCalledWith('now');
  });
});

describe('ChatStateService tool results and writes', () => {
  let mocks: ReturnType<typeof chatMockServices>;

  beforeEach(() => {
    TestBed.resetTestingModule();
    mocks = chatMockServices();
    TestBed.configureTestingModule({ providers: chatServiceProviders(chatConfigMock(), mocks) });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('attaches results on tool.finished', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(sseResponse([
      { event: 'run.started', data: { type: 'run.started', model: 'fake-model' } },
      { event: 'tool.started', data: { type: 'tool.started', toolName: 'decision-forge.search_adrs', toolSummary: 'query=storage' } },
      {
        event: 'tool.finished',
        data: {
          type: 'tool.finished',
          toolName: 'decision-forge.search_adrs',
          toolOk: true,
          toolSummary: 'search: 2 results',
          results: [{ reference: 'adr://a', title: 'ADR A', snippet: 's', score: '0.9' }],
        },
      },
      { event: 'run.finished', data: { type: 'run.finished' } },
    ]));
    const service = TestBed.inject(ChatStateService);

    await service.send('find storage decisions');

    expect(service.turns().at(-1)?.tools?.[0]).toMatchObject({
      name: 'decision-forge.search_adrs',
      ok: true,
      summary: 'search: 2 results',
      results: [{ reference: 'adr://a', title: 'ADR A', snippet: 's', score: '0.9' }],
    });
  });

  it('keeps text and tool parts in stream order', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(sseResponse([
      { event: 'run.started', data: { type: 'run.started', model: 'fake-model' } },
      { event: 'message.delta', data: { type: 'message.delta', delta: 'before ' } },
      { event: 'tool.started', data: { type: 'tool.started', toolName: 'decision-forge.read_adr', toolSummary: 'reference=one' } },
      { event: 'tool.finished', data: { type: 'tool.finished', toolName: 'decision-forge.read_adr', toolOk: true, toolSummary: 'read "One"' } },
      { event: 'message.delta', data: { type: 'message.delta', delta: 'after' } },
      { event: 'run.finished', data: { type: 'run.finished' } },
    ]));
    const service = TestBed.inject(ChatStateService);

    await service.send('read one ADR');

    const turn = service.turns().at(-1);
    expect(turn?.content).toBe('before after');
    expect(turn?.parts).toMatchObject([
      { kind: 'text', text: 'before ' },
      { kind: 'tool', tool: { name: 'decision-forge.read_adr', ok: true, summary: 'read "One"' } },
      { kind: 'text', text: 'after' },
    ]);
  });

  it('uses the resolved ADR title in the tool chip after tool.finished', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(sseResponse([
      { event: 'run.started', data: { type: 'run.started', model: 'fake-model' } },
      {
        event: 'tool.started',
        data: {
          type: 'tool.started',
          toolName: 'decision-forge.read_adr',
          toolSummary: 'reference=adr://11111111-1111-4111-8111-111111111111/use-sqlite.md',
        },
      },
      {
        event: 'tool.finished',
        data: {
          type: 'tool.finished',
          toolName: 'decision-forge.read_adr',
          toolOk: true,
          toolSummary: 'read "Use SQLite for local storage"',
        },
      },
      { event: 'run.finished', data: { type: 'run.finished' } },
    ]));
    const service = TestBed.inject(ChatStateService);

    await service.send('read the SQLite decision');

    const tool = service.turns().at(-1)?.tools?.[0];
    expect(tool?.summary).toBe('read "Use SQLite for local storage"');
    expect(chatToolObject(tool?.summary)).toBe('Use SQLite for local storage');
  });

  it('locks the editor on a change tool and clears the lock on tool.finished', async () => {
    const encoder = new TextEncoder();
    let controller!: ReadableStreamDefaultController<Uint8Array>;
    const body = new ReadableStream<Uint8Array>({
      start(source) {
        controller = source;
      },
    });
    vi.spyOn(globalThis, 'fetch').mockResolvedValue({ ok: true, body } as unknown as Response);
    const service = TestBed.inject(ChatStateService);

    const sending = service.send('write it');
    controller.enqueue(encoder.encode(
      `event: run.started\ndata: ${JSON.stringify({ type: 'run.started', model: 'fake-model', runId: 'r1' })}\n\n`
      + `event: tool.started\ndata: ${JSON.stringify({ type: 'tool.started', toolName: 'decision-forge.update_adr' })}\n\n`,
    ));
    await vi.waitFor(() => expect(service.agentWriting()).toBe(true));

    controller.enqueue(encoder.encode(
      `event: tool.finished\ndata: ${JSON.stringify({ type: 'tool.finished', toolName: 'decision-forge.update_adr', toolOk: true })}\n\n`
      + `event: run.finished\ndata: ${JSON.stringify({ type: 'run.finished' })}\n\n`,
    ));
    controller.close();
    await sending;

    expect(service.agentWriting()).toBe(false);
  });

  it('records context usage events', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(sseResponse([
      { event: 'run.started', data: { type: 'run.started', model: 'fake-model' } },
      { event: 'context.usage', data: { type: 'context.usage', usedTokens: 12_345, limitTokens: 128_000, estimated: false } },
      { event: 'run.finished', data: { type: 'run.finished' } },
    ]));
    const service = TestBed.inject(ChatStateService);

    await service.send('hello');

    expect(service.contextUsage()).toEqual({ usedTokens: 12_345, limitTokens: 128_000, estimated: false });
  });

  it('refreshes the change journal when a change is applied', async () => {
    const applied = record('c1');
    mocks.changesStore.groups.set([group('g1', [applied])]);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(sseResponse([
      { event: 'run.started', data: { type: 'run.started', model: 'fake-model', runId: 'r1' } },
      {
        event: 'change.applied',
        data: {
          type: 'change.applied',
          runId: 'r1',
          groupId: 'g1',
          summary: 'Update the WAL decision',
          files: [{ id: 'c1', adrUuid: 'c1' }],
          added: 2,
          removed: 1,
          revertibleIds: ['c1'],
        },
      },
      { event: 'run.finished', data: { type: 'run.finished' } },
    ]));
    const service = TestBed.inject(ChatStateService);

    await service.send('change it');
    await vi.waitFor(() => expect(service.pendingChangeCount()).toBe(1));
    expect(mocks.changesStore.load).toHaveBeenCalled();
  });

  it('clears the conversation and reloads the settled change list', async () => {
    client.setConfig({ baseUrl: 'http://localhost' });
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(jsonResponse([]));
    const service = TestBed.inject(ChatStateService);
    service.turns.set([{ role: 'user', content: 'hi', timestamp: '2026-11-21T10:00:00Z' }]);

    await service.clear();

    expect(service.turns()).toEqual([]);
    expect(mocks.changesStore.load).toHaveBeenCalled();
    client.setConfig({ baseUrl: '' });
  });
});

describe('ChatStateService history races', () => {
  let mocks: ReturnType<typeof chatMockServices>;

  beforeEach(() => {
    TestBed.resetTestingModule();
    mocks = chatMockServices();
    TestBed.configureTestingModule({ providers: chatServiceProviders(chatConfigMock(), mocks) });
    client.setConfig({ baseUrl: 'http://localhost' });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    client.setConfig({ baseUrl: '' });
  });

  it('does not overwrite a message sent while history is loading', async () => {
    const history = deferredResponse();
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      if (requestUrl(input).endsWith('/api/ai/chat/history')) {
        return history.promise;
      }
      return sseResponse([
        { event: 'run.finished', data: { type: 'run.finished' } },
      ]);
    });
    const service = TestBed.inject(ChatStateService);

    const loading = service.loadHistory();
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    await service.send('fresh');
    history.resolve(jsonResponse([
      { role: 'user', content: 'old turn', timestamp: '2026-01-01T00:00:00Z' },
    ]));
    await loading;

    expect(service.turns().map(turn => turn.content)).toEqual(['fresh']);
  });

  it('ignores an older history response when a newer load starts', async () => {
    const first = deferredResponse();
    const second = deferredResponse();
    let historyCalls = 0;
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => {
      historyCalls += 1;
      return historyCalls === 1 ? first.promise : second.promise;
    });
    const service = TestBed.inject(ChatStateService);

    const loadingFirst = service.loadHistory();
    await vi.waitFor(() => expect(historyCalls).toBe(1));
    const loadingSecond = service.loadHistory();
    await vi.waitFor(() => expect(historyCalls).toBe(2));
    second.resolve(jsonResponse([
      { role: 'user', content: 'newer', timestamp: '2026-01-02T00:00:00Z' },
    ]));
    await loadingSecond;
    first.resolve(jsonResponse([
      { role: 'user', content: 'older', timestamp: '2026-01-01T00:00:00Z' },
    ]));
    await loadingFirst;

    expect(service.turns().map(turn => turn.content)).toEqual(['newer']);
  });

  it('aborts the active stream and skips cancelled-turn reloads when clearing', async () => {
    let abortSignal: AbortSignal | null | undefined;
    const historyCalls: string[] = [];
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = requestUrl(input);
      if (url.endsWith('/api/ai/chat')) {
        abortSignal = (init as RequestInit | undefined)?.signal;
        const body = new ReadableStream<Uint8Array>({
          start(controller) {
            const fail = (): void => controller.error(Object.assign(new Error('aborted'), { name: 'AbortError' }));
            if (abortSignal?.aborted === true) {
              fail();
              return;
            }
            abortSignal?.addEventListener('abort', fail);
          },
        });
        return { ok: true, body } as unknown as Response;
      }
      historyCalls.push((input as Request).method);
      return jsonResponse({ cleared: true, settledChanges: 0 });
    });
    const service = TestBed.inject(ChatStateService);

    const sending = service.send('slow');
    expect(service.running()).toBe(true);

    await service.clear();

    expect(abortSignal?.aborted).toBe(true);
    expect(historyCalls).toEqual(['DELETE']);
    expect(service.running()).toBe(false);
    expect(service.turns()).toEqual([]);
    expect(service.runNotice()).toBeNull();
    await sending;
    // Clearing must not trigger the cancelled-turn history poll.
    expect(historyCalls).toEqual(['DELETE']);
  });
});

describe('ChatStateService navigation', () => {
  let mocks: ReturnType<typeof chatMockServices>;

  beforeEach(() => {
    TestBed.resetTestingModule();
    mocks = chatMockServices();
    TestBed.configureTestingModule({ providers: chatServiceProviders(chatConfigMock(), mocks) });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('navigates on ui.open when the route can deactivate', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(sseResponse([
      { event: 'ui.open', data: { type: 'ui.open', label: 'Open the changes', url: '/changes' } },
      { event: 'run.finished', data: { type: 'run.finished' } },
    ]));
    const router = TestBed.inject(Router) as unknown as { navigateByUrl: ReturnType<typeof vi.fn> };
    const service = TestBed.inject(ChatStateService);

    await service.send('open changes');

    expect(router.navigateByUrl).toHaveBeenCalledWith('/changes');
    expect(service.navCards()).toEqual([]);
  });

  it('renders a card instead of navigating when the form is dirty', async () => {
    mocks.editorState.hasDirtyForm.set(true);
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(sseResponse([
      { event: 'ui.open', data: { type: 'ui.open', label: 'Open the ADR', url: '/adrs/abc' } },
      { event: 'run.finished', data: { type: 'run.finished' } },
    ]));
    const router = TestBed.inject(Router) as unknown as { navigateByUrl: ReturnType<typeof vi.fn> };
    const service = TestBed.inject(ChatStateService);

    await service.send('open the adr');

    expect(router.navigateByUrl).not.toHaveBeenCalled();
    expect(service.navCards()).toHaveLength(1);
    expect(service.navCards()[0]?.url).toBe('/adrs/abc');
  });

  it('deduplicates identical ui.open requests inside the window', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(sseResponse([
      { event: 'ui.open', data: { type: 'ui.open', url: '/changes' } },
      { event: 'ui.open', data: { type: 'ui.open', url: '/changes' } },
      { event: 'run.finished', data: { type: 'run.finished' } },
    ]));
    const router = TestBed.inject(Router) as unknown as { navigateByUrl: ReturnType<typeof vi.fn> };
    const service = TestBed.inject(ChatStateService);

    await service.send('open changes twice');

    expect(router.navigateByUrl).toHaveBeenCalledTimes(1);
  });

  it('keeps the chat open when ui.open navigates to an ADR', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(sseResponse([
      { event: 'ui.open', data: { type: 'ui.open', url: '/adrs/abc' } },
      { event: 'run.finished', data: { type: 'run.finished' } },
    ]));
    const router = TestBed.inject(Router) as unknown as { navigateByUrl: ReturnType<typeof vi.fn> };
    const service = TestBed.inject(ChatStateService);
    service.open();

    await service.send('open the adr');

    expect(router.navigateByUrl).toHaveBeenCalledWith('/adrs/abc');
    expect(service.drawerOpen()).toBe(true);
  });
});

describe('ChatStateService dirty-target decision', () => {
  let mocks: ReturnType<typeof chatMockServices>;

  beforeEach(() => {
    TestBed.resetTestingModule();
    mocks = chatMockServices();
    TestBed.configureTestingModule({ providers: chatServiceProviders(chatConfigMock(), mocks) });
    client.setConfig({ baseUrl: 'http://localhost' });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    client.setConfig({ baseUrl: '' });
  });

  it('saves the form, then posts the save decision', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(jsonResponse({ accepted: true }));
    const service = TestBed.inject(ChatStateService);
    service.dirtyTarget.set({ runId: 'r1', adrId: 'a1', adrTitle: 'Alpha' });

    await service.resolveDirtyTarget('save');

    const request = vi.mocked(globalThis.fetch).mock.calls[0]?.[0] as Request;
    expect(request.method).toBe('POST');
    expect(request.url.endsWith('/api/ai/chat/decision')).toBe(true);
    expect(await requestBody(request)).toEqual({ runId: 'r1', action: 'save' });

    expect(mocks.editorState.saveForChat).toHaveBeenCalledTimes(1);
    expect(service.dirtyTarget()).toBeNull();
  });

  it('does not post save when the form save fails', async () => {
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockResolvedValue(jsonResponse({}));
    mocks.editorState.saveForChat.mockResolvedValue(false);
    const service = TestBed.inject(ChatStateService);
    service.dirtyTarget.set({ runId: 'r1', adrId: 'a1', adrTitle: 'Alpha' });

    await service.resolveDirtyTarget('save');

    expect(fetchMock).not.toHaveBeenCalled();
    expect(service.runNotice()).toBe('errors.chat.unsavedChanges');
  });

  it('posts decline without saving the form', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(jsonResponse({ accepted: true }));
    const service = TestBed.inject(ChatStateService);
    service.dirtyTarget.set({ runId: 'r1', adrId: 'a1' });

    await service.resolveDirtyTarget('decline');

    const request = vi.mocked(globalThis.fetch).mock.calls[0]?.[0] as Request;
    expect(await requestBody(request)).toEqual({ runId: 'r1', action: 'decline' });

    expect(mocks.editorState.saveForChat).not.toHaveBeenCalled();
  });
});

describe('ChatStateService structured questions', () => {
  let mocks: ReturnType<typeof chatMockServices>;

  beforeEach(() => {
    TestBed.resetTestingModule();
    mocks = chatMockServices();
    TestBed.configureTestingModule({ providers: chatServiceProviders(chatConfigMock(), mocks) });
    client.setConfig({ baseUrl: 'http://localhost' });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    client.setConfig({ baseUrl: '' });
  });

  it('shows the question, posts the answer, and clears the card', async () => {
    const encoder = new TextEncoder();
    let controller!: ReadableStreamDefaultController<Uint8Array>;
    const body = new ReadableStream<Uint8Array>({
      start(streamController) {
        controller = streamController;
      },
    });
    const answerResponse = deferredResponse();
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      if (requestUrl(input).endsWith('/api/ai/chat/answer')) {
        return answerResponse.promise;
      }
      return { ok: true, body } as unknown as Response;
    });

    const service = TestBed.inject(ChatStateService);
    const sending = service.send('interview me');
    controller.enqueue(encoder.encode(
      'event: question.asked\ndata: {"type":"question.asked","runId":"r1","questionId":"q1","question":"Which option?","options":["A","B"],"allowText":true}\n\n',
    ));

    await vi.waitFor(() => expect(service.question()).toEqual({
      runId: 'r1',
      questionId: 'q1',
      question: 'Which option?',
      options: ['A', 'B'],
      allowText: true,
      multiple: false,
    }));

    const answering = service.answerQuestion({ selected: ['A'], text: 'More detail', skipped: false });
    await vi.waitFor(() => {
      expect(fetchMock.mock.calls.some(call => requestUrl(call[0]).endsWith('/api/ai/chat/answer'))).toBe(true);
    });
    const answerCall = fetchMock.mock.calls.find(call => requestUrl(call[0]).endsWith('/api/ai/chat/answer'));
    const request = answerCall?.[0] as Request;
    expect(request.method).toBe('POST');
    expect(await requestBody(request)).toEqual({
      runId: 'r1',
      questionId: 'q1',
      selected: ['A'],
      text: 'More detail',
      skipped: false,
    });
    answerResponse.resolve(jsonResponse({ accepted: true }));
    await answering;

    expect(service.question()).toBeNull();
    controller.close();
    await sending;
  });

  it('keeps the next question when the run asks it before the answer POST resolves', async () => {
    const answerResponse = deferredResponse();
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockReturnValue(answerResponse.promise);
    const service = TestBed.inject(ChatStateService);
    const first = {
      runId: 'r1',
      questionId: 'q1',
      question: 'First?',
      options: ['A'],
      allowText: false,
      multiple: false,
    };
    service.question.set(first);

    const answering = service.answerQuestion({ selected: ['A'], text: '', skipped: false });
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));

    const second = { ...first, questionId: 'q2', question: 'Second?' };
    service.question.set(second);
    answerResponse.resolve(jsonResponse({ accepted: true }));
    await answering;

    expect(service.question()).toEqual(second);
  });

  it('keeps drafts keyed by question id and clears the answered draft', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(jsonResponse({ accepted: true }));
    const service = TestBed.inject(ChatStateService);
    service.setQuestionDraft('q1', { selected: ['A'], text: 'first draft' });
    service.setQuestionDraft('q2', { selected: [], text: 'second draft' });
    expect(service.draftFor('q1')).toEqual({ selected: ['A'], text: 'first draft' });
    expect(service.draftFor('q2')).toEqual({ selected: [], text: 'second draft' });

    service.question.set({
      runId: 'r1',
      questionId: 'q1',
      question: 'First?',
      options: ['A'],
      allowText: true,
      multiple: false,
    });
    await service.answerQuestion({ selected: ['A'], text: 'first draft', skipped: false });

    expect(service.draftFor('q1')).toBeUndefined();
    expect(service.draftFor('q2')).toEqual({ selected: [], text: 'second draft' });
  });

  it('ignores a late answer failure after the next question arrived', async () => {
    const answerResponse = deferredResponse();
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockReturnValue(answerResponse.promise);
    const service = TestBed.inject(ChatStateService);
    const first = {
      runId: 'r1',
      questionId: 'q1',
      question: 'First?',
      options: ['A'],
      allowText: false,
      multiple: false,
    };
    service.question.set(first);

    const answering = service.answerQuestion({ selected: ['A'], text: '', skipped: false });
    expect(service.isAnswering('q1')).toBe(true);
    expect(service.isAnswering('q2')).toBe(false);
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));

    const second = { ...first, questionId: 'q2', question: 'Second?' };
    service.question.set(second);
    answerResponse.resolve(jsonResponse({ error: 'gone' }, 404));
    await answering;

    expect(service.question()).toEqual(second);
    expect(service.runNotice()).toBeNull();
    expect(service.isAnswering('q1')).toBe(false);
  });

  it('keeps the card visible when the answer cannot be delivered', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(jsonResponse({ error: 'gone' }, 404));
    const service = TestBed.inject(ChatStateService);
    service.question.set({
      runId: 'r1',
      questionId: 'q1',
      question: 'Which option?',
      options: ['A'],
      allowText: false,
      multiple: false,
    });

    await service.answerQuestion({ selected: ['A'], text: '', skipped: false });

    expect(service.question()).not.toBeNull();
    expect(service.runNotice()).toBe('errors.chat.answerFailed');
  });
});

describe('ChatStateService chat model', () => {
  let config: ReturnType<typeof chatConfigMock>;
  let mocks: ReturnType<typeof chatMockServices>;

  beforeEach(() => {
    config = chatConfigMock('openai/gpt-6-luna');
    mocks = chatMockServices();
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({ providers: chatServiceProviders(config, mocks) });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('exposes the configured model and falls back while loading', () => {
    const service = TestBed.inject(ChatStateService);
    expect(service.chatModel()).toBe('openai/gpt-6-luna');
    config.resource.value.set(undefined);
    expect(service.chatModel()).toBe('');
  });

  it('persists a changed model with the current ETag', async () => {
    const service = TestBed.inject(ChatStateService);
    await expect(service.setChatModel('  openai/gpt-6-sol  ')).resolves.toBe(true);
    expect(config.updateConfig).toHaveBeenCalledTimes(1);
    expect(config.resource.reload).toHaveBeenCalled();
  });

  it('reports a stale-ETag conflict', async () => {
    config.updateConfig.mockRejectedValue(new PreconditionFailedError());
    const service = TestBed.inject(ChatStateService);
    await expect(service.setChatModel('openai/gpt-6-sol')).resolves.toBe(false);
    expect(service.modelNotice()).toBe('errors.chat.modelConflict');
  });

  it('loads the catalog once', async () => {
    config.listAiModels.mockResolvedValue([
      { id: 'openai/gpt-6-luna', name: 'GPT-6 Luna', contextLength: 1000, promptPricePerToken: '0', completionPricePerToken: '0' },
    ]);
    const service = TestBed.inject(ChatStateService);
    await service.loadModelOptions();
    await service.loadModelOptions();
    expect(config.listAiModels).toHaveBeenCalledTimes(1);
  });
});

describe('ChatStateService cancellation', () => {
  let mocks: ReturnType<typeof chatMockServices>;

  beforeEach(() => {
    TestBed.resetTestingModule();
    mocks = chatMockServices();
    TestBed.configureTestingModule({ providers: chatServiceProviders(chatConfigMock(), mocks) });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    client.setConfig({ baseUrl: '' });
  });

  it('polls history until the cancelled turn lands', async () => {
    const userTurn = { role: 'user', content: 'slow', timestamp: '2026-01-01T00:00:00Z' };
    const cancelledTurn = { role: 'assistant', content: 'partial', timestamp: '2026-01-01T00:00:01Z', cancelled: true };
    let historyReads = 0;

    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input, init) => {
      const url = String(input);
      if (url.endsWith('/api/ai/chat')) {
        const abortSignal = (init as RequestInit | undefined)?.signal;
        const body = new ReadableStream<Uint8Array>({
          start(controller) {
            const fail = (): void => controller.error(Object.assign(new Error('aborted'), { name: 'AbortError' }));
            if (abortSignal?.aborted === true) {
              fail();
              return;
            }
            abortSignal?.addEventListener('abort', fail);
          },
        });
        return { ok: true, body } as unknown as Response;
      }
      historyReads++;
      const turns = historyReads === 1 ? [userTurn] : [userTurn, cancelledTurn];
      return jsonResponse(turns);
    });

    client.setConfig({ baseUrl: 'http://localhost' });
    const service = TestBed.inject(ChatStateService);
    const sending = service.send('slow');
    service.cancel();
    await sending;

    await vi.waitFor(() => expect(service.turns().at(-1)?.cancelled).toBe(true));
    expect(historyReads).toBeGreaterThanOrEqual(2);
  });
});

/** Minimal fetch Response the generated client can parse. */
function jsonResponse(body: unknown, status = 200): Response {
  const text = JSON.stringify(body);
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: {
      get: (name: string): string | null => {
        const key = name.toLowerCase();
        if (key === 'content-type') return 'application/json';
        if (key === 'content-length') return String(text.length);
        return null;
      },
    },
    text: async () => text,
    json: async () => body,
  } as unknown as Response;
}

/** Type-only sanity check that the SSE payload interface stays aligned. */
const _eventShape: ChatStreamEvent = { type: 'change.applied', groupId: 'g1', files: [] };
void _eventShape;
