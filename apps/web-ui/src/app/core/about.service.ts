import { Injectable, inject } from '@angular/core';
import { getAbout, type AboutBody } from './api/generated';
import { LogService } from './log.service';

/** Loads the version, license and third-party notices shown in the About dialog. */
@Injectable({ providedIn: 'root' })
export class AboutService {
  private readonly log = inject(LogService).getInstance('AboutService');

  async load(): Promise<AboutBody | undefined> {
    try {
      const result = await getAbout();
      if (result.error || result.data === undefined) {
        this.log.warn('Loading about information failed', result.error);
        return undefined;
      }
      return result.data;
    } catch (err) {
      this.log.warn('Loading about information failed', err);
      return undefined;
    }
  }
}
