import { Injectable } from '@angular/core';

export interface AttachmentInfo {
  filename: string;
  path: string;
  size: number;
  contentType: string;
  hash: string;
  inline: boolean;
  ref: string;
}

/** One attachment API failure with the HTTP status preserved. */
export class AttachmentError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
  }
}

/** Uploads, lists, replaces, renames, serves, and deletes ADR attachments. */
@Injectable({ providedIn: 'root' })
export class AttachmentService {
  async upload(adrUuid: string, file: File): Promise<AttachmentInfo> {
    const form = new FormData();
    form.append('file', file);
    const response = await fetch(this.collectionUrl(adrUuid), { method: 'POST', body: form });
    return this.readAttachment(response);
  }

  async list(adrUuid: string): Promise<AttachmentInfo[]> {
    const response = await fetch(this.collectionUrl(adrUuid));
    if (!response.ok) {
      throw new AttachmentError(`attachment list failed: ${response.status}`, response.status);
    }
    return (await response.json()) as AttachmentInfo[];
  }

  async fetchBytes(adrUuid: string, filename: string): Promise<Blob> {
    const response = await fetch(this.itemUrl(adrUuid, filename));
    if (!response.ok) {
      throw new AttachmentError(`attachment fetch failed: ${response.status}`, response.status);
    }
    return await response.blob();
  }

  async replace(adrUuid: string, filename: string, file: File, ifMatch?: string): Promise<AttachmentInfo> {
    const form = new FormData();
    form.append('file', file);
    const headers: Record<string, string> = {};
    if (ifMatch !== undefined) {
      headers['If-Match'] = `"${ifMatch}"`;
    }
    const response = await fetch(this.itemUrl(adrUuid, filename), { method: 'PUT', headers, body: form });
    return this.readAttachment(response);
  }

  async rename(adrUuid: string, filename: string, name: string): Promise<AttachmentInfo> {
    const response = await fetch(this.itemUrl(adrUuid, filename), {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name }),
    });
    return this.readAttachment(response);
  }

  async delete(adrUuid: string, filename: string): Promise<void> {
    const response = await fetch(this.itemUrl(adrUuid, filename), { method: 'DELETE' });
    if (!response.ok) {
      throw new AttachmentError(`attachment delete failed: ${response.status}`, response.status);
    }
  }

  private async readAttachment(response: Response): Promise<AttachmentInfo> {
    if (!response.ok) {
      throw new AttachmentError(`attachment request failed: ${response.status}`, response.status);
    }
    return (await response.json()) as AttachmentInfo;
  }

  private collectionUrl(adrUuid: string): string {
    return `/api/adrs/${encodeURIComponent(adrUuid)}/attachments`;
  }

  private itemUrl(adrUuid: string, filename: string): string {
    return `${this.collectionUrl(adrUuid)}/${encodeURIComponent(filename)}`;
  }
}
