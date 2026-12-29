import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ChangesService } from '../../core/changes.service';
import { DataRefreshService } from '../../core/data-refresh.service';
import { EditorStateService } from '../../core/editor-state.service';
import { ChatWindowService } from './chat-window.service';

class FakeBroadcastChannel {
  static instances: FakeBroadcastChannel[] = [];
  onmessage: ((event: MessageEvent) => void) | null = null;
  readonly messages: unknown[] = [];

  constructor(readonly name: string) {
    FakeBroadcastChannel.instances.push(this);
  }

  postMessage(data: unknown): void {
    this.messages.push(data);
  }

  close(): void {
    // Nothing to release in the fake.
  }

  emit(data: unknown): void {
    this.onmessage?.({ data } as MessageEvent);
  }
}

describe('ChatWindowService', () => {
  const adrId = '11111111-1111-4111-8111-111111111111';
  const dirtyAdrId = signal<string | null>(null);
  const hasDirtyForm = signal(false);
  const saveForChat = vi.fn(async () => true);
  const navigateByUrl = vi.fn(async () => true);
  const changesLoad = vi.fn(async () => undefined);
  const notifyAdrWrite = vi.fn();
  let popup: { closed: boolean; focus: ReturnType<typeof vi.fn> };
  let openSpy: ReturnType<typeof vi.spyOn>;
  let activeChannel: FakeBroadcastChannel | null = null;

  beforeEach(() => {
    TestBed.resetTestingModule();
    FakeBroadcastChannel.instances = [];
    activeChannel = null;
    dirtyAdrId.set(null);
    hasDirtyForm.set(false);
    saveForChat.mockClear();
    saveForChat.mockImplementation(async () => {
      hasDirtyForm.set(false);
      dirtyAdrId.set(null);
      return true;
    });
    navigateByUrl.mockClear();
    changesLoad.mockClear();
    notifyAdrWrite.mockClear();
    sessionStorage.clear();
    vi.stubGlobal('BroadcastChannel', FakeBroadcastChannel as unknown as typeof BroadcastChannel);
    popup = { closed: false, focus: vi.fn() };
    openSpy = vi.spyOn(window, 'open').mockReturnValue(popup as unknown as Window);
    TestBed.configureTestingModule({
      providers: [
        {
          provide: Router,
          useValue: { url: `/adrs/${adrId}_example/edit`, navigateByUrl } as unknown as Router,
        },
        {
          provide: EditorStateService,
          useValue: { dirtyAdrId, hasDirtyForm, saveForChat } as unknown as EditorStateService,
        },
        { provide: ChangesService, useValue: { load: changesLoad } as unknown as ChangesService },
        { provide: DataRefreshService, useValue: { notifyAdrWrite } as unknown as DataRefreshService },
      ],
    });
  });

  afterEach(() => {
    activeChannel?.emit({ type: 'closed' });
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
  });

  function openHost(): { service: ChatWindowService; channel: FakeBroadcastChannel } {
    const service = TestBed.inject(ChatWindowService);
    expect(service.openPopout()).toBe(true);
    const channel = FakeBroadcastChannel.instances[0];
    expect(channel).toBeDefined();
    activeChannel = channel ?? null;
    return { service, channel: channel! };
  }

  it('opens the detached window with a host channel id and tracks it', () => {
    const { service } = openHost();
    const target = openSpy.mock.calls[0]?.[0] as string;
    expect(target).toContain('/chat-window?host=');
    expect(service.poppedOut()).toBe(true);

    service.focusPopout();
    expect(popup.focus).toHaveBeenCalledTimes(1);
    // A second open just raises the existing window.
    expect(service.openPopout()).toBe(false);
    expect(openSpy).toHaveBeenCalledTimes(1);
  });

  it('answers host context, save, and navigation requests from the popup', async () => {
    dirtyAdrId.set(adrId);
    hasDirtyForm.set(true);
    const { channel } = openHost();

    channel.emit({ type: 'request', id: 1, method: 'context' });
    expect(channel.messages.at(-1)).toEqual({
      type: 'response',
      id: 1,
      ok: true,
      data: { view: 'editor', adrId, dirtyAdrId: adrId },
    });

    channel.emit({ type: 'request', id: 2, method: 'save' });
    await vi.waitFor(() => expect(saveForChat).toHaveBeenCalledTimes(1));
    await vi.waitFor(() => expect(channel.messages.at(-1)).toEqual({
      type: 'response',
      id: 2,
      ok: true,
      data: true,
    }));

    channel.emit({ type: 'request', id: 3, method: 'try-open', url: '/changes' });
    await vi.waitFor(() => expect(navigateByUrl).toHaveBeenCalledWith('/changes'));
    await vi.waitFor(() => expect(channel.messages.at(-1)).toEqual({
      type: 'response',
      id: 3,
      ok: true,
      data: true,
    }));
  });

  it('blocks popup navigation while the host editor is dirty', async () => {
    hasDirtyForm.set(true);
    const { channel } = openHost();

    channel.emit({ type: 'request', id: 1, method: 'try-open', url: '/changes' });

    await vi.waitFor(() => expect(channel.messages.at(-1)).toEqual({
      type: 'response',
      id: 1,
      ok: true,
      data: false,
    }));
    expect(navigateByUrl).not.toHaveBeenCalled();
  });

  it('refreshes the host when the popup changes the corpus or docks back', async () => {
    const { service, channel } = openHost();

    channel.emit({ type: 'chat-changed', uuids: [adrId] });
    expect(notifyAdrWrite).toHaveBeenCalledWith([adrId]);
    expect(changesLoad).toHaveBeenCalledTimes(1);

    channel.emit({ type: 'request', id: 1, method: 'dock' });
    expect(service.dockRequests()).toBe(1);
    expect(service.poppedOut()).toBe(false);
  });

  it('ignores navigation to non-app URLs', async () => {
    const { service } = openHost();

    await expect(service.tryOpenUrl('https://example.com')).resolves.toBe(false);
    service.navigate('//example.com/path');
    // Host-side navigation is still allowed.
    await expect(service.tryOpenUrl('/adrs/abc')).resolves.toBe(true);

    expect(navigateByUrl).toHaveBeenCalledTimes(1);
    expect(navigateByUrl).toHaveBeenCalledWith('/adrs/abc');
  });
});
