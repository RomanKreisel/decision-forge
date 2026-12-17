import { Injectable, inject, resource, ResourceParamsStatus, signal, type ResourceRef } from '@angular/core';
import {
  getAdrTemplate,
  resetAdrTemplate,
  updateAdrTemplate,
  validateAdrTemplate,
} from './api/generated';
import type { AdrTemplate, Finding } from './model/adr.model';
import { AdrValidationRejectedError, PreconditionFailedError } from './errors';
import { LogService } from './log.service';
import { NetworkStatusService, isNetworkLevelError } from './network-status.service';
import { HTTP_BAD_REQUEST, HTTP_PRECONDITION_FAILED } from './http-status';
import { SettingsService } from './settings.service';

export interface AdrTemplateResource {
  template: AdrTemplate;
  etag: string;
}

@Injectable({ providedIn: 'root' })
export class AdrTemplateService {
  private readonly log = inject(LogService).getInstance('AdrTemplateService');
  private readonly settings = inject(SettingsService);
  private readonly networkStatus = inject(NetworkStatusService);
  private readonly selectedName = signal<string | undefined>(undefined);

  /** Selects the configured template the editor works on; empty means the primary. */
  select(name: string | undefined): void {
    this.selectedName.set(name === '' ? undefined : name);
    // Drop the previous template's value so the dialog cannot prefill with a
    // different template while the new one is loading.
    this.template.set(undefined);
    this.template.reload();
  }

  readonly template: ResourceRef<AdrTemplateResource | undefined> = resource({
    params: () => {
      if (!this.settings.loaded()) {
        throw ResourceParamsStatus.LOADING;
      }
      return { baseUrl: this.settings.apiBaseUrl(), name: this.selectedName() };
    },
    loader: async ({ params }) => {
      if (!params.baseUrl) {
        throw new Error('errors.adr.settingsNotLoaded');
      }
      try {
        const result = await getAdrTemplate({ query: params.name ? { name: params.name } : undefined });
        if (result.error || result.data === undefined) {
          throw new Error('errors.template.loadFailed', {
            cause: { status: result.response?.status },
          });
        }
        this.networkStatus.markReachable();
        return {
          template: result.data,
          etag: result.response?.headers.get('etag') ?? '',
        };
      } catch (err) {
        if (isNetworkLevelError(err)) {
          this.networkStatus.markUnreachable(err);
        }
        throw err;
      }
    },
  });

  async validateTemplate(content: string): Promise<Finding[]> {
    const result = await validateAdrTemplate({ body: { content } });
    if (result.error) {
      throw new Error('errors.template.validateFailed', {
        cause: { status: result.response?.status },
      });
    }
    return result.data ?? [];
  }

  async updateTemplate(content: string, etag: string): Promise<AdrTemplateResource> {
    const name = this.selectedName();
    const result = await updateAdrTemplate({
      headers: { 'If-Match': etag },
      query: name ? { name } : undefined,
      body: { content },
    });
    if (result.error || result.data === undefined) {
      if (result.response?.status === HTTP_PRECONDITION_FAILED) {
        throw new PreconditionFailedError();
      }
      if (result.response?.status === HTTP_BAD_REQUEST) {
        throw new AdrValidationRejectedError();
      }
      throw new Error('errors.template.updateFailed', {
        cause: { status: result.response?.status },
      });
    }
    this.log.info('Updated the ADR template');
    return {
      template: result.data,
      etag: result.response?.headers.get('etag') ?? '',
    };
  }

  async resetTemplate(): Promise<AdrTemplateResource> {
    const name = this.selectedName();
    const result = await resetAdrTemplate({ query: name ? { name } : undefined, headers: { 'X-Requested-With': 'dfcli' } });
    if (result.error || result.data === undefined) {
      throw new Error('errors.template.resetFailed', {
        cause: { status: result.response?.status },
      });
    }
    this.log.info('Reset the ADR template');
    return {
      template: result.data,
      etag: result.response?.headers.get('etag') ?? '',
    };
  }
}
