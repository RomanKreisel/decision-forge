import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { MatDialog } from '@angular/material/dialog';
import { Router } from '@angular/router';
import { chatAnswer, chatDecision, clearChatHistory, getChatHistory } from '../../core/api/generated';
import type { ChatTurnBody, ChatTurnPartBody } from '../../core/api/generated';
import { ApiTransportService } from '../../core/api-transport.service';
import { apiErrorDetail } from '../../core/api/transport';
import { SseParser, decodeChatFrame, type SseFrame } from '../../shared/sse/sse-parser';
import { isNetworkLevelError } from '../../core/network-status.service';
import { ConfigService } from '../../core/config.service';
import { DataRefreshService } from '../../core/data-refresh.service';
import { PreconditionFailedError } from '../../core/errors';
import type { AIModelOption, ProjectConfig } from '../../core/model/config.model';
import { HTTP_CONFLICT, HTTP_BAD_REQUEST, HTTP_NOT_FOUND, HTTP_SERVICE_UNAVAILABLE } from '../../core/http-status';
import { LogService } from '../../core/log.service';
import { ChangesService } from '../../core/changes.service';
import { EditorStateService } from '../../core/editor-state.service';
import { UiPreferencesService, type ChatModePreference } from '../../core/ui-preferences.service';
import type { CanDeactivateComponent } from '../../core/has-unsaved-changes.guard';

/** Upper bound for messages queued behind an active run. */
const MAX_QUEUED_MESSAGES = 10;

/** Keyless providers (test/demo) have no remote catalog to validate against. */
function providerIsKeyless(config: ProjectConfig | undefined): boolean {
  if (config === undefined) {
    return false;
  }
  return config.aiProviderDescriptors.find(descriptor => descriptor.id === config.aiProvider)?.keyless === true;
}

/** One file entry carried by a `change.applied` event. */
export interface ChatChangeFile {
  id?: string;
  groupId?: string;
  path?: string;
  target?: string;
  operation?: string;
  adrUuid?: string;
  added?: number;
  removed?: number;
}

/** One chat event as emitted by the backend SSE stream. */
export interface ChatStreamEvent {
  type: string;
  model?: string;
  runId?: string;
  delta?: string;
  toolName?: string;
  toolOk?: boolean;
  toolSummary?: string;
  toolError?: string;
  toolDetail?: string;
  durationMs?: number;
  results?: { reference: string; title: string; snippet?: string; score?: string }[];
  usage?: { promptTokens: number; completionTokens: number; totalTokens: number };
  costUsd?: number;
  error?: { code: string; message: string };
  // change.applied
  groupId?: string;
  summary?: string;
  files?: ChatChangeFile[];
  added?: number;
  removed?: number;
  revertibleIds?: string[];
  staleIds?: string[];
  autoKept?: number;
  // ui.open
  url?: string;
  label?: string;
  // change.dirty-target
  adrId?: string;
  adrTitle?: string;
  title?: string;
  // question.asked
  questionId?: string;
  question?: string;
  options?: string[];
  allowText?: boolean;
  multiple?: boolean;
  // context.usage
  usedTokens?: number;
  limitTokens?: number;
  estimated?: boolean;
}

/** The latest prompt-size report for the context indicator. */
export interface ContextUsage {
  usedTokens: number;
  limitTokens: number;
  estimated: boolean;
}

/** The in-progress assistant turn shown while the run streams. */
export interface StreamingTurn {
  content: string;
  model: string | undefined;
  tools: ChatTurnBody['tools'];
  parts: ChatTurnPartBody[];
  error: ChatTurnBody['error'] | null;
}

/** A persisted turn as rendered in the conversation. */
export type UiChatTurn = ChatTurnBody;

/** A non-blocking "Open …" affordance when navigation would discard work. */
export interface NavCard {
  id: string;
  label: string;
  url: string;
}

/** A run paused because a change set targets the open, unsaved ADR. */
export interface DirtyTargetPrompt {
  runId: string;
  adrId: string;
  adrTitle?: string;
}

/** A run paused on a structured question. */
export interface AskUserQuestion {
  runId: string;
  questionId: string;
  question: string;
  options: string[];
  allowText: boolean;
  multiple: boolean;
}

/** The user's answer to a structured question. */
export interface AskUserAnswer {
  selected: string[];
  text: string;
  skipped: boolean;
}

/** In-progress answer state for one question, owned by the app state. */
export interface AskUserDraft {
  selected: string[];
  text: string;
}

/** Minimal shape of an activated-route snapshot needed for ui.open guards. */
interface RouteNode {
  firstChild?: RouteNode | null;
  component?: Partial<CanDeactivateComponent> | null;
}

/** Bounded wait for the server to persist a cancelled assistant turn. */
const CANCELLED_TURN_POLL_ATTEMPTS = 30;
const CANCELLED_TURN_POLL_MS = 100;
/** Identical navigation requests inside this window are one request. */
const UI_OPEN_DEDUPE_MS = 3000;
/** Cap the dedupe map so a long run cannot grow it without bound. */
const UI_OPEN_DEDUPE_MAX = 20;
/** Clear waits briefly for the backend run to unwind after an abort. */
const CLEAR_CONFLICT_RETRY_ATTEMPTS = 10;
const CLEAR_CONFLICT_RETRY_MS = 100;

