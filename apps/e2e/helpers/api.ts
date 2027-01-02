import { loadState } from './runtime';

export type AdrStatus = 'proposed' | 'accepted' | 'deprecated' | 'superseded' | 'rejected';

export interface AdrRoleMember {
  name: string;
  email: string;
  stance?: string;
}

export interface AdrBody {
  id: string;
  title: string;
  status: AdrStatus;
  supersededBy?: string;
  date: string;
  'decision-makers': AdrRoleMember[] | null;
  consulted?: AdrRoleMember[] | null;
  informed?: AdrRoleMember[] | null;
  notes?: string;
  labels?: string[];
  body: string;
}

export interface AdrListItem {
  id: string;
  title: string;
  status: AdrStatus;
  date: string;
  labels?: string[];
  ambiguous?: boolean;
}

export interface AdrListBody {
  items: AdrListItem[];
  diagnostics: { path: string; kind: string; message: string }[];
  generation: number;
}

export interface Finding {
  line: number;
  severity: 'error' | 'warning';
  code: string;
  field: string;
  target: string;
  message: string;
}

export interface AdrTemplateBody {
  name: string;
  path: string;
  content: string;
}

export interface ConfigTemplateRef {
  name: string;
  path: string;
}

export interface AiProviderDefaults {
  chatModel: string;
  summaryModel: string;
  searchModel: string;
  embeddingModel: string;
}

export interface AiProviderDescriptor {
  id: string;
  labelKey?: string;
  keyURL?: string;
  selectable: boolean;
  keyless?: boolean;
  hasCatalog?: boolean;
  defaultBaseUrl?: string;
  requiresBaseUrl?: boolean;
}

export interface WebSearchProviderDescriptor {
  id: string;
  labelKey?: string;
  keyURL?: string;
  requiresKey: boolean;
}

export interface ConfigBody {
  version: number;
  projectId: string;
  adrDir: string;
  labels: string[] | null;
  aiProvider: '' | 'openrouter' | 'opencode' | 'ollama' | 'openai-compatible' | 'fake';
  aiOpencodePlan: 'go' | 'payg';
  aiBaseUrl?: string;
  aiKeyScope: 'global' | 'project';
  aiProviderDefaults?: Record<string, AiProviderDefaults>;
  aiProviderDescriptors?: AiProviderDescriptor[] | null;
  aiEnabled: boolean;
  aiEmbeddingModel: string;
  aiChatModel: string;
  aiSummaryModel: string;
  aiSearchModel: string;
  aiSearchPrompt: string;
  aiSearchAnswerPrompt: string;
  aiChatSystemPrompt: string;
  aiCostCapUsd: number;
  aiRunTimeoutSeconds: number;
  aiWebSearchProvider: 'wikipedia' | 'tavily';
  aiAutoKeepOldestChanges?: boolean;
  pendingChangeLimit?: number;
  promptDefaults?: { chatSystem: string; searchRerank: string; searchAnswer: string };
  promptLimits?: { chatSystem: number; compaction: number; searchRerank: number; searchAnswer: number };
  attachments: { maxFileBytes: number };
  serverPrompts: { id: string; content: string }[];
  supportedAiProviders: string[] | null;
  templates: ConfigTemplateRef[] | null;
  webSearchProviders: string[] | null;
  webSearchProviderDescriptors?: WebSearchProviderDescriptor[] | null;
}

export type ConfigUpdate = Pick<ConfigBody,
  | 'adrDir'
  | 'aiProvider'
  | 'aiOpencodePlan'
  | 'aiBaseUrl'
  | 'aiKeyScope'
  | 'aiEnabled'
  | 'sidecarAutoUpdate'
  | 'watcherEnabled'
  | 'aiEmbeddingModel'
  | 'aiChatModel'
  | 'aiSummaryModel'
  | 'aiSearchModel'
  | 'aiSearchPrompt'
  | 'aiSearchAnswerPrompt'
  | 'aiChatSystemPrompt'
  | 'aiCostCapUsd'
  | 'aiRunTimeoutSeconds'
  | 'aiWebSearchProvider'
  | 'aiAutoKeepOldestChanges'
  | 'templates'> & {
    /** Omitted keeps the current taxonomy. */
    labels?: string[];
    /** `changed` validates only changed model roles; empty/all checks every role. */
    modelValidation?: 'all' | 'changed';
  };

