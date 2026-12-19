import { Injectable, inject } from '@angular/core';
import {
  deleteAdrAttachment,
  listAdrAttachments,
  renameAdrAttachment,
} from './api/generated';
import type { AttachmentBody } from './api/generated';
import { ApiTransportService } from './api-transport.service';
import { apiErrorDetail, readApiError } from './api/transport';

export type AttachmentInfo = AttachmentBody;

/** One attachment API failure with the HTTP status preserved. */
export class AttachmentError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
  }
}

interface GeneratedResult {
  error?: unknown;
  response?: Response;
}

/** Uploads, lists, replaces, renames, serves, and deletes ADR attachments. */
@Injectable({ providedIn: 'root' })
export class AttachmentService {
  private readonly transport = inject(ApiTransportService);

  async upload(adrUuid: string, file: File): Promise<AttachmentInfo> {
    const form = new FormData();
    form.append('file', file);
    const response = await this.transport.fetch(this.collectionUrl(adrUuid), { method: 'POST', body: form });
    return this.readAttachment(response);
  }

  async list(adrUuid: string): Promise<AttachmentInfo[]> {
    const result = await listAdrAttachments({ path: { adrUuid } });
    if (result.error || result.data === undefined) {
      throw this.errorFromResult('attachment list', result);
    }
    return result.data ?? [];
  }

  async fetchBytes(adrUuid: string, filename: string): Promise<Blob> {
    const response = await this.transport.fetch(this.itemUrl(adrUuid, filename));
    if (!response.ok) {
      throw await this.errorFromResponse('attachment fetch', response);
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
    const response = await this.transport.fetch(this.itemUrl(adrUuid, filename), {
      method: 'PUT',
      headers,
      body: form,
    });
    return this.readAttachment(response);
  }

  async rename(adrUuid: string, filename: string, name: string): Promise<AttachmentInfo> {
    const result = await renameAdrAttachment({
      path: { adrUuid, filename },
      body: { name },
    });
    if (result.error || result.data === undefined) {
      throw this.errorFromResult('attachment rename', result);
    }
    return result.data;
  }

  async delete(adrUuid: string, filename: string): Promise<void> {
    const result = await deleteAdrAttachment({ path: { adrUuid, filename } });
    if (result.error) {
      throw this.errorFromResult('attachment delete', result);
    }
  }

  private async readAttachment(response: Response): Promise<AttachmentInfo> {
    if (!response.ok) {
      throw await this.errorFromResponse('attachment request', response);
    }
    return (await response.json()) as AttachmentInfo;
  }

  private errorFromResult(action: string, result: GeneratedResult): AttachmentError {
    const status = result.response?.status ?? 0;
    const detail = apiErrorDetail(result.error, status);
    return new AttachmentError(detail === '' ? `${action} failed: ${status}` : detail, status);
  }

  private async errorFromResponse(action: string, response: Response): Promise<AttachmentError> {
    const info = await readApiError(response);
    const detail = info.detail ?? info.message;
    return new AttachmentError(
      detail ?? `${action} failed: ${response.status}`,
      response.status,
    );
  }

  private collectionUrl(adrUuid: string): string {
    return `/api/adrs/${encodeURIComponent(adrUuid)}/attachments`;
  }

  private itemUrl(adrUuid: string, filename: string): string {
    return `${this.collectionUrl(adrUuid)}/${encodeURIComponent(filename)}`;
  }
}