@Injectable({ providedIn: 'root' })
export class ChatStateService {
  private readonly transport = inject(ApiTransportService);
  private readonly router = inject(Router);
  private readonly configService = inject(ConfigService);
  private readonly dataRefresh = inject(DataRefreshService);
  private readonly changesStore = inject(ChangesService);
  private readonly editorState = inject(EditorStateService);
  private readonly prefs = inject(UiPreferencesService);
  private readonly dialog = inject(MatDialog, { optional: true });
  private readonly log = inject(LogService).getInstance('ChatStateService');

  /** Whether the chat drawer is open. */
  readonly drawerOpen = signal(false);
  /** Persisted conversation turns. */
  readonly turns = signal<UiChatTurn[]>([]);
  /** True while a run is streaming. */
  readonly running = signal(false);
  /** Messages queued for the next runs; capped to keep the composer predictable. */
  readonly queuedMessages = signal<string[]>([]);
  readonly queueLimit = MAX_QUEUED_MESSAGES;
  /** The partial assistant turn visible during streaming. */
  readonly streaming = signal<StreamingTurn | null>(null);
  /** Stable i18n key of the last fatal run error, if any. */
  readonly runNotice = signal<string | null>(null);
  /** Latest prompt-size report for the context indicator. */
  readonly contextUsage = signal<ContextUsage | null>(null);
  /** Pending applied changes, used by the clear-conversation confirmation. */
  readonly pendingChangeCount = this.changesStore.pendingCount;
  /** True while a write tool is executing; the editor shell is inert then. */
  readonly agentWriting = signal(false);
  /** Non-blocking navigation cards rendered when a ui.open cannot navigate. */
  readonly navCards = signal<NavCard[]>([]);
  /** The live dirty-target prompt, if a run is waiting for a decision. */
  readonly dirtyTarget = signal<DirtyTargetPrompt | null>(null);
  /** The live structured question, if a run is waiting for an answer. */
  readonly question = signal<AskUserQuestion | null>(null);
  /** In-progress answers keyed by question ID, so closing the card does not lose them. */
  readonly questionDrafts = signal<ReadonlyMap<string, AskUserDraft>>(new Map<string, AskUserDraft>());
  /** Question IDs whose answer is currently being delivered to the server. */
  readonly answeringQuestionIds = signal<ReadonlySet<string>>(new Set<string>());
  /** History loaded at least once (prevents reload flicker). */
  readonly loaded = signal(false);
  /** Loading indicator for history. */
  readonly historyLoading = signal(false);
  /** Whether the drawer fills the whole window instead of the sidebar width. */
  readonly maximized = signal(false);

  /** Chat mode of the next run, persisted through the project UI state. */
  readonly chatMode = computed<ChatModePreference>(() => this.prefs.chatMode());

  private readonly navTimes = new Map<string, number>();
  private cancelledReloadToken = 0;
  private activeRunId: string | null = null;
  /** Guards history loads against each other and against local turn changes. */
  private historyRequestSeq = 0;
  private localTurnsEpoch = 0;
  /** True while clear() is aborting/clearing; suppresses cancelled-turn polling. */
  private clearing = false;
  private activeRunDone: Promise<void> = Promise.resolve();
  private resolveActiveRunDone: (() => void) | null = null;

  /**
   * Opens an ADR from a chat link: navigates to its read view and restores the
   * normal drawer size so the document stays visible next to the conversation.
   */
  openAdr(uuid: string): void {
    if (this.maximized()) {
      this.maximized.set(false);
    }
    this.drawerOpen.set(true);
    void this.router.navigate(['/adrs', uuid]);
  }

  /** The model name of the current/last run for the header. */
  readonly activeModel = computed(() => {
    const live = this.streaming()?.model;
    if (live) return live;
    const turns = this.turns();
    for (let index = turns.length - 1; index >= 0; index--) {
      const model = turns[index]?.model;
      if (model) return model;
    }
    return null;
  });

  /**
   * The project-wide chat model configured for the next run (editable from the
   * drawer). Falls back to the last run's model while the config loads.
   */
  readonly chatModel = computed(() => this.configService.currentConfig()?.aiChatModel ?? '');

  /** Model header shows the configured model, or the last run's while loading. */
  readonly headerModel = computed(() => this.chatModel() || this.activeModel());

  /** Chat is offered when the project has AI enabled and a stored key. */
  readonly available = computed(
    () =>
      this.configService.config.hasValue() &&
      this.configService.config.value()?.config.aiEnabled === true &&
      this.configService.keyStatus.hasValue() &&
      this.configService.keyStatus.value()?.configured === true,
  );

  /** Chat-capable models offered by the provider catalog (empty when offline). */
  readonly modelOptions = signal<AIModelOption[]>([]);
  readonly modelCatalogLoading = signal(false);
  /** True after a catalog request completed (success or failure). */
  readonly modelCatalogReady = signal(false);
  /** True when the last catalog request failed; availability is unknown then. */
  readonly modelCatalogError = signal(false);
  /** True while the picker persists a model change. */
  readonly modelSaving = signal(false);
  /** Stable i18n key of the last model-selection failure. */
  readonly modelNotice = signal<string | null>(null);

