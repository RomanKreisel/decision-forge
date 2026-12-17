import { Injectable, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { firstValueFrom } from 'rxjs';
import { LogService } from './log.service';

export interface AdrPreviewResponse {
  preview: string;
}

/**
 * Short AI preview for the single-ADR reading surface. The server caches the
 * generated preview in the same disposable sidecar store as list summaries, so
 * the client deliberately does not add a second, staleness-prone cache.
 */
@Injectable({ providedIn: 'root' })
export class AdrPreviewService {
  private readonly http = inject(HttpClient);
  private readonly log = inject(LogService).getInstance('AdrPreviewService');

  async preview(adrUuid: string): Promise<string> {
    try {
      const body = await firstValueFrom(
        this.http.get<AdrPreviewResponse>(`/api/adrs/${encodeURIComponent(adrUuid)}/preview`),
      );
      return typeof body?.preview === 'string' ? body.preview : '';
    } catch (err) {
      this.log.debug('loading ADR preview failed', err);
      throw err;
    }
  }
}