export interface AiKeyStatus {
  provider: string;
  scope: 'global' | 'project';
  configured: boolean;
}

export interface WebSearchKeyStatus {
  provider: string;
  configured: boolean;
}

export interface AiModel {
  id: string;
  name: string;
  description?: string;
  contextLength: number;
  promptPricePerToken: string;
  completionPricePerToken: string;
  available: boolean;
  unavailableReason?: string;
}

export interface AiTestResult {
  ok: boolean;
  provider: string;
  plan?: string;
  model?: string;
  latencyMs: number;
  code?: string;
  message?: string;
}

export interface AboutBody {
  name: string;
  version: string;
  license: string;
  source: string;
  notices: string;
}

export interface ApiResponse<T> {
  status: number;
  etag: string;
  body: T;
  text: string;
}

/** Low-level request against the E2E server; never throws on HTTP errors. */
export async function apiFetch<T>(pathAndQuery: string, init: RequestInit = {}): Promise<ApiResponse<T>> {
  const state = loadState();
  const headers = new Headers(init.headers);
  if (state.sessionCookie) {
    headers.set('Cookie', state.sessionCookie);
  }
  const response = await fetch(state.baseUrl + pathAndQuery, { ...init, headers });
  const text = await response.text();
  let body: T;
  try {
    body = (text === '' ? undefined : (JSON.parse(text) as T)) as T;
  } catch {
    body = undefined as T;
  }
  return { status: response.status, etag: response.headers.get('etag') ?? '', body, text };
}

function withJson(init: RequestInit, method: string, payload: unknown, etag?: string): RequestInit {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' };
  if (etag !== undefined) {
    headers['If-Match'] = etag;
  }
  return { ...init, method, headers, body: JSON.stringify(payload) };
}

export async function getAbout(): Promise<ApiResponse<AboutBody>> {
  return apiFetch<AboutBody>('/api/about');
}

export async function listAdrs(): Promise<ApiResponse<AdrListBody>> {
  return apiFetch<AdrListBody>('/api/adrs');
}

export async function getAdr(uuid: string): Promise<ApiResponse<AdrBody>> {
  return apiFetch<AdrBody>(`/api/adrs/${uuid}`);
}

export async function createAdr(body: AdrBody): Promise<ApiResponse<AdrBody>> {
  return apiFetch<AdrBody>('/api/adrs', withJson({}, 'POST', body));
}

export async function updateAdr(uuid: string, body: AdrBody, etag: string): Promise<ApiResponse<AdrBody>> {
  return apiFetch<AdrBody>(`/api/adrs/${uuid}`, withJson({}, 'PUT', body, etag));
}

export async function deleteAdr(uuid: string, etag: string): Promise<ApiResponse<{ deleted: boolean }>> {
  return apiFetch<{ deleted: boolean }>(`/api/adrs/${uuid}`, withJson({}, 'DELETE', undefined, etag));
}

export interface E2eAttachment {
  filename: string;
  path: string;
  size: number;
  contentType: string;
  hash: string;
  inline: boolean;
  ref: string;
}

export async function uploadAttachment(
  adrUuid: string,
  filename: string,
  bytes: Uint8Array,
  contentType = 'image/png',
): Promise<ApiResponse<E2eAttachment>> {
  const form = new FormData();
  form.append('file', new Blob([bytes], { type: contentType }), filename);
  return apiFetch<E2eAttachment>(`/api/adrs/${adrUuid}/attachments`, { method: 'POST', body: form });
}

export async function listAttachments(adrUuid: string): Promise<ApiResponse<E2eAttachment[]>> {
  return apiFetch<E2eAttachment[]>(`/api/adrs/${adrUuid}/attachments`);
}

export async function getAttachmentRaw(adrUuid: string, filename: string, ifNoneMatch?: string): Promise<Response> {
  const state = loadState();
  const headers = new Headers();
  if (state.sessionCookie) {
    headers.set('Cookie', state.sessionCookie);
  }
  if (ifNoneMatch !== undefined) {
    headers.set('If-None-Match', ifNoneMatch);
  }
  return fetch(`${state.baseUrl}/api/adrs/${adrUuid}/attachments/${encodeURIComponent(filename)}`, { headers });
}

export async function deleteAttachmentRaw(adrUuid: string, filename: string): Promise<Response> {
  const state = loadState();
  const headers = new Headers();
  if (state.sessionCookie) {
    headers.set('Cookie', state.sessionCookie);
  }
  return fetch(`${state.baseUrl}/api/adrs/${adrUuid}/attachments/${encodeURIComponent(filename)}`, {
    method: 'DELETE',
    headers,
  });
}

