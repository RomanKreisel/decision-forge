import { Injectable, inject, signal } from '@angular/core';
import { bootstrapSession, getSession } from './api/generated';
import { DataRefreshService } from './data-refresh.service';
import { HTTP_FORBIDDEN, HTTP_UNAUTHORIZED } from './http-status';

interface LifecycleEvent {
  type: string;
  count?: number;
}

/** Exponential backoff for the SSE reconnect: 1s, 2s, 4s, ... capped at 30s. */
const RECONNECT_BASE_DELAY_MS = 1_000;
const RECONNECT_BACKOFF_FACTOR = 2;
const RECONNECT_MAX_DELAY_MS = 30_000;

/** Fallback session probe interval while the SSE event stream is unavailable. */
const DEFAULT_FALLBACK_POLL_DELAY_MS = 30_000;

/** Grace period before an unreachable session probe counts as a stopped server. */
const DEFAULT_DISCONNECT_PROBE_DELAY_MS = 750;

/** One-shot retry delay after a bootstrap before a 401 is treated as final. */
const DEFAULT_SESSION_PROBE_RETRY_DELAY_MS = 250;

@Injectable({ providedIn: 'root' })
export class WebLifecycleService {
  private readonly refresh = inject(DataRefreshService);
  /** Interval for the fallback session probe while the SSE event stream is
   * unavailable. Each probe refreshes the session's idle timer so an open tab
   * does not expire; static so tests can shorten it. */
  static fallbackPollDelayMs = DEFAULT_FALLBACK_POLL_DELAY_MS;
  /** Grace period before an unreachable session probe is treated as a stopped
   * server. This distinguishes an abrupt backend exit (no SSE shutdown event)
   * from a transient network blip; static so tests can shorten it. */
  static disconnectProbeDelayMs = DEFAULT_DISCONNECT_PROBE_DELAY_MS;
  /** One-shot retry after a bootstrap before a 401 is treated as final. A
   * browser or extension can make the new cookie visible a moment after the
   * bootstrap response; without the retry the SSE stream would stay closed
   * even though later API requests succeed. Static so tests can shorten it. */
  static sessionProbeRetryDelayMs = DEFAULT_SESSION_PROBE_RETRY_DELAY_MS;
  private readonly shutdownSignal = signal(false);
  private readonly sessionCountSignal = signal<number | null>(null);
  private readonly authRequiredSignal = signal(false);

  private eventSource: EventSource | null = null;
  private reconnectAttempts = 0;
  private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  private fallbackPollTimer: ReturnType<typeof setTimeout> | null = null;

  readonly shutdown = this.shutdownSignal.asReadonly();
  readonly sessionCount = this.sessionCountSignal.asReadonly();
  readonly authRequired = this.authRequiredSignal.asReadonly();



  setAuthRequired(required: boolean): void {
    this.authRequiredSignal.set(required);
  }

  async init(): Promise<void> {
    const attemptedBootstrap = await this.bootstrapFromFragment();
    const first = await this.probeSession();
    if (!attemptedBootstrap || first !== 'unauthenticated') {
      return;
    }
    // The bootstrap response was accepted but the first probe missed the new
    // cookie. Retry once before leaving the UI auth-required and, crucially,
    // before skipping the lifecycle event stream entirely.
    await new Promise(resolve => setTimeout(resolve, WebLifecycleService.sessionProbeRetryDelayMs));
    await this.probeSession();
  }

  private async bootstrapFromFragment(): Promise<boolean> {
    const hash = window.location.hash.startsWith('#')
      ? window.location.hash.slice(1)
      : window.location.hash;
    if (!hash) {
      return false;
    }
    const params = new URLSearchParams(hash);
    const token = params.get('bootstrap');
    if (!token) {
      return false;
    }
    // Clear the fragment immediately so the token never lingers in the URL.
    history.replaceState({}, '', window.location.pathname + window.location.search);

    try {
      const result = await bootstrapSession({ body: { token } });
      if (result.response?.ok) {
        this.authRequiredSignal.set(false);
      } else {
        // Any failed exchange (invalid/expired token, server error) means the
        // current session is not usable; surface the auth-required banner.
        this.authRequiredSignal.set(true);
      }
    } catch {
      // Bootstrap exchange failed at the network level.
    }
    return true;
  }

  private async probeSession(): Promise<'authenticated' | 'unauthenticated' | 'unreachable'> {
    const result = await this.requestSessionStatus();
    if (result === 'authenticated') {
      this.authRequiredSignal.set(false);
      this.connectEvents();
      // Arm the fallback probe right away: if the event stream neither opens
      // nor errors (a hung connection), the periodic probe keeps the session
      // from expiring and discards the stalled stream for a fresh attempt.
      this.startFallbackPoll();
    } else if (result === 'unauthenticated') {
      this.authRequiredSignal.set(true);
    }
    return result;
  }