  /**
   * The saved chat model is no longer in the provider catalog (or is marked
   * unavailable). Chat must not start until the user picks another model. A
   * failed catalog request cannot prove the model is gone, so it does not block
   * chat; only a successful catalog read does.
   */
  readonly chatModelUnavailable = computed(() => {
    const config = this.configService.currentConfig();
    if (config?.aiEnabled !== true || config.aiProvider === '' || providerIsKeyless(config)) {
      return false;
    }
    if (!this.modelCatalogReady() || this.modelCatalogError()) {
      return false;
    }
    const model = this.modelOptions().find(candidate => candidate.id === config.aiChatModel);
    return model === undefined || model.available === false;
  });

  async loadModelOptions(force = false): Promise<void> {
    if (this.modelCatalogLoading() || (!force && this.modelCatalogReady())) {
      return;
    }
    this.modelCatalogLoading.set(true);
    try {
      this.modelOptions.set(await this.configService.listAiModels('chat'));
      this.modelCatalogError.set(false);
    } catch (err) {
      this.log.debug('chat model catalog unavailable', err);
      this.modelCatalogError.set(true);
    } finally {
      this.modelCatalogReady.set(true);
      this.modelCatalogLoading.set(false);
    }
  }

  /** Forces a fresh catalog read, e.g. when the chat drawer opens. */
  async refreshModelOptions(): Promise<void> {
    await this.loadModelOptions(true);
  }

  async setChatModel(modelId: string): Promise<boolean> {
    const id = modelId.trim();
    const resource = this.configService.currentConfigResource();
    if (id === '' || resource === undefined || this.modelSaving()) {
      return false;
    }
    if (this.modelCatalogReady() && !this.modelCatalogError() && !providerIsKeyless(resource.config)) {
      const selected = this.modelOptions().find(model => model.id === id);
      if (selected === undefined || selected.available === false) {
        this.modelNotice.set('errors.chat.modelUnavailable');
        return false;
      }
    }
    if (resource.config.aiChatModel === id) {
      this.modelNotice.set(null);
      return true;
    }
    this.modelSaving.set(true);
    this.modelNotice.set(null);
    try {
      await this.configService.updateConfig(
        { ...resource.config, aiChatModel: id, modelValidation: 'changed' },
        resource.etag,
      );
      this.configService.config.reload();
      return true;
    } catch (err) {
      if (err instanceof PreconditionFailedError) {
        this.configService.config.reload();
        this.modelNotice.set('errors.chat.modelConflict');
      } else {
        this.modelNotice.set('errors.chat.modelUpdateFailed');
      }
      this.log.warn('chat model update failed', err);
      return false;
    } finally {
      this.modelSaving.set(false);
    }
  }

  private streamAbort: AbortController | null = null;

  constructor() {
    // Load history the first time the drawer opens; reload after a clear.
    effect(() => {
      if (this.drawerOpen() && !this.loaded() && !this.historyLoading()) {
        void this.loadHistory();
      }
    });
    // The catalog changes as providers retire models. Read it on every open so
    // an unavailable saved model is caught before the next message. The refresh
    // writes catalog signals, so keep those reads out of the effect's
    // dependencies; otherwise opening the drawer loops catalog requests.
    effect(() => {
      if (this.drawerOpen()) {
        void untracked(() => this.refreshModelOptions());
      }
    });
    // Reload the change journal whenever the drawer opens (another tab may
    // have kept or reverted something since the last look).
    effect(() => {
      if (this.drawerOpen()) {
        void this.changesStore.load();
      }
    });
  }

  open(): void {
    this.drawerOpen.set(true);
  }

  close(): void {
    this.drawerOpen.set(false);
  }

  toggle(): void {
    this.drawerOpen.update((open) => !open);
  }

  setChatMode(mode: ChatModePreference): void {
    this.prefs.setChatMode(mode);
  }