export async function replaceAttachment(
  adrUuid: string,
  filename: string,
  bytes: Uint8Array,
  contentType = 'application/octet-stream',
): Promise<ApiResponse<E2eAttachment>> {
  const form = new FormData();
  form.append('file', new Blob([bytes], { type: contentType }), filename);
  return apiFetch<E2eAttachment>(`/api/adrs/${adrUuid}/attachments/${encodeURIComponent(filename)}`, {
    method: 'PUT',
    body: form,
  });
}

export async function renameAttachmentRaw(adrUuid: string, filename: string): Promise<Response> {
  const state = loadState();
  const headers = new Headers();
  if (state.sessionCookie) {
    headers.set('Cookie', state.sessionCookie);
  }
  headers.set('Content-Type', 'application/json');
  return fetch(`${state.baseUrl}/api/adrs/${adrUuid}/attachments/${encodeURIComponent(filename)}`, {
    method: 'PATCH',
    headers,
    body: JSON.stringify({ name: 'renamed.png' }),
  });
}

export async function validateAdr(body: AdrBody): Promise<ApiResponse<Finding[]>> {
  return apiFetch<Finding[]>('/api/adrs/validate', withJson({}, 'POST', body));
}

export async function getTemplate(name?: string): Promise<ApiResponse<AdrTemplateBody>> {
  const query = name === undefined ? '' : `?name=${encodeURIComponent(name)}`;
  return apiFetch<AdrTemplateBody>(`/api/adr-template${query}`);
}

export async function updateTemplate(content: string, etag: string, name?: string): Promise<ApiResponse<AdrTemplateBody>> {
  const query = name === undefined ? '' : `?name=${encodeURIComponent(name)}`;
  return apiFetch<AdrTemplateBody>(`/api/adr-template${query}`, withJson({}, 'PUT', { content }, etag));
}

export async function resetTemplate(name?: string): Promise<ApiResponse<AdrTemplateBody>> {
  const query = name === undefined ? '' : `?name=${encodeURIComponent(name)}`;
  return apiFetch<AdrTemplateBody>(`/api/adr-template/reset${query}`, { method: 'POST', headers: { 'X-Requested-With': 'dfcli' } });
}

export async function getConfig(): Promise<ApiResponse<ConfigBody>> {
  return apiFetch<ConfigBody>('/api/config');
}

export async function updateConfig(
  body: Partial<ConfigUpdate> & Pick<ConfigUpdate, 'adrDir'>,
  etag: string,
): Promise<ApiResponse<ConfigBody>> {
  return apiFetch<ConfigBody>('/api/config', withJson({}, 'PUT', {
    adrDir: body.adrDir,
    labels: body.labels,
    aiProvider: body.aiProvider ?? 'openrouter',
    aiOpencodePlan: body.aiOpencodePlan ?? 'go',
    aiBaseUrl: body.aiBaseUrl ?? '',
    aiKeyScope: body.aiKeyScope ?? 'global',
    templates: body.templates ?? [],
    aiEnabled: body.aiEnabled ?? false,
    sidecarAutoUpdate: body.sidecarAutoUpdate,
    watcherEnabled: body.watcherEnabled,
    aiEmbeddingModel: body.aiEmbeddingModel ?? 'openai/text-embedding-3-small',
    aiChatModel: body.aiChatModel ?? 'openai/gpt-6-luna',
    aiSummaryModel: body.aiSummaryModel ?? 'openai/gpt-6-luna',
    aiSearchModel: body.aiSearchModel ?? body.aiChatModel ?? 'openai/gpt-6-luna',
    aiSearchPrompt: body.aiSearchPrompt ?? 'Order these ADR search candidates by relevance.',
    aiSearchAnswerPrompt: body.aiSearchAnswerPrompt ?? 'Answer the question from the supplied ADR candidates.',
    aiChatSystemPrompt: body.aiChatSystemPrompt ?? 'You are a decision-record assistant.',
    aiCostCapUsd: body.aiCostCapUsd ?? 0.5,
    aiRunTimeoutSeconds: body.aiRunTimeoutSeconds ?? 1800,
    aiWebSearchProvider: body.aiWebSearchProvider ?? 'wikipedia',
    aiAutoKeepOldestChanges: body.aiAutoKeepOldestChanges ?? true,
    modelValidation: body.modelValidation,
  }, etag));
}

