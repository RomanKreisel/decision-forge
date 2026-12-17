import { describe, expect, it, vi, beforeEach, afterEach } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { WebLifecycleService } from './web-lifecycle.service';

class FakeEventSource {
  static instances: FakeEventSource[] = [];
  listeners: Record<string, ((e: any) => void)[]> = {};
  onerror: (() => void) | null = null;
  onopen: (() => void) | null = null;
  closed = false;
  url: string;
  constructor(url: string) {
    this.url = url;
    FakeEventSource.instances.push(this);
  }
  addEventListener(type: string, cb: (e: any) => void): void {
    this.listeners[type] = this.listeners[type] || [];
    this.listeners[type].push(cb);
  }
  close(): void {
    this.closed = true;
  }
  emit(type: string, data: any): void {
    (this.listeners[type] || []).forEach(cb => cb({ data: JSON.stringify(data) }));
  }
  triggerError(): void {
    if (this.onerror) this.onerror();
  }
}

describe('WebLifecycleService', () => {
  let service: WebLifecycleService;
  let fetchMock: ReturnType<typeof vi.fn>;

  beforeEach(async () => {
    FakeEventSource.instances = [];
    (globalThis as any).EventSource = FakeEventSource as any;
    fetchMock = vi.fn();
    (globalThis as any).fetch = fetchMock;
    const { client } = await import('./api/generated/client.gen');
    client.setConfig({ baseUrl: 'http://localhost' });
    WebLifecycleService.sessionProbeRetryDelayMs = 5;
    TestBed.configureTestingModule({ providers: [WebLifecycleService] });
    service = TestBed.inject(WebLifecycleService);
  });

  afterEach(() => {
    delete (globalThis as any).EventSource;
    WebLifecycleService.fallbackPollDelayMs = 30_000;
    WebLifecycleService.disconnectProbeDelayMs = 750;
    WebLifecycleService.sessionProbeRetryDelayMs = 250;
    // Stop pending fallback/reconnect timers so they cannot leak into the
    // next test.
    (service as any).stopFallbackPoll?.();
    if ((service as any).reconnectTimer !== null) {
      clearTimeout((service as any).reconnectTimer);
      (service as any).reconnectTimer = null;
    }
    vi.restoreAllMocks();
  });

  const wait = (ms: number) => new Promise(resolve => setTimeout(resolve, ms));

  it('clears the fragment on successful bootstrap', async () => {
    const replaceState = vi.spyOn(history, 'replaceState');
    window.location.hash = '#bootstrap=tok123';
    fetchMock.mockResolvedValue(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }));
    await service.init();
    expect(replaceState).toHaveBeenCalled();
    expect(window.location.hash).toBe('');
  });

  it('clears the fragment on failed bootstrap', async () => {
    const replaceState = vi.spyOn(history, 'replaceState');
    window.location.hash = '#bootstrap=bad';
    fetchMock.mockResolvedValue(new Response(JSON.stringify({}), { status: 401, headers: { 'Content-Type': 'application/json' } }));
    await service.init();
    expect(replaceState).toHaveBeenCalled();
    expect(service.authRequired()).toBe(true);
  });

  it('clears the fragment on network error', async () => {
    const replaceState = vi.spyOn(history, 'replaceState');
    window.location.hash = '#bootstrap=bad';
    fetchMock.mockRejectedValue(new Error('net'));
    await service.init();
    expect(replaceState).toHaveBeenCalled();
  });

  // A bootstrap response can reach the browser just before the cookie jar is
  // visible to the next request. The first probe must not leave the SSE stream
  // permanently closed while later API calls already work.
  it('retries the first session probe once after a bootstrap', async () => {
    WebLifecycleService.sessionProbeRetryDelayMs = 5;
    window.location.hash = '#bootstrap=tok123';
    fetchMock
      .mockResolvedValueOnce(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }))
      .mockResolvedValueOnce(new Response(JSON.stringify({}), { status: 401, headers: { 'Content-Type': 'application/json' } }))
      .mockResolvedValueOnce(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }));
    await service.init();

    expect(service.authRequired()).toBe(false);
    expect(FakeEventSource.instances.length).toBe(1);
  });

  it('opens SSE and updates session count on session-count event', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }));
    await service.init();
    const src = FakeEventSource.instances[0]!;
    expect(src).toBeTruthy();
    src.emit('session-count', { type: 'session-count', count: 7 });
    expect(service.sessionCount()).toBe(7);
  });

  it('sets shutdown and closes source on shutdown event', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }));
    await service.init();
    const src = FakeEventSource.instances[0]!;
    src.emit('shutdown', { type: 'shutdown' });
    expect(service.shutdown()).toBe(true);
    expect(src.closed).toBe(true);
  });

  it('does not open SSE when unauthenticated', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({}), { status: 401, headers: { 'Content-Type': 'application/json' } }));
    await service.init();
    expect(FakeEventSource.instances.length).toBe(0);
    expect(service.authRequired()).toBe(true);
  });

  it('keeps probing the session via the fallback poll while the event stream is down', async () => {
    WebLifecycleService.fallbackPollDelayMs = 5;
    fetchMock.mockResolvedValue(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }));
    await service.init();
    const beforeError = fetchMock.mock.calls.length; // init probe
    FakeEventSource.instances[0]!.triggerError();
    await wait(5); // handleDisconnect probe resolves and re-arms the poll
    await wait(20); // several fallback ticks

    // init probe + disconnect probe + at least two fallback probes
    expect(fetchMock.mock.calls.length).toBeGreaterThanOrEqual(beforeError + 3);
  });

  it('discards a stalled event stream and reconnects via the fallback poll', async () => {
    WebLifecycleService.fallbackPollDelayMs = 5;
    fetchMock.mockResolvedValue(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }));
    await service.init();
    const stalled = FakeEventSource.instances[0]!;
    // Never fire onopen or onerror: the stream hangs. The fallback probe must
    // discard it and open a fresh one.
    await wait(15);
    expect(stalled.closed).toBe(true);
    expect(FakeEventSource.instances.length).toBeGreaterThanOrEqual(2);
  });

  it('stops the fallback poll once the event stream opens', async () => {
    WebLifecycleService.fallbackPollDelayMs = 5;
    fetchMock.mockResolvedValue(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }));
    await service.init();
    await wait(15); // at least one tick so a fresh stream exists

    const src = FakeEventSource.instances[FakeEventSource.instances.length - 1]!;
    src.onopen!(); // healthy stream opens: the service must stop the fallback probe

    const settled = fetchMock.mock.calls.length;
    await wait(30);
    expect(fetchMock.mock.calls.length).toBe(settled);
  });

  it('stops the fallback poll on shutdown', async () => {
    WebLifecycleService.fallbackPollDelayMs = 5;
    fetchMock.mockResolvedValue(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }));
    await service.init();
    const src = FakeEventSource.instances[0]!;
    src.emit('shutdown', { type: 'shutdown' });
    // No fallback poll was armed; shutdown path must not resurrect it. Arm it
    // manually to prove the guard.
    (service as any).startFallbackPoll();
    expect((service as any).fallbackPollTimer).toBeNull();
    await wait(10);
    const calls = fetchMock.mock.calls.length;
    await wait(10);
    expect(fetchMock.mock.calls.length).toBe(calls);
  });

  // Regression for an abrupt backend exit (no graceful SSE shutdown event,
  // e.g. a process kill or a terminal that does not deliver CTRL_C_EVENT):
  // the SSE stream drops and the session probe cannot reach the server. The
  // page must show the same passive shutdown banner instead of staying silent.
  it('shows the shutdown banner when the stream drops and the server is unreachable', async () => {
    WebLifecycleService.disconnectProbeDelayMs = 5;
    fetchMock
      .mockResolvedValueOnce(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }))
      .mockRejectedValue(new Error('Failed to fetch'));
    await service.init();
    const src = FakeEventSource.instances[0]!;
    src.triggerError();
    await wait(30);

    expect(service.shutdown()).toBe(true);
  });

  it('does not show the shutdown banner when the server answers the retry', async () => {
    WebLifecycleService.disconnectProbeDelayMs = 5;
    fetchMock
      .mockResolvedValueOnce(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }))
      .mockRejectedValueOnce(new Error('Failed to fetch'))
      .mockResolvedValue(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }));
    await service.init();
    const src = FakeEventSource.instances[0]!;
    src.triggerError();
    await wait(30);

    expect(service.shutdown()).toBe(false);
  });

  it('does not open a new event stream after shutdown', async () => {
    fetchMock.mockResolvedValue(new Response(JSON.stringify({}), { status: 200, headers: { 'Content-Type': 'application/json' } }));
    await service.init();
    FakeEventSource.instances[0]!.emit('shutdown', { type: 'shutdown' });
    (service as any).connectEvents();
    (service as any).scheduleReconnect();

    expect(FakeEventSource.instances.length).toBe(1);
    expect((service as any).reconnectTimer).toBeNull();
  });
});