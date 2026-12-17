import { Injectable, signal } from '@angular/core';

/**
 * Shared bridge between the open editor and the chat:
 *
 * - the editor publishes whether its form is dirty and, if so, which ADR it
 *   owns, so the chat can send `dirtyAdrId` with a run;
 * - the chat can ask the form to save in place ("Save and retry") without
 *   navigating away;
 * - `ui.open` can ask whether the current route is allowed to deactivate.
 */
@Injectable({ providedIn: 'root' })
export class EditorStateService {
  private readonly dirty = signal(false);
  private readonly dirtyId = signal<string | null>(null);
  private saveHandler: (() => Promise<boolean>) | null = null;

  /** True while the open editor form has unsaved changes. */
  readonly hasDirtyForm = this.dirty.asReadonly();
  /** The open ADR UUID when it has unsaved changes, otherwise null. */
  readonly dirtyAdrId = this.dirtyId.asReadonly();

  /** Called by the editor whenever its dirty state changes. */
  publish(adrId: string, dirty: boolean): void {
    this.dirty.set(dirty);
    this.dirtyId.set(dirty && adrId !== '' ? adrId : null);
  }

  /** The editor left; clear the state it published. */
  release(): void {
    this.dirty.set(false);
    this.dirtyId.set(null);
  }

  /** Registers the form's in-place save (no navigation). */
  registerSaveHandler(handler: () => Promise<boolean>): void {
    this.saveHandler = handler;
  }

  unregisterSaveHandler(): void {
    this.saveHandler = null;
  }

  /** Saves the open form in place; false when no editor can save. */
  async saveForChat(): Promise<boolean> {
    if (this.saveHandler === null) {
      return false;
    }
    return this.saveHandler();
  }
}