  /**
   * Derives the run context from the current SPA surface: the view name and,
   * in the editor, the open ADR. Sent with every run so the assistant always
   * knows where the user is (never persisted into the transcript).
   */
  private currentRunContext(): { view: string; adrId?: string } {
    const url = (this.router.url ?? '/').split(/[?#]/)[0] ?? '/';
    if (url === '/adrs/new') {
      return { view: 'new-adr' };
    }
    if (url.startsWith('/adrs/')) {
      const rest = url.slice('/adrs/'.length);
      const segment = rest.split('/')[0] ?? '';
      const fromUrl = segment.split('_')[0] ?? '';
      const view = rest.endsWith('/edit') ? 'editor' : 'reader';
      return /^[0-9a-fA-F-]{8,}$/.test(fromUrl) ? { view, adrId: fromUrl } : { view };
    }
    if (url.startsWith('/settings')) {
      return { view: 'settings' };
    }
    if (url.startsWith('/changes') || url.startsWith('/reviews')) {
      return { view: 'changes' };
    }
    return { view: 'list' };
  }

  async loadHistory(): Promise<void> {
    const seq = ++this.historyRequestSeq;
    const epoch = this.localTurnsEpoch;
    this.historyLoading.set(true);
    try {
      const result = await getChatHistory();
      if (result.error || result.data === undefined) {
        throw new Error('errors.chat.historyFailed', { cause: { status: result.response?.status } });
      }
      if (seq !== this.historyRequestSeq) {
        return;
      }
      if (epoch !== this.localTurnsEpoch) {
        // A message was sent or streamed while this load was in flight; never
        // replace the live conversation with the older snapshot.
        this.loaded.set(true);
        return;
      }
      this.turns.set(result.data ?? []);
      await this.changesStore.load();
      if (seq === this.historyRequestSeq) {
        this.loaded.set(true);
      }
    } catch (err) {
      if (seq !== this.historyRequestSeq || epoch !== this.localTurnsEpoch) {
        return;
      }
      if (!isNetworkLevelError(err)) {
        this.runNotice.set('errors.chat.historyFailed');
      }
      this.log.warn('loading chat history failed', err);
    } finally {
      if (seq === this.historyRequestSeq) {
        this.historyLoading.set(false);
      }
    }
  }

  /** Sends one user message and consumes the SSE stream. */
  async send(message: string): Promise<void> {
    const trimmed = message.trim();
    if (trimmed === '' || this.running()) {
      return;
    }
    if (this.chatModelUnavailable()) {
      this.runNotice.set('errors.chat.modelUnavailable');
      return;
    }
    this.cancelledReloadToken++;
    this.localTurnsEpoch++;
    this.runNotice.set(null);
    this.contextUsage.set(null);
    this.question.set(null);
    this.questionDrafts.set(new Map<string, AskUserDraft>());
    this.answeringQuestionIds.set(new Set<string>());
    this.turns.update((turns) => [...turns, { role: 'user', content: trimmed, timestamp: new Date().toISOString() }]);
    this.running.set(true);
    this.streaming.set({ content: '', model: undefined, tools: [], parts: [], error: null });
    this.streamAbort = new AbortController();
    let resolveRunDone: () => void = () => undefined;
    this.activeRunDone = new Promise<void>(resolve => {
      resolveRunDone = resolve;
    });
    this.resolveActiveRunDone = resolveRunDone;
    let aborted = false;

    const context = this.currentRunContext();
    const dirtyAdrId = this.editorState.dirtyAdrId() ?? undefined;

    try {
      const response = await this.transport.fetch('/api/ai/chat', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          message: trimmed,
          stream: true,
          context,
          mode: this.prefs.chatMode(),
          ...(dirtyAdrId === undefined ? {} : { dirtyAdrId }),
        }),
        signal: this.streamAbort.signal,
      });
      if (!response.ok || !response.body) {
        this.handleStreamErrorResponse(response);
        return;
      }
      await this.consume(response.body);
    } catch (err) {
      if ((err as Error)?.name === 'AbortError') {
        aborted = true;
        if (this.clearing) {
          this.resetStreamState();
        } else {
          this.runNotice.set('errors.chat.cancelled');
          this.finalizeCancelled();
        }
      } else {
        this.runNotice.set('errors.chat.network');
        this.finalizeStreaming();
      }
    } finally {
      this.streamAbort = null;
      this.running.set(false);
      this.agentWriting.set(false);
      this.question.set(null);
      this.questionDrafts.set(new Map<string, AskUserDraft>());
      this.answeringQuestionIds.set(new Set<string>());
      this.activeRunId = null;
      const done = this.resolveActiveRunDone;
      this.resolveActiveRunDone = null;
      done?.();
      if (!aborted && !this.clearing) {
        this.drainQueue();
      }
    }
  }

  /** Queues a message, or sends it immediately when the assistant is idle. */
  queueMessage(message: string): 'sent' | 'queued' | 'full' | 'empty' {
    const trimmed = message.trim();
    if (trimmed === '') {
      return 'empty';
    }
    const queue = this.queuedMessages();
    if (queue.length === 0 && !this.running()) {
      void this.send(trimmed);
      return 'sent';
    }
    if (queue.length >= this.queueLimit) {
      return 'full';
    }
    this.queuedMessages.update((messages) => [...messages, trimmed]);
    if (!this.running()) {
      this.drainQueue();
    }
    return 'queued';
  }

  removeQueued(index: number): void {
    this.queuedMessages.update((messages) => messages.filter((_, current) => current !== index));
  }

  private drainQueue(): void {
    if (this.running()) {
      return;
    }
    const [next, ...rest] = this.queuedMessages();
    if (next === undefined) {
      return;
    }
    this.queuedMessages.set(rest);
    void this.send(next);
  }

  /** Cancels the active run; the backend persists the partial turn. */
  cancel(): void {
    this.streamAbort?.abort();
  }

  /** Clears the conversation; the server settles every pending change as kept. */
  async clear(): Promise<void> {
    if (this.clearing) {
      return;
    }
    this.clearing = true;
    try {
      if (this.running()) {
        // Abort the stream first so the backend run can unwind before the
        // clear endpoint settles the undo store.
        this.cancelledReloadToken++;
        this.streamAbort?.abort();
        await this.activeRunDone;
      }
      let result = await clearChatHistory();
      for (
        let attempt = 0;
        attempt < CLEAR_CONFLICT_RETRY_ATTEMPTS
          && result.error
          && result.response?.status === HTTP_CONFLICT;
        attempt += 1
      ) {
        await new Promise<void>(resolve => setTimeout(resolve, CLEAR_CONFLICT_RETRY_MS));
        result = await clearChatHistory();
      }
      if (result.error) {
        this.runNotice.set('errors.chat.clearFailed');
        return;
      }
      this.cancelledReloadToken++;
      this.historyRequestSeq++;
      this.localTurnsEpoch++;
      this.turns.set([]);
      this.streaming.set(null);
      this.queuedMessages.set([]);
      this.navCards.set([]);
      this.dirtyTarget.set(null);
      this.question.set(null);
      this.questionDrafts.set(new Map<string, AskUserDraft>());
      this.answeringQuestionIds.set(new Set<string>());
      this.agentWriting.set(false);
      this.runNotice.set(null);
      this.contextUsage.set(null);
      this.historyLoading.set(false);
      this.loaded.set(true);
      this.dataRefresh.notifyChangesChange();
      await this.changesStore.load();
    } finally {
      this.clearing = false;
    }
  }

  /** Answers a `change.dirty-target` prompt for the waiting run. */
  async resolveDirtyTarget(action: 'save' | 'decline'): Promise<void> {
    const target = this.dirtyTarget();
    if (target === null) {
      return;
    }
    this.dirtyTarget.set(null);
    if (action === 'save') {
      const saved = await this.editorState.saveForChat();
      if (!saved) {
        this.runNotice.set('errors.chat.unsavedChanges');
        return;
      }
    }
    await this.postDecision(target.runId, action);
  }

  /** True while this question's answer is being delivered to the server. */
  isAnswering(questionId: string): boolean {
    return this.answeringQuestionIds().has(questionId);
  }

  /** The saved draft for one question, if the user has typed or selected anything. */
  draftFor(questionId: string): AskUserDraft | undefined {
    return this.questionDrafts().get(questionId);
  }

  /** Saves the current draft for one question. */
  setQuestionDraft(questionId: string, draft: AskUserDraft): void {
    this.questionDrafts.update((drafts) => {
      const next = new Map(drafts);
      next.set(questionId, draft);
      return next;
    });
  }

  /** Drops one question's draft after it is answered or the question changes. */
  clearQuestionDraft(questionId: string): void {
    this.questionDrafts.update((drafts) => {
      if (!drafts.has(questionId)) {
        return drafts;
      }
      const next = new Map(drafts);
      next.delete(questionId);
      return next;
    });
  }

  /** Answers a `question.asked` prompt for the waiting run. */
  async answerQuestion(answer: AskUserAnswer): Promise<void> {
    const question = this.question();
    if (question === null || this.isAnswering(question.questionId)) {
      return;
    }
    this.answeringQuestionIds.update((ids) => new Set(ids).add(question.questionId));
    try {
      const result = await chatAnswer({
        body: {
          runId: question.runId,
          questionId: question.questionId,
          selected: answer.selected,
          text: answer.text,
          skipped: answer.skipped,
        },
      });
      if (result.error) {
        throw new Error(apiErrorDetail(result.error, result.response?.status) || 'errors.chat.answerFailed', {
          cause: { status: result.response?.status },
        });
      }
      // The run may already have asked its next question while this POST was
      // in flight; only clear the card that was actually answered.
      this.clearQuestionDraft(question.questionId);
      if (this.question()?.questionId === question.questionId) {
        this.question.set(null);
      }
    } catch (err) {
      // A late failure belongs to the question that was answered, not to a
      // newer question that may already be waiting.
      if (this.question()?.questionId === question.questionId) {
        this.runNotice.set('errors.chat.answerFailed');
      }
      this.log.warn('posting chat answer failed', err);
    } finally {
      this.answeringQuestionIds.update((ids) => {
        const next = new Set(ids);
        next.delete(question.questionId);
        return next;
      });
    }
  }

  private async postDecision(runId: string, action: 'save' | 'decline'): Promise<void> {
    try {
      const result = await chatDecision({ body: { runId, action } });
      if (result.error) {
        throw new Error(apiErrorDetail(result.error, result.response?.status) || 'chat decision failed', {
          cause: { status: result.response?.status },
        });
      }
    } catch (err) {
      this.log.warn('posting dirty-target decision failed', err);
    }
  }

  /** Opens a blocked `ui.open` card; the user explicitly accepted navigation. */
  openNavCard(card: NavCard): void {
    this.navCards.update((cards) => cards.filter((candidate) => candidate.id !== card.id));
    void this.router.navigateByUrl(card.url);
  }

  dismissNavCard(card: NavCard): void {
    this.navCards.update((cards) => cards.filter((candidate) => candidate.id !== card.id));
  }

  private async consume(body: ReadableStream<Uint8Array>): Promise<void> {
    const parser = new SseParser();
    const reader = body.getReader();
    const decoder = new TextDecoder();
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      for (const frame of parser.push(decoder.decode(value, { stream: true }))) {
        this.dispatchFrame(frame);
      }
    }
    for (const frame of parser.end()) {
      this.dispatchFrame(frame);
    }
    this.finalizeStreaming();
  }

  private dispatchFrame(frame: SseFrame): void {
    const event = decodeChatFrame<ChatStreamEvent>(frame);
    if (event === null) {
      return;
    }
    switch (event.type) {
      case 'run.started':
        this.activeRunId = event.runId ?? this.activeRunId;
        this.streaming.update((turn) => (turn ? { ...turn, model: event.model } : turn));
        break;
      case 'message.delta': {
        const delta = event.delta ?? '';
        this.streaming.update((turn) => (turn ? {
          ...turn,
          content: turn.content + delta,
          parts: appendTextPart(turn.parts, delta),
        } : turn));
        break;
      }
      case 'tool.started': {
        if (isChangeTool(event.toolName)) {
          this.agentWriting.set(true);
        }
        this.streaming.update((turn) => {
          if (!turn) {
            return turn;
          }
          const tool = { name: event.toolName ?? '', ok: true, summary: event.toolSummary ?? '' };
          return {
            ...turn,
            tools: [...(turn.tools ?? []), tool],
            parts: [...turn.parts, { kind: 'tool', tool }],
          };
        });
        break;
      }
      case 'tool.finished':
        if (isChangeTool(event.toolName)) {
          this.agentWriting.set(false);
        }
        this.finishTool(event);
        break;
      case 'change.applied':
        this.handleChangeApplied(event);
        break;
      case 'context.usage':
        this.contextUsage.set({
          usedTokens: event.usedTokens ?? 0,
          limitTokens: event.limitTokens ?? 0,
          estimated: event.estimated === true,
        });
        break;
      case 'change.dirty-target':
        this.dirtyTarget.set({
          runId: event.runId ?? this.activeRunId ?? '',
          adrId: event.adrId ?? '',
          adrTitle: event.title ?? event.adrTitle ?? event.label,
        });
        break;
      case 'question.asked': {
        const questionId = event.questionId ?? '';
        // Only the current question keeps a draft; an answered question's
        // draft is no longer relevant once the next card arrives.
        this.questionDrafts.update((drafts) => {
          const current = drafts.get(questionId);
          if (drafts.size <= 1 && current !== undefined) {
            return drafts;
          }
          const next = new Map<string, AskUserDraft>();
          if (current !== undefined) {
            next.set(questionId, current);
          }
          return next;
        });
        this.question.set({
          runId: event.runId ?? this.activeRunId ?? '',
          questionId,
          question: event.question ?? '',
          options: event.options ?? [],
          allowText: event.allowText === true,
          multiple: event.multiple === true,
        });
        break;
      }
      case 'ui.open':
        this.handleUiOpen(event);
        break;
      case 'run.finished':
        this.agentWriting.set(false);
        this.finalizeStreaming();
        break;
      case 'run.error':
        this.agentWriting.set(false);
        this.streaming.update((turn) => (turn
          ? { ...turn, error: { code: event.error?.code ?? 'provider_error', message: event.error?.message ?? '' } }
          : turn));
        this.runNotice.set(this.runErrorKey(event.error?.code));
        this.finalizeStreaming();
        break;
      default:
        break;
    }
  }

  private finishTool(event: ChatStreamEvent): void {
    this.streaming.update((turn) => {
      if (!turn) return turn;
      const tools = [...(turn.tools ?? [])];
      let index = -1;
      for (let cursor = tools.length - 1; cursor >= 0; cursor--) {
        const tool = tools[cursor];
        if (tool?.name === (event.toolName ?? '')) {
          index = cursor;
          break;
        }
      }
      const current = index >= 0 ? tools[index] : undefined;
      if (current === undefined) {
        return { ...turn, tools };
      }
      const ok = event.toolOk === true;
      const updated = {
        ...current,
        ok,
        // A successful call replaces the argument recap with the result
        // recap. For read_adr that is the resolved title instead of the
        // reference the user typed.
        summary: event.toolSummary ?? current.summary,
        error: ok ? undefined : event.toolError,
        detail: event.toolDetail ?? current.detail,
        durationMs: event.durationMs ?? current.durationMs,
        results: event.results?.map((item) => ({ reference: item.reference, title: item.title, snippet: item.snippet, score: item.score })),
      };
      tools[index] = updated;
      const parts = turn.parts.map((part) => (
        part.kind === 'tool' && part.tool === current ? { ...part, tool: updated } : part
      ));
      return { ...turn, tools, parts };
    });
  }

  private handleChangeApplied(event: ChatStreamEvent): void {
    const uuids = (event.files ?? [])
      .map((file) => file.adrUuid)
      .filter((uuid): uuid is string => typeof uuid === 'string' && uuid !== '');
    this.dataRefresh.notifyAdrWrite(uuids);
    this.dataRefresh.notifyChangesChange();
    void this.changesStore.load();
  }

  private handleUiOpen(event: ChatStreamEvent): void {
    const url = event.url;
    if (typeof url !== 'string' || url === '') {
      return;
    }
    if (this.dialog !== null && this.dialog.openDialogs.length > 0) {
      return;
    }
    const now = Date.now();
    const last = this.navTimes.get(url);
    if (last !== undefined && now - last < UI_OPEN_DEDUPE_MS) {
      return;
    }
    this.navTimes.set(url, now);
    if (this.navTimes.size > UI_OPEN_DEDUPE_MAX) {
      for (const [key] of this.navTimes) {
        if (key !== url) {
          this.navTimes.delete(key);
          break;
        }
      }
    }
    if (!this.currentRouteCanDeactivate()) {
      this.navCards.update((cards) => cards.some((card) => card.url === url)
        ? cards
        : [...cards, { id: `${now}-${url}`, label: event.label ?? '', url }]);
      return;
    }
    // A single-ADR view needs the document next to the conversation; a page
    // view can keep the maximized drawer. Keeping the drawer open is the
    // chosen behavior for both (P10).
    if (url.startsWith('/adrs/') && this.maximized()) {
      this.maximized.set(false);
    }
    void this.router.navigateByUrl(url);
  }

  /**
   * `ui.open` never discards unsaved work: when the current route cannot
   * deactivate, the caller renders a one-click card instead.
   */
  private currentRouteCanDeactivate(): boolean {
    if (this.editorState.hasDirtyForm()) {
      return false;
    }
    const routerState = (this.router as { routerState?: { snapshot?: { root?: RouteNode } } }).routerState;
    let route = routerState?.snapshot?.root;
    while (route?.firstChild !== undefined && route.firstChild !== null) {
      route = route.firstChild;
    }
    const component = route?.component;
    return typeof component?.canDeactivate === 'function' ? component.canDeactivate() : true;
  }

  private runErrorKey(code: string | undefined): string {
    return chatRunErrorKey(code);
  }

  private handleStreamErrorResponse(response: Response): void {
    if (response.status === HTTP_CONFLICT) {
      this.runNotice.set('errors.chat.runActive');
    } else if (response.status === HTTP_BAD_REQUEST) {
      this.runNotice.set('errors.chat.invalidRequest');
    } else if (response.status === HTTP_SERVICE_UNAVAILABLE) {
      this.runNotice.set('errors.chat.unavailable');
    } else if (response.status === HTTP_NOT_FOUND) {
      this.runNotice.set('errors.chat.unavailable');
    } else {
      this.runNotice.set('errors.chat.providerError');
    }
    this.finalizeStreaming();
  }

  private resetStreamState(): void {
    this.streaming.set(null);
    this.question.set(null);
    this.questionDrafts.set(new Map<string, AskUserDraft>());
    this.answeringQuestionIds.set(new Set<string>());
    this.agentWriting.set(false);
  }

  private finalizeStreaming(): void {
    const turn = this.streaming();
    this.resetStreamState();
    if (turn === null) {
      return;
    }
    if (
      turn.content === ''
      && turn.parts.length === 0
      && turn.error === null
    ) {
      return;
    }
    this.localTurnsEpoch++;
    this.turns.update((turns) => [...turns, {
      role: 'assistant',
      content: turn.content,
      model: turn.model,
      timestamp: new Date().toISOString(),
      tools: turn.tools,
      parts: turn.parts,
      error: turn.error ?? undefined,
    }]);
  }

  private finalizeCancelled(): void {
    if (this.clearing) {
      this.resetStreamState();
      return;
    }
    this.resetStreamState();
    const token = ++this.cancelledReloadToken;
    void this.reloadCancelledTurn(token);
  }

  private async reloadCancelledTurn(token: number): Promise<void> {
    for (let attempt = 0; attempt < CANCELLED_TURN_POLL_ATTEMPTS; attempt++) {
      await this.loadHistory();
      if (token !== this.cancelledReloadToken) {
        return;
      }
      const last = this.turns().at(-1);
      if (last?.role === 'assistant' && last.cancelled === true) {
        return;
      }
      await new Promise<void>((resolve) => setTimeout(resolve, CANCELLED_TURN_POLL_MS));
    }
  }
}