export async function getAiKeyStatus(
  provider?: string,
  scope?: 'global' | 'project',
): Promise<ApiResponse<AiKeyStatus>> {
  const params = new URLSearchParams();
  if (provider) params.set('provider', provider);
  if (scope) params.set('scope', scope);
  const search = params.toString();
  return apiFetch<AiKeyStatus>(`/api/config/ai-key${search ? `?${search}` : ''}`);
}

export async function setAiKey(
  apiKey: string,
  provider?: string,
  scope?: 'global' | 'project',
): Promise<ApiResponse<AiKeyStatus>> {
  return apiFetch<AiKeyStatus>('/api/config/ai-key', withJson({}, 'PUT', {
    apiKey,
    ...(provider ? { provider } : {}),
    ...(scope ? { scope } : {}),
  }));
}

export async function deleteAiKey(
  provider?: string,
  scope?: 'global' | 'project',
): Promise<ApiResponse<AiKeyStatus>> {
  const params = new URLSearchParams();
  if (provider) params.set('provider', provider);
  if (scope) params.set('scope', scope);
  const search = params.toString();
  return apiFetch<AiKeyStatus>(`/api/config/ai-key${search ? `?${search}` : ''}`, { method: 'DELETE' });
}

export async function getWebSearchKeyStatus(): Promise<ApiResponse<WebSearchKeyStatus>> {
  return apiFetch<WebSearchKeyStatus>('/api/config/web-search-key');
}

export async function setWebSearchKey(apiKey: string): Promise<ApiResponse<WebSearchKeyStatus>> {
  return apiFetch<WebSearchKeyStatus>('/api/config/web-search-key', withJson({}, 'PUT', { apiKey }));
}

export async function deleteWebSearchKey(): Promise<ApiResponse<WebSearchKeyStatus>> {
  return apiFetch<WebSearchKeyStatus>('/api/config/web-search-key', { method: 'DELETE' });
}

export async function listAiModels(
  role: 'chat' | 'embedding',
  options?: { provider?: string; plan?: string },
): Promise<ApiResponse<AiModel[]>> {
  const params = new URLSearchParams({ role });
  if (options?.provider) params.set('provider', options.provider);
  if (options?.plan) params.set('plan', options.plan);
  return apiFetch<AiModel[]>(`/api/ai/models?${params.toString()}`);
}

export async function testAiProvider(mode: 'credentials' | 'completion'): Promise<ApiResponse<AiTestResult>> {
  return apiFetch<AiTestResult>('/api/ai/test', withJson({}, 'POST', { mode }));
}

/* ------------------------------------------------------------------ */
/* UI preferences (project-local YAML via /api/ui-state, D21)          */
/* ------------------------------------------------------------------ */

export type ThemePreference = 'system' | 'light' | 'dark';
export type LanguagePreference = 'auto' | 'en' | 'de';
export type EditorModePreference = 'markdown' | 'wysiwyg';
export type EditorTabPreference = 'write' | 'preview';
export type ChatModePreference = 'read' | 'edit';
export type ReviewModePreference = 'blocks' | 'file';

export interface UiStateBody {
  theme: ThemePreference;
  language: LanguagePreference;
  editorMode: EditorModePreference;
  editorTab: EditorTabPreference;
  chatMode: ChatModePreference;
  reviewMode: ReviewModePreference;
  adrPreviewCollapsed: boolean;
  searchAnswerCollapsed: boolean;
  adrTocCollapsed: boolean;
  [key: string]: unknown;
}

export async function getUiState(): Promise<ApiResponse<UiStateBody>> {
  return apiFetch<UiStateBody>('/api/ui-state');
}

export async function patchUiState(patch: Partial<UiStateBody>): Promise<ApiResponse<UiStateBody>> {
  return apiFetch<UiStateBody>('/api/ui-state', withJson({}, 'PATCH', patch));
}

/* ------------------------------------------------------------------ */
/* Chat events and the change journal (immediate writes, P1-P7)        */
/* ------------------------------------------------------------------ */

export interface ChatResultItem {
  reference: string;
  title: string;
  snippet?: string;
  score?: string;
}

export interface ChatTool {
  name: string;
  ok: boolean;
  summary: string;
  error?: string;
  detail?: string;
  results: ChatResultItem[] | null;
}

