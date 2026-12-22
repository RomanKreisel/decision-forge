import { describe, expect, it, vi } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { EditorStateService } from './editor-state.service';

describe('EditorStateService', () => {
  function create(): EditorStateService {
    TestBed.configureTestingModule({});
    return TestBed.inject(EditorStateService);
  }

  it('starts clean and cannot save without an editor', async () => {
    const service = create();
    expect(service.hasDirtyForm()).toBe(false);
    expect(service.dirtyAdrId()).toBeNull();
    await expect(service.saveForChat()).resolves.toBe(false);
  });

  it('publishes the dirty state together with the edited ADR id', () => {
    const service = create();

    service.publish('adr-1', true);
    expect(service.hasDirtyForm()).toBe(true);
    expect(service.dirtyAdrId()).toBe('adr-1');

    service.publish('adr-1', false);
    expect(service.hasDirtyForm()).toBe(false);
    expect(service.dirtyAdrId()).toBeNull();
  });

  it('keeps the form marked dirty without an id for an unsaved new ADR', () => {
    const service = create();

    service.publish('', true);

    expect(service.hasDirtyForm()).toBe(true);
    expect(service.dirtyAdrId()).toBeNull();
  });

  it('clears the published state when the editor leaves', () => {
    const service = create();
    service.publish('adr-1', true);

    service.release();

    expect(service.hasDirtyForm()).toBe(false);
    expect(service.dirtyAdrId()).toBeNull();
  });

  it('delegates saveForChat to the registered handler and handles removal', async () => {
    const service = create();
    const handler = vi.fn(async () => true);

    service.registerSaveHandler(handler);
    await expect(service.saveForChat()).resolves.toBe(true);
    expect(handler).toHaveBeenCalledTimes(1);

    service.unregisterSaveHandler();
    await expect(service.saveForChat()).resolves.toBe(false);
  });

  it('returns the handler result when saving the form fails', async () => {
    const service = create();
    service.registerSaveHandler(async () => false);

    await expect(service.saveForChat()).resolves.toBe(false);
  });
});