/**
 * Maps a run.error code to its stable i18n key. Shared by the chat state
 * service and the message component so both render the same wording for the
 * same backend code.
 */
export function chatRunErrorKey(code: string | undefined): string {
  switch (code) {
    case undefined:
      return 'errors.chat.providerError';
    case 'budget_exceeded':
      return 'errors.chat.budgetExceeded';
    case 'timeout':
      return 'errors.chat.timeout';
    case 'context_budget':
      return 'errors.chat.contextBudget';
    case 'cancelled':
      return 'errors.chat.cancelled';
    case 'unavailable':
      return 'errors.chat.unavailable';
    case 'run_active':
      return 'errors.chat.runActive';
    case 'invalid_request':
      return 'errors.chat.invalidRequest';
    case 'tool_limit':
      // Legacy: transcripts persisted before the tool-call budget was removed.
      return 'errors.chat.toolLimit';
    case 'key_rejected':
      return 'errors.chat.keyRejected';
    case 'unsaved_target':
    case 'dirty_target':
      return 'errors.chat.unsavedChanges';
    default:
      return 'errors.chat.providerError';
  }
}

/** Appends a streamed text delta to the last text part or starts a new one. */
function appendTextPart(parts: ChatTurnPartBody[], delta: string): ChatTurnPartBody[] {
  if (delta === '') {
    return parts;
  }
  const next = [...parts];
  const last = next[next.length - 1];
  if (last?.kind === 'text') {
    next[next.length - 1] = { ...last, text: (last.text ?? '') + delta };
  } else {
    next.push({ kind: 'text', text: delta });
  }
  return next;
}