export interface ChatError {
  code: string;
  message: string;
}

export interface ChatTurn {
  role: 'user' | 'assistant' | 'summary';
  content: string;
  timestamp: string;
  model?: string;
  cancelled?: boolean;
  tools?: ChatTool[] | null;
  error?: ChatError;
}

export type ChangeState = 'pending' | 'kept' | 'reverted' | 'stale' | 'blocked';

export interface ChangeBlockBody {
  id: string;
  path: string;
  oldStartLine: number;
  oldLineCount: number;
  newStartLine: number;
  newLineCount: number;
  oldText: string;
  newText: string;
  state: ChangeState;
}

export interface ChangeRecordBody {
  id: string;
  groupId: string;
  chainId?: string;
  runId?: string;
  turnId?: string;
  timestamp?: string;
  path: string;
  target: 'adr' | 'template';
  operation: 'create' | 'update' | 'delete';
  adrUuid?: string;
  templateName?: string;
  added: number;
  removed: number;
  state: ChangeState;
  revertible?: boolean;
  blocked?: boolean;
  stale?: boolean;
  blockCount?: number;
  staleReason?: string;
  blockedBy?: string[];
  blockedReason?: string;
  restoreWarning?: string;
}

export interface ChangeGroupBody {
  id: string;
  summary: string;
  runId?: string;
  turnId?: string;
  timestamp?: string;
  added?: number;
  removed?: number;
  records: ChangeRecordBody[];
}

export interface ChangeListBody {
  revision: number;
  groups: ChangeGroupBody[];
}

export interface ChangeDetailBody extends ChangeRecordBody {
  blocks: ChangeBlockBody[];
  reverseDiff: string;
  oldContent: string;
  newContent: string;
}

export interface RestoreChangeRequest {
  confirm: boolean;
  discardKept?: boolean;
}

export interface ChatChangeFile {
  id: string;
  path: string;
  target: 'adr' | 'template';
  operation: 'create' | 'update' | 'delete';
  adrUuid?: string;
  templateName?: string;
  added: number;
  removed: number;
  state: ChangeState;
}

export interface ChatChangeApplied {
  groupId: string;
  summary: string;
  files: ChatChangeFile[];
  added: number;
  removed: number;
  revertibleIds?: string[];
}

export interface ChatUiOpen {
  target: string;
  label: string;
  url: string;
}

export interface ChatDirtyTarget {
  runId: string;
  adrId: string;
  title?: string;
}

/**
 * One chat event of the JSON fallback response: a bare array of the same
 * events the SSE stream would emit; the persisted outcome is identical.
 */
export interface ChatEvent {
  type: string;
  model?: string;
  delta?: string;
  toolName?: string;
  toolOk?: boolean;
  toolSummary?: string;
  toolError?: string;
  results?: ChatResultItem[];
  // Flat payload fields (the server emits these at the top level).
  groupId?: string;
  summary?: string;
  files?: ChatChangeFile[];
  added?: number;
  removed?: number;
  revertibleIds?: string[];
  staleIds?: string[];
  target?: string;
  label?: string;
  url?: string;
  runId?: string;
  adrId?: string;
  title?: string;
  questionId?: string;
  question?: string;
  options?: string[];
  allowText?: boolean;
  multiple?: boolean;
  // Nested aliases retained for existing test assertions.
  change?: ChatChangeApplied;
  uiOpen?: ChatUiOpen;
  dirtyTarget?: ChatDirtyTarget;
  usage?: { promptTokens: number; completionTokens: number; totalTokens: number };
  costUsd?: number;
  error?: ChatError;
}

/** Populates the nested aliases from the flat server payload. */
function normalizeChatEvent(event: ChatEvent): ChatEvent {
  if (!event.change && event.groupId) {
    event.change = {
      groupId: event.groupId,
      summary: event.summary ?? '',
      files: event.files ?? [],
      added: event.added ?? 0,
      removed: event.removed ?? 0,
      revertibleIds: event.revertibleIds,
    };
  }
  if (!event.uiOpen && event.target && event.url) {
    event.uiOpen = { target: event.target, label: event.label ?? '', url: event.url };
  }
  if (!event.dirtyTarget && event.runId && event.adrId) {
    event.dirtyTarget = { runId: event.runId, adrId: event.adrId, title: event.title ?? event.label };
  }
  return event;
}

export interface ChatRunContext {
  adrId?: string;
  view?: string;
  mode?: ChatModePreference;
  dirtyAdrId?: string;
}

