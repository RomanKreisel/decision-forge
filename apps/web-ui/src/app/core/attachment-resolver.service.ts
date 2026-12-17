import { Injectable, inject } from '@angular/core';
import { AttachmentService } from './attachment.service';

const ATTACHMENT_RE = /^(?:adr:\/\/attachment\/|attachments\/)([0-9a-fA-F-]{36})\/([^/\\]+)$/;

interface AttachmentParts {
  owner: string;
  name: string;
  relative: string;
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
 * same object URL. Object URLs are revoked when the renderer releases them.
 */
@Injectable({ providedIn: 'root' })
export class AttachmentResolverService {
  private readonly attachments = inject(AttachmentService);
  private readonly urls = new Map<string, string>();
  private readonly pending = new Map<string, Promise<string>>();

  /** Returns the cached object URL, or the input until hydration. */
  resolve(path: string): string {
    const parts = parseAttachment(path);
    if (parts === null) {
      return path;
    }
    return this.urls.get(parts.relative) ?? path;
  }

  /** Hydrates every unresolved attachment image below `root`. */
  async hydrate(root: ParentNode): Promise<void> {
    const images = Array.from(root.querySelectorAll<HTMLImageElement>('img[data-attachment]'));
    await Promise.all(
      images.map(async image => {
        const path = image.dataset['attachment'];
        if (path === undefined) {
          return;
        }
        const url = await this.ensure(path);
        if (url !== path) {
          image.src = url;
        }
      }),
    );
  }

  /** Returns an object URL for an attachment path, uploading nothing. */
  async ensure(path: string): Promise<string> {
    const parts = parseAttachment(path);
    if (parts === null) {
      return path;
    }
    const cached = this.urls.get(parts.relative);
    if (cached !== undefined) {
      return cached;
    }
    const pending = this.pending.get(parts.relative);
    if (pending !== undefined) {
      return pending;
    }
    const loading = this.attachments
      .fetchBytes(parts.owner, parts.name)
      .then(blob => {
        const url = URL.createObjectURL(blob);
        this.urls.set(parts.relative, url);
        return url;
      })
      .catch(() => path)
      .finally(() => {
        this.pending.delete(parts.relative);
      });
    this.pending.set(parts.relative, loading);
    return loading;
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

  /** Revokes every object URL this resolver created. */
  releaseAll(): void {
    for (const url of this.urls.values()) {
      URL.revokeObjectURL(url);
    }
    this.urls.clear();
    this.pending.clear();
  }
}