/** Prefix every registered tool name carries on the wire. */
const TOOL_NAMESPACE = 'decision-forge.';

/** Cap for the object snippet shown next to a tool action. */
const MAX_TOOL_OBJECT_LENGTH = 80;

/** Tool-name suffix → i18n key suffix, for the friendly action phrase. */
const TOOL_KEYS: Record<string, string> = {
  list_adrs: 'listAdrs',
  read_adr: 'readAdr',
  read_adr_samples: 'readAdrSamples',
  ask_user: 'askUser',
  search_adrs: 'searchAdrs',
  search_adrs_keyword: 'searchAdrsKeyword',
  read_template: 'readTemplate',
  read_config: 'readConfig',
  read_project_file: 'readProjectFile',
  list_adr_attachments: 'listAdrAttachments',
  read_adr_attachment: 'readAdrAttachment',
  upload_adr_attachment: 'uploadAdrAttachment',
  replace_adr_attachment: 'replaceAdrAttachment',
  delete_adr_attachment: 'deleteAdrAttachment',
  lint_adr: 'lintAdr',
  lint_all_adrs: 'lintAllAdrs',
  current_datetime: 'currentDatetime',
  generate_uuid: 'generateUuid',
  web_search: 'webSearch',
  web_fetch: 'webFetch',
  calculate: 'calculate',
  create_adr: 'createAdr',
  update_adr: 'updateAdr',
  supersede_adr: 'supersedeAdr',
  delete_adr: 'deleteAdr',
  // Legacy name kept so historical transcripts still render a readable chip.
  change_adrs: 'changeAdrs',
  change_template: 'changeTemplate',
  open_page: 'openPage',
  open_adr: 'openAdr',
  open_changes: 'openChanges',
  open_search_results: 'openSearchResults',
};