/** Sends one chat turn and collects the JSON fallback response. */
export async function postChatTurn(
  message: string,
  context?: ChatRunContext,
): Promise<ApiResponse<ChatEvent[]>> {
  const response = await apiFetch<ChatEvent[]>('/api/ai/chat', withJson({}, 'POST', { message, stream: false, context }));
  if (Array.isArray(response.body)) {
    response.body = response.body.map(normalizeChatEvent);
  }
  return response;
}

/**
 * Sends one streaming chat turn and forwards each parsed SSE event to the
 * callback before the stream finishes. Used for flows where the client must
 * answer an event while the run is paused (the dirty-target decision).
 */
export async function postChatStream(
  message: string,
  onEvent: (event: ChatEvent) => void | Promise<void>,
  context?: ChatRunContext,
): Promise<ChatEvent[]> {
  const state = loadState();
  const headers: Record<string, string> = { 'Content-Type': 'application/json' };
  if (state.sessionCookie) {
    headers.Cookie = state.sessionCookie;
  }
  const response = await fetch(`${state.baseUrl}/api/ai/chat`, {
    method: 'POST',
    headers,
    body: JSON.stringify({ message, stream: true, context }),
  });
  if (!response.ok || response.body === null) {
    throw new Error(`chat stream failed with status ${String(response.status)}: ${await response.text()}`);
  }
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  const events: ChatEvent[] = [];
  let buffer = '';
  const dispatch = async (frame: string): Promise<void> => {
    for (const line of frame.split('\n')) {
      if (!line.startsWith('data:')) {
        continue;
      }
      const payload = line.slice('data:'.length).trim();
      if (payload === '') {
        continue;
      }
      const event = normalizeChatEvent(JSON.parse(payload) as ChatEvent);
      events.push(event);
      await onEvent(event);
    }
  };
  while (true) {
    const chunk = await reader.read();
    if (chunk.done) {
      break;
    }
    buffer += decoder.decode(chunk.value, { stream: true });
    let boundary = buffer.indexOf('\n\n');
    while (boundary >= 0) {
      const frame = buffer.slice(0, boundary);
      buffer = buffer.slice(boundary + 2);
      await dispatch(frame);
      boundary = buffer.indexOf('\n\n');
    }
  }
  if (buffer.trim() !== '') {
    await dispatch(buffer);
  }
  return events;
}

export async function postChatDecision(runId: string, action: 'save' | 'decline'): Promise<ApiResponse<{ accepted: boolean }>> {
  return apiFetch<{ accepted: boolean }>('/api/ai/chat/decision', withJson({}, 'POST', { runId, action }));
}

export interface ChatAnswerRequest {
  runId: string;
  questionId: string;
  selected?: string[];
  text?: string;
  skipped?: boolean;
}

export async function postChatAnswer(answer: ChatAnswerRequest): Promise<ApiResponse<{ accepted: boolean }>> {
  return apiFetch<{ accepted: boolean }>('/api/ai/chat/answer', withJson({}, 'POST', answer));
}

export async function getChatHistory(): Promise<ApiResponse<ChatTurn[]>> {
  return apiFetch<ChatTurn[]>('/api/ai/chat/history');
}

export interface ClearChatBody {
  cleared: boolean;
  /** Number of pending changes settled as kept by the clear (D10). */
  settledChanges?: number;
}

export async function clearChatHistory(): Promise<ApiResponse<ClearChatBody>> {
  let response = await apiFetch<ClearChatBody>('/api/ai/chat/history', { method: 'DELETE' });
  for (let attempt = 0; attempt < 40 && response.status === 409; attempt++) {
    await new Promise(resolve => setTimeout(resolve, 250));
    response = await apiFetch<ClearChatBody>('/api/ai/chat/history', { method: 'DELETE' });
  }
  return response;
}

/* ------------------------------------------------------------------ */
/* Applied changes (grouped by the tool call that wrote them)          */
/* ------------------------------------------------------------------ */

export async function listChanges(): Promise<ApiResponse<ChangeListBody>> {
  return apiFetch<ChangeListBody>('/api/ai/changes');
}

export async function getChange(changeId: string): Promise<ApiResponse<ChangeDetailBody>> {
  return apiFetch<ChangeDetailBody>(`/api/ai/changes/${changeId}`);
}

