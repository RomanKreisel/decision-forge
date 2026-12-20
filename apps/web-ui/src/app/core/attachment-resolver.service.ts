import { Injectable, inject } from '@angular/core';
import { AttachmentService } from './attachment.service';

const ATTACHMENT_RE = /^(?:adr:\/\/attachment\/|attachments\/)([0-9a-fA-F-]{36})\/([^/\\]+)$/;

interface AttachmentParts {
  owner: string;
  name: string;
  relative: string;
}

interface ScopeState {
  keys: Set<string>;
  released: boolean;
}

/** One live view's handle to the shared attachment object-URL cache. */
export interface AttachmentResolverScope {
  /** Returns an object URL for an attachment path, uploading nothing. */
  ensure(path: string): Promise<string>;
  /** Hydrates every unresolved attachment image below `root`. */
  hydrate(root: ParentNode): Promise<void>;
  /** Releases this view's references; URLs still used by other views survive. */
  release(): void;
}

function parseAttachment(path: string): AttachmentParts | null {
  let value = path.trim();
  const suffix = value.search(/[?#]/);
  if (suffix >= 0) {
    value = value.slice(0, suffix);
  }
  const match = ATTACHMENT_RE.exec(value);
  if (match === null) {
    return null;
  }
  const owner = match[1] ?? '';
  const name = match[2] ?? '';
  return { owner, name, relative: `attachments/${owner}/${name}` };
}

/**
 * Resolves attachment paths to object URLs and downloads. The stored Markdown
 * keeps `attachments/<adr-uuid>/<name>`; the API may hand the renderer the
 * canonical `adr://attachment/<adr-uuid>/<name>` form. Both normalize to the
 * same object URL. Each live Markdown view owns a scope; the last scope to
 * release a URL revokes it, so one destroyed view never breaks another.
 */
@Injectable({ providedIn: 'root' })
export class AttachmentResolverService {
  private readonly attachments = inject(AttachmentService);
  private readonly urls = new Map<string, string>();
  private readonly pending = new Map<string, Promise<string>>();
  private readonly holders = new Map<string, Set<ScopeState>>();

  /** Creates a lifecycle scope for one live Markdown view. */
  createScope(): AttachmentResolverScope {
    const state: ScopeState = { keys: new Set<string>(), released: false };
    return {
      ensure: (path) => this.ensureInScope(state, path),
      hydrate: (root) => this.hydrateInScope(state, root),
      release: () => this.releaseScope(state),
    };
  }

  /** Returns the cached object URL, or the input until hydration. */
  resolve(path: string): string {
    const parts = parseAttachment(path);
    if (parts === null) {
      return path;
    }
    return this.urls.get(parts.relative) ?? path;
  }

  /** Returns an object URL for an attachment path, uploading nothing. */
  async ensure(path: string): Promise<string> {
    const parts = parseAttachment(path);
    if (parts === null) {
      return path;
    }
    return this.load(parts.relative, parts.owner, parts.name, path);
  }

  /** Fetches an attachment and triggers a browser download. */
  async download(path: string): Promise<void> {
    const parts = parseAttachment(path);
    if (parts === null) {
      return;
    }
    const blob = await this.attachments.fetchBytes(parts.owner, parts.name);
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement('a');
    anchor.href = url;
    anchor.download = parts.name;
    anchor.rel = 'noopener';
    document.body.append(anchor);
    anchor.click();
    anchor.remove();
    URL.revokeObjectURL(url);
  }

  private async hydrateInScope(state: ScopeState, root: ParentNode): Promise<void> {
    const images = Array.from(root.querySelectorAll<HTMLImageElement>('img[data-attachment]'));
    await Promise.all(
      images.map(async image => {
        const path = image.dataset['attachment'];
        if (path === undefined) {
          return;
        }
        const url = await this.ensureInScope(state, path);
        if (url !== path) {
          image.src = url;
        }
      }),
    );
  }

  private ensureInScope(state: ScopeState, path: string): Promise<string> {
    const parts = parseAttachment(path);
    if (parts === null || state.released) {
      return Promise.resolve(path);
    }
    this.hold(state, parts.relative);
    return this.load(parts.relative, parts.owner, parts.name, path);
  }

  private hold(state: ScopeState, relative: string): void {
    state.keys.add(relative);
    let holders = this.holders.get(relative);
    if (holders === undefined) {
      holders = new Set<ScopeState>();
      this.holders.set(relative, holders);
    }
    holders.add(state);
  }

  private load(relative: string, owner: string, name: string, originalPath: string): Promise<string> {
    const cached = this.urls.get(relative);
    if (cached !== undefined) {
      return Promise.resolve(cached);
    }
    const pending = this.pending.get(relative);
    if (pending !== undefined) {
      return pending;
    }
    const loading = this.attachments
      .fetchBytes(owner, name)
      .then(blob => {
        const url = URL.createObjectURL(blob);
        if ((this.holders.get(relative)?.size ?? 0) > 0) {
          this.urls.set(relative, url);
          return url;
        }
        URL.revokeObjectURL(url);
        return originalPath;
      })
      .catch(() => originalPath)
      .finally(() => {
        this.pending.delete(relative);
      });
    this.pending.set(relative, loading);
    return loading;
  }

  private releaseScope(state: ScopeState): void {
    if (state.released) {
      return;
    }
    state.released = true;
    for (const relative of state.keys) {
      const holders = this.holders.get(relative);
      holders?.delete(state);
      if (holders === undefined || holders.size === 0) {
        this.holders.delete(relative);
        const url = this.urls.get(relative);
        if (url !== undefined) {
          URL.revokeObjectURL(url);
          this.urls.delete(relative);
        }
      }
    }
    state.keys.clear();
  }
}
