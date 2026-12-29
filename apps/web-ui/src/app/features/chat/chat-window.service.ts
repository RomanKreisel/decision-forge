import { Injectable, inject, signal } from '@angular/core';
import { Router } from '@angular/router';
import { ChangesService } from '../../core/changes.service';
import { DataRefreshService } from '../../core/data-refresh.service';
import { EditorStateService } from '../../core/editor-state.service';

/** Host-window context sent with every chat run. */
export interface ChatHostContext {
  view: string;
  adrId?: string;
  dirtyAdrId?: string;
}

type RequestMethod = 'context' | 'save' | 'try-open' | 'dock';

type PopupToHostMessage =
  | { type: 'request'; id: number; method: RequestMethod; url?: string }
  | { type: 'open-url'; url: string }
  | { type: 'chat-changed'; uuids: string[] }
  | { type: 'closed' };

interface HostToPopupMessage {
  type: 'response';
  id: number;
  ok: boolean;
  data?: unknown;
}

interface PendingRequest {
  resolve: (data: unknown) => void;
  timer: ReturnType<typeof setTimeout>;
}

interface RouteNode {
  firstChild?: RouteNode | null;
  component?: { canDeactivate?: () => boolean } | null;
}

const REQUEST_TIMEOUT_MS = 1500;
const CLOSE_WATCH_MS = 500;
const HOST_ID_STORAGE_KEY = 'df-chat-host-id';
const POPUP_ROUTE = '/chat-window';
const POPUP_FEATURES = 'popup=yes,width=560,height=820';
const CHANNEL_PREFIX = 'df-chat-window-';