export interface ChangeFileBody {
  path: string;
  target: 'adr' | 'template';
  operation: 'create' | 'update' | 'delete';
  templateName?: string;
  adrUuid?: string;
  diff: string;
  added: number;
  removed: number;
}

export async function getChangeDiff(changeId: string): Promise<ApiResponse<ChangeFileBody[]>> {
  return apiFetch<ChangeFileBody[]>(`/api/ai/changes/${changeId}/diff`);
}

export interface ChangeActionResultBody {
  recordIds: string[];
  kept?: string[];
  reverted?: string[];
  failed?: string[];
}

function changeAction<T>(path: string, payload: unknown = {}): Promise<ApiResponse<T>> {
  return apiFetch<T>(path, withJson({}, 'POST', payload));
}

export async function keepChange(changeId: string): Promise<ApiResponse<ChangeActionResultBody>> {
  return changeAction<ChangeActionResultBody>(`/api/ai/changes/${changeId}/keep`);
}

export async function revertChange(changeId: string): Promise<ApiResponse<ChangeActionResultBody>> {
  return changeAction<ChangeActionResultBody>(`/api/ai/changes/${changeId}/revert`);
}

export async function keepBlock(changeId: string, blockId: string): Promise<ApiResponse<ChangeActionResultBody>> {
  return changeAction<ChangeActionResultBody>(`/api/ai/changes/${changeId}/blocks/${blockId}/keep`);
}

export async function revertBlock(changeId: string, blockId: string): Promise<ApiResponse<ChangeActionResultBody>> {
  return changeAction<ChangeActionResultBody>(`/api/ai/changes/${changeId}/blocks/${blockId}/revert`);
}

export async function keepGroup(groupId: string): Promise<ApiResponse<ChangeActionResultBody>> {
  return changeAction<ChangeActionResultBody>(`/api/ai/changes/groups/${groupId}/keep`);
}

export async function revertGroup(groupId: string): Promise<ApiResponse<ChangeActionResultBody>> {
  return changeAction<ChangeActionResultBody>(`/api/ai/changes/groups/${groupId}/revert`);
}

export async function keepAllChanges(): Promise<ApiResponse<ChangeActionResultBody>> {
  return changeAction<ChangeActionResultBody>('/api/ai/changes/keep-all');
}

export async function revertAllChanges(): Promise<ApiResponse<ChangeActionResultBody>> {
  return changeAction<ChangeActionResultBody>('/api/ai/changes/revert-all');
}

export async function restoreChange(
  changeId: string,
  request: RestoreChangeRequest,
): Promise<ApiResponse<ChangeActionResultBody>> {
  return changeAction<ChangeActionResultBody>(`/api/ai/changes/${changeId}/restore`, request);
}

/* ------------------------------------------------------------------ */
/* Semantic search (D6/D14)                                             */
/* ------------------------------------------------------------------ */

export type MatchRating = 'high' | 'medium' | 'low';

export interface SearchHitBody {
  id: string;
  reference?: string;
  title: string;
  status: AdrStatus;
  date: string;
  rating?: MatchRating;
  fit?: MatchRating;
}

export interface SearchResultBody {
  answer?: string;
  hits: SearchHitBody[];
  eligibleCount: number;
  statusCounts: Record<string, number>;
  mode?: string;
  notice?: string;
  unavailable?: boolean;
}

export async function searchAdrs(query: string, statuses: AdrStatus[] = []): Promise<ApiResponse<SearchResultBody>> {
  const params = new URLSearchParams({ q: query });
  for (const status of statuses) {
    params.append('status', status);
  }
  return apiFetch<SearchResultBody>(`/api/ai/search?${params.toString()}`);
}

export async function getLint(): Promise<ApiResponse<unknown>> {
  return apiFetch<unknown>('/api/adr/lint');
}

export async function fixLint(): Promise<ApiResponse<unknown>> {
  return apiFetch<unknown>('/api/adr/lint/fix', { method: 'POST' });
}

/** Builds a valid ADR payload with sensible defaults for API specs. */
export function adrPayload(overrides: Partial<AdrBody> = {}): AdrBody {
  return {
    id: crypto.randomUUID(),
    title: 'E2E api adr',
    status: 'proposed',
    date: '2026-01-15',
    'decision-makers': [{ name: 'E2E Api', email: 'api@example.com' }],
    notes: '',
    // The API body field excludes the H1 line: the title is a separate field.
    body: 'Created by the API spec.',
    ...overrides,
  };
}