/** True for a tool that writes immediately (it owns the editor lock window). */
export function isChangeTool(name: string | undefined): boolean {
  if (name === undefined) {
    return false;
  }
  const short = name.startsWith(TOOL_NAMESPACE) ? name.slice(TOOL_NAMESPACE.length) : name;
  return short === 'create_adr'
    || short === 'update_adr'
    || short === 'supersede_adr'
    || short === 'delete_adr'
    || short === 'change_template'
    || short === 'change_adrs'
    || short === 'upload_adr_attachment'
    || short === 'replace_adr_attachment'
    || short === 'delete_adr_attachment';
}

/**
 * Maps a wire tool name to the i18n key of its friendly action phrase.
 * Unregistered names fall back to a generic phrase so an added backend tool
 * still renders a readable chip instead of raw wire syntax.
 */
export function chatToolKey(name: string): string {
  const short = name.startsWith(TOOL_NAMESPACE) ? name.slice(TOOL_NAMESPACE.length) : name;
  return 'chat.tool.' + (TOOL_KEYS[short] ?? 'unknown');
}

/**
 * Extracts the human-readable object of a tool call from its summary. The
 * summary is either a quoted title (e.g. `read "Some ADR"`) or the
 * key=value argument recap (e.g. `provider=tavily, query=decision records`);
 * numeric/boolean values carry no meaning for a person, and well-known
 * descriptive keys beat incidental ones like provider or limit.
 */