function deriveRunContext(url: string): { view: string; adrId?: string } {
  const path = (url ?? '/').split(/[?#]/)[0] ?? '/';
  if (path === '/adrs/new') {
    return { view: 'new-adr' };
  }
  if (path.startsWith('/adrs/')) {
    const rest = path.slice('/adrs/'.length);
    const segment = rest.split('/')[0] ?? '';
    const fromUrl = segment.split('_')[0] ?? '';
    const view = rest.endsWith('/edit') ? 'editor' : 'reader';
    return /^[0-9a-fA-F-]{8,}$/.test(fromUrl) ? { view, adrId: fromUrl } : { view };
  }
  if (path.startsWith('/settings')) {
    return { view: 'settings' };
  }
  if (path.startsWith('/changes') || path.startsWith('/reviews')) {
    return { view: 'changes' };
  }
  return { view: 'list' };
}

function createHostId(): string {
  const uuid = globalThis.crypto?.randomUUID?.();
  if (uuid !== undefined) {
    return uuid;
  }
  // eslint-disable-next-line @typescript-eslint/no-magic-numbers -- fallback base-36 random fraction
  return `${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

function getOrCreateHostId(): string {
  try {
    const existing = sessionStorage.getItem(HOST_ID_STORAGE_KEY);
    if (existing !== null && existing !== '') {
      return existing;
    }
    const created = createHostId();
    sessionStorage.setItem(HOST_ID_STORAGE_KEY, created);
    return created;
  } catch {
    return createHostId();
  }
}

function readHostIdFromQuery(): string {
  try {
    return new URLSearchParams(window.location.search).get('host') ?? '';
  } catch {
    return '';
  }
}

function isInternalUrl(url: string): boolean {
  return url.startsWith('/') && !url.startsWith('//');
}

function asHostContext(data: unknown): ChatHostContext {
  if (typeof data !== 'object' || data === null) {
    return { view: 'list' };
  }
  const value = data as Partial<Record<keyof ChatHostContext, unknown>>;
  if (typeof value.view !== 'string') {
    return { view: 'list' };
  }
  const context: ChatHostContext = { view: value.view };
  if (typeof value.adrId === 'string' && value.adrId !== '') {
    context.adrId = value.adrId;
  }
  if (typeof value.dirtyAdrId === 'string' && value.dirtyAdrId !== '') {
    context.dirtyAdrId = value.dirtyAdrId;
  }
  return context;
}

/**
 * Coordinates the chat between the main application window and a detached
 * chat window. The popup owns its own chat streaming and history, while the
 * main window stays the host for the current route, unsaved editor state, and
 * navigation, so the detached chat keeps the full functionality and context
 * of the docked drawer.
 */
@Injectable({ providedIn: 'root' })
export class ChatWindowService {
  private readonly router = inject(Router);
  private readonly editorState = inject(EditorStateService);
  private readonly changesStore = inject(ChangesService);
  private readonly dataRefresh = inject(DataRefreshService);

  /** True when this document is the detached chat window. */
  readonly isPopoutWindow = typeof window !== 'undefined'
    && window.location.pathname.endsWith(POPUP_ROUTE);

  /** Main window: true while the chat is shown in the detached window. */
  readonly poppedOut = signal(false);
  /** Main window: increments when the popup asks to dock the chat back. */
  readonly dockRequests = signal(0);

  private readonly popupHostId = this.isPopoutWindow ? readHostIdFromQuery() : '';
  private mainHostId: string | null = null;
  private channel: BroadcastChannel | null = null;
  private popup: Window | null = null;
  private closeWatch: ReturnType<typeof setInterval> | null = null;
  private nextRequestId = 1;
  private readonly pending = new Map<number, PendingRequest>();

  constructor() {
    if (this.isPopoutWindow) {
      this.connectPopupChannel();
    }
  }

  /** Main window: opens the detached chat window. Returns false if blocked. */
  openPopout(): boolean {
    if (this.isPopoutWindow) {
      return false;
    }
    if (this.poppedOut()) {
      this.focusPopout();
      return false;
    }
    if (this.ensureHostChannel() === null) {
      return false;
    }
    const hostId = this.getMainHostId();
    const url = new URL(POPUP_ROUTE, window.location.origin);
    url.searchParams.set('host', hostId);
    const popup = window.open(url.toString(), `${CHANNEL_PREFIX}${hostId}`, POPUP_FEATURES);
    if (popup === null) {
      return false;
    }
    this.popup = popup;
    this.poppedOut.set(true);
    this.startCloseWatch();
    return true;
  }

  /** Main window: raises the detached chat window if it is still open. */
  focusPopout(): void {
    if (this.isPopoutWindow) {
      return;
    }
    if (this.popup !== null && !this.popup.closed) {
      this.popup.focus();
      return;
    }
    if (this.popup?.closed === true) {
      this.handleHostPopupClosed();
    }
  }

  /** Popup: closes the window and returns the chat to the docked drawer. */
  async dockBackToHost(): Promise<void> {
    if (!this.isPopoutWindow) {
      return;
    }
    const docked = this.popupHostId !== '' && this.channel !== null
      ? await this.request('dock')
      : null;
    if (docked === true) {
      window.close();
      return;
    }
    // The host window is gone (closed or reloaded without a response): keep
    // the chat usable by turning this window into the main window.
    window.location.assign('/');
  }

  /** Popup: closes the detached window without docking the chat back. */
  closePopout(): void {
    if (!this.isPopoutWindow) {
      return;
    }
    this.postToHost({ type: 'closed' });
    window.close();
  }

  /** Context of the host window, requested live while popped out. */
  async runContext(): Promise<ChatHostContext> {
    if (!this.isPopoutWindow) {
      return this.localContext();
    }
    return asHostContext(await this.request('context'));
  }

  /** Saves the dirty editor in the host window (popup: via request). */
  async saveEditor(): Promise<boolean> {
    if (!this.isPopoutWindow) {
      return this.editorState.saveForChat();
    }
    return (await this.request('save')) === true;
  }

  /**
   * Asks the host window to navigate for a `ui.open` event. Returns false
   * when the host route cannot deactivate; the caller then shows a nav card.
   */
  async tryOpenUrl(url: string): Promise<boolean> {
    if (!isInternalUrl(url)) {
      return false;
    }
    if (!this.isPopoutWindow) {
      if (!this.canDeactivateCurrentRoute()) {
        return false;
      }
      this.navigateHost(url);
      return true;
    }
    return (await this.request('try-open', { url })) === true;
  }

  /** Navigates the main app surface (popup: asks the host window). */
  navigate(url: string): void {
    if (!isInternalUrl(url)) {
      return;
    }
    if (!this.isPopoutWindow) {
      this.navigateHost(url);
      return;
    }
    this.postToHost({ type: 'open-url', url });
  }

  /** Tells the host that the detached chat changed the ADR corpus/journal. */
  notifyChatChanged(uuids: readonly string[]): void {
    if (!this.isPopoutWindow) {
      return;
    }
    this.postToHost({ type: 'chat-changed', uuids: [...uuids] });
  }

  private localContext(): ChatHostContext {
    const context: ChatHostContext = deriveRunContext(this.router.url ?? '/');
    const dirtyAdrId = this.editorState.dirtyAdrId();
    if (dirtyAdrId !== null) {
      context.dirtyAdrId = dirtyAdrId;
    }
    return context;
  }

  private getMainHostId(): string {
    this.mainHostId ??= getOrCreateHostId();
    return this.mainHostId;
  }

  private ensureHostChannel(): BroadcastChannel | null {
    if (this.channel !== null) {
      return this.channel;
    }
    if (typeof BroadcastChannel === 'undefined') {
      return null;
    }
    try {
      const channel = new BroadcastChannel(`${CHANNEL_PREFIX}${this.getMainHostId()}`);
      channel.onmessage = (event: MessageEvent<PopupToHostMessage>) => {
        this.onPopupMessage(event.data);
      };
      this.channel = channel;
      return channel;
    } catch {
      return null;
    }
  }

  private connectPopupChannel(): void {
    if (this.popupHostId === '' || typeof BroadcastChannel === 'undefined') {
      return;
    }
    try {
      const channel = new BroadcastChannel(`${CHANNEL_PREFIX}${this.popupHostId}`);
      channel.onmessage = (event: MessageEvent<HostToPopupMessage>) => {
        this.onHostMessage(event.data);
      };
      this.channel = channel;
      window.addEventListener('pagehide', () => {
        this.postToHost({ type: 'closed' });
      });
    } catch {
      this.channel = null;
    }
  }

  private onHostMessage(message: HostToPopupMessage): void {
    if (message?.type !== 'response') {
      return;
    }
    const pending = this.pending.get(message.id);
    if (pending === undefined) {
      return;
    }
    clearTimeout(pending.timer);
    this.pending.delete(message.id);
    pending.resolve(message.ok ? message.data : null);
  }

  private postToHost(message: PopupToHostMessage): void {
    try {
      this.channel?.postMessage(message);
    } catch {
      // Channel gone while the window is closing.
    }
  }

  private request(method: RequestMethod, extra?: { url?: string }): Promise<unknown> {
    const channel = this.channel;
    if (channel === null) {
      return Promise.resolve(null);
    }
    const id = this.nextRequestId++;
    return new Promise((resolve) => {
      const timer = setTimeout(() => {
        this.pending.delete(id);
        resolve(null);
      }, REQUEST_TIMEOUT_MS);
      this.pending.set(id, { resolve, timer });
      try {
        channel.postMessage({ type: 'request', id, method, ...extra } satisfies PopupToHostMessage);
      } catch {
        clearTimeout(timer);
        this.pending.delete(id);
        resolve(null);
      }
    });
  }

  private onPopupMessage(message: PopupToHostMessage): void {
    if (message === null || typeof message !== 'object') {
      return;
    }
    switch (message.type) {
      case 'request':
        void this.respondToRequest(message);
        break;
      case 'open-url':
        if (isInternalUrl(message.url)) {
          this.navigateHost(message.url);
        }
        break;
      case 'chat-changed':
        this.dataRefresh.notifyAdrWrite(message.uuids);
        void this.changesStore.load();
        break;
      case 'closed':
        this.handleHostPopupClosed();
        break;
      default:
        break;
    }
  }

  private async respondToRequest(
    message: Extract<PopupToHostMessage, { type: 'request' }>,
  ): Promise<void> {
    const channel = this.channel;
    if (channel === null) {
      return;
    }
    let ok = true;
    let data: unknown;
    try {
      switch (message.method) {
        case 'context':
          data = this.localContext();
          break;
        case 'save':
          data = await this.editorState.saveForChat();
          break;
        case 'try-open':
          data = this.tryOpenHostUrl(message.url ?? '');
          break;
        case 'dock':
          this.handleHostPopupClosed();
          this.dockRequests.update((value) => value + 1);
          data = true;
          break;
        default:
          ok = false;
          break;
      }
    } catch {
      ok = false;
    }
    try {
      channel.postMessage({ type: 'response', id: message.id, ok, data } satisfies HostToPopupMessage);
    } catch {
      // Channel closed while the host was handling the request.
    }
  }

  private tryOpenHostUrl(url: string): boolean {
    if (!isInternalUrl(url) || !this.canDeactivateCurrentRoute()) {
      return false;
    }
    this.navigateHost(url);
    return true;
  }

  private navigateHost(url: string): void {
    if (!isInternalUrl(url)) {
      return;
    }
    try {
      window.focus();
    } catch {
      // Focus is best-effort.
    }
    void this.router.navigateByUrl(url);
  }

  private canDeactivateCurrentRoute(): boolean {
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

  private startCloseWatch(): void {
    this.stopCloseWatch();
    this.closeWatch = setInterval(() => {
      if (this.popup?.closed === true) {
        this.handleHostPopupClosed();
      }
    }, CLOSE_WATCH_MS);
  }

  private stopCloseWatch(): void {
    if (this.closeWatch !== null) {
      clearInterval(this.closeWatch);
      this.closeWatch = null;
    }
  }

  private handleHostPopupClosed(): void {
    this.stopCloseWatch();
    this.popup = null;
    this.poppedOut.set(false);
  }
}