  /** Raw session probe without connection or timer side effects. */
  private async requestSessionStatus(): Promise<'authenticated' | 'unauthenticated' | 'unreachable'> {
    try {
      const result = await getSession();
      if (result.response?.ok) {
        return 'authenticated';
      }
      if (result.response?.status === HTTP_UNAUTHORIZED || result.response?.status === HTTP_FORBIDDEN) {
        return 'unauthenticated';
      }
      return 'unreachable';
    } catch {
      // Network-level failure: the caller decides whether this is a transient
      // blip or a stopped local server.
      return 'unreachable';
    }
  }

  private connectEvents(): void {
    if (this.eventSource || this.shutdownSignal() || typeof EventSource === 'undefined') {
      return;
    }
    const source = new EventSource('/api/events', { withCredentials: true });
    this.eventSource = source;
    this.reconnectAttempts = 0;

    source.addEventListener('session-count', (event) => {
      try {
        const raw: unknown = event.data;
        const text = typeof raw === 'string' ? raw : String(raw);
        const data = JSON.parse(text) as LifecycleEvent;
        if (typeof data.count === 'number') {
          this.sessionCountSignal.set(data.count);
        }
      } catch {
        // Ignore malformed lifecycle events.
      }
    });
    source.addEventListener('shutdown', () => {
      this.shutdownSignal.set(true);
      this.stopFallbackPoll();
      source.close();
      this.eventSource = null;
    });
    source.addEventListener('corpus.changed', () => {
      // An external writer touched the corpus: every list and detail resource
      // revalidates. Editors keep unsaved input and show the change banner.
      this.refresh.notifyCorpusChange();
    });

    source.onopen = () => {
      // The event stream is healthy: the fallback session probe is unnecessary.
      this.stopFallbackPoll();
      this.reconnectAttempts = 0;
    };

    source.onerror = () => {
      source.close();
      this.eventSource = null;
      if (this.shutdownSignal()) {
        return;
      }
      void this.handleDisconnect();
    };
  }

  private async handleDisconnect(): Promise<void> {
    const initial = await this.requestSessionStatus();
    if (initial === 'authenticated') {
      this.resumeAfterReachableSession();
      return;
    }
    if (initial === 'unauthenticated') {
      this.authRequiredSignal.set(true);
      return;
    }

    // A network-level probe failure usually means the local server stopped
    // without sending the SSE shutdown event (for example, an abrupt process
    // kill or a terminal that does not deliver CTRL_C_EVENT). Give it one
    // short retry so a transient blip does not show the terminal banner, then
    // reuse the same passive banner instead of leaving the page silent.
    await new Promise(resolve => setTimeout(resolve, WebLifecycleService.disconnectProbeDelayMs));
    if (this.shutdownSignal() || this.eventSource !== null) {
      return;
    }
    const retry = await this.requestSessionStatus();
    if (retry === 'authenticated') {
      this.resumeAfterReachableSession();
      return;
    }
    if (retry === 'unauthenticated') {
      this.authRequiredSignal.set(true);
      return;
    }
    this.shutdownSignal.set(true);
    this.stopFallbackPoll();
  }

  private resumeAfterReachableSession(): void {
    this.authRequiredSignal.set(false);
    this.scheduleReconnect();
    this.startFallbackPoll();
  }

  private scheduleReconnect(): void {
    if (this.reconnectTimer !== null || this.shutdownSignal()) {
      return;
    }
    const delay = Math.min(
      RECONNECT_BASE_DELAY_MS * Math.pow(RECONNECT_BACKOFF_FACTOR, this.reconnectAttempts),
      RECONNECT_MAX_DELAY_MS,
    );
    this.reconnectAttempts++;
    this.reconnectTimer = setTimeout(() => {
      this.reconnectTimer = null;
      this.connectEvents();
    }, delay);
  }

  // startFallbackPoll keeps probing the session while the SSE event stream has
  // not opened. The server refreshes the session's idle timer on each
  // authenticated probe, so an open tab stays signed in even if the event
  // stream never connects (blocked by a browser extension or proxy, or hung
  // without an error event). The loop stops once the event stream opens, on
  // shutdown, or when the session is gone; transient network failures keep it
  // running so a flaky connection cannot starve the probe.
  private startFallbackPoll(): void {
    if (this.fallbackPollTimer !== null || this.shutdownSignal()) {
      return;
    }
    this.fallbackPollTimer = setTimeout(() => {
      this.fallbackPollTimer = null;
      if (this.shutdownSignal()) {
        return;
      }
      // A stream that is still unopened after a full interval is stalled
      // (neither onopen nor onerror fired): discard it so the probe below
      // reconnects with a fresh EventSource.
      if (this.eventSource !== null) {
        this.eventSource.close();
        this.eventSource = null;
      }
      void this.probeSession().then((result) => {
        if (result !== 'unauthenticated') {
          this.startFallbackPoll();
        }
      });
    }, WebLifecycleService.fallbackPollDelayMs);
  }

  private stopFallbackPoll(): void {
    if (this.fallbackPollTimer !== null) {
      clearTimeout(this.fallbackPollTimer);
      this.fallbackPollTimer = null;
    }
  }
}