export function chatToolObject(summary: string | undefined): string {
  if (summary === undefined || summary === '') {
    return '';
  }
  if (summary.includes('map[') || summary.trimStart().startsWith('[')) {
    const legacyQuoted = /"([^"]{1,80})"/.exec(summary);
    if (legacyQuoted?.[1]) {
      return legacyQuoted[1];
    }
    return '';
  }
  const quoted = /"([^"]{1,80})"/.exec(summary);
  if (quoted?.[1]) {
    return quoted[1];
  }
  const preferred = ['question', 'query', 'reference', 'title', 'summary', 'filename', 'path', 'url', 'adr_id', 'id', 'expression', 'text'];
  const parts = summary.split(/,\s*/).map((part) => {
    const match = /^([A-Za-z_][\w-]*)=(.*)$/.exec(part);
    return match !== null ? { key: match[1] ?? '', value: match[2] ?? '' } : { key: '', value: part };
  });
  const meaningful = (entry: { key: string; value: string }): boolean =>
    !/^(-?\d+(\.\d+)?|true|false)$/.test(entry.value);
  const pick =
    parts.find((entry) => entry.key !== '' && preferred.includes(entry.key) && meaningful(entry)) ??
    parts.find((entry) => entry.key !== '' && meaningful(entry));
  if (!pick) {
    return '';
  }
  return pick.value.replace(/^["']|["']$/g, '').slice(0, MAX_TOOL_OBJECT_LENGTH);
}
