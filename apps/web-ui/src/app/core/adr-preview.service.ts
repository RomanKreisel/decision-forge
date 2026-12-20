import { Injectable, inject } from '@angular/core';
import { getAdrPreview } from './api/generated';
import { apiErrorDetail } from './api/transport';
import { LogService } from './log.service';

/**
 * Short AI preview for the single-ADR reading surface. The server caches the
 * generated preview in the same disposable sidecar store as list summaries, so
 * the client deliberately does not add a second, staleness-prone cache.
 */
@Injectable({ providedIn: 'root' })
export class AdrPreviewService {
  private readonly log = inject(LogService).getInstance('AdrPreviewService');

  async preview(adrUuid: string): Promise<string> {
    try {
      const result = await getAdrPreview({ path: { adrUuid } });
      if (result.error || result.data === undefined) {
        const detail = apiErrorDetail(result.error, result.response?.status);
        throw new Error(detail === '' ? 'unknown error' : detail, {
          cause: { status: result.response?.status },
        });
      }
      return result.data.preview;
    } catch (err) {
      this.log.debug('loading ADR preview failed', err);
      throw err;
    }
  }
}
