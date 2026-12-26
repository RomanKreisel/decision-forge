import { Injectable, effect, inject, resource, untracked, ResourceParamsStatus, type Signal, type ResourceRef } from '@angular/core';
import { createAdr, getAdr, listAdrs, suggestAdrLabels, updateAdr, validateAdr, validateAdrEdit } from './api/generated';
import type {
  AdrListItem,
  AdrDetail,
  AdrCreatePayload,
  AdrUpdatePayload,
  Finding,
  LabelSuggestionBody,
  LabelSuggestionResultBody,
} from './model/adr.model';
import { AdrSchemaRejectedError, AdrValidationRejectedError, PreconditionFailedError } from './errors';
import { apiValidationDetail } from './api/transport';
import { LogService } from './log.service';
import { SettingsService } from './settings.service';
import { NetworkStatusService, isNetworkLevelError } from './network-status.service';
import { DataRefreshService } from './data-refresh.service';
import { HTTP_BAD_REQUEST, HTTP_PRECONDITION_FAILED, HTTP_UNPROCESSABLE_ENTITY } from './http-status';

export interface AdrDetailResource {
  detail: AdrDetail;
  etag: string;
}

export abstract class AdrService {
  abstract readonly adrs: ResourceRef<AdrListItem[]>;
  abstract getAdrResource(adrUuid: Signal<string>): ResourceRef<AdrDetailResource | undefined>;
  abstract createAdr(payload: AdrCreatePayload): Promise<AdrDetailResource>;
  abstract updateAdr(adrUuid: string, payload: AdrUpdatePayload, etag: string): Promise<AdrDetailResource>;
  abstract fetchAdr(adrUuid: string): Promise<AdrDetailResource>;
  abstract validateAdr(payload: AdrCreatePayload): Promise<Finding[]>;
  abstract validateAdrEdit(adrUuid: string, payload: AdrCreatePayload): Promise<Finding[]>;
  abstract suggestLabels(body: LabelSuggestionBody): Promise<LabelSuggestionResultBody>;
}

@Injectable({ providedIn: 'root' })
export class AdrServiceImpl extends AdrService {
  private readonly log: ReturnType<LogService['getInstance']>;
  private readonly settings = inject(SettingsService);
  private readonly networkStatus = inject(NetworkStatusService);
  private readonly refresh = inject(DataRefreshService);

  readonly adrs = resource({
    params: () => {
      if (!this.settings.loaded()) {
        throw ResourceParamsStatus.LOADING;
      }
      return { baseUrl: this.settings.apiBaseUrl() };
    },
    defaultValue: [] as AdrListItem[],
    loader: async ({ params }) => {
      if (!params.baseUrl) {
        return [] as AdrListItem[];
      }
      try {
        const result = await listAdrs();
        if (result.error) {
          throw new Error('errors.adr.loadFailed', {
            cause: { status: result.response?.status },
          });
        }
        this.networkStatus.markReachable();
        return result.data?.items ?? [];
      } catch (err) {
        if (isNetworkLevelError(err)) {
          this.networkStatus.markUnreachable(err);
        }
        throw err;
      }
    },
  });

  constructor() {
    super();
    const logService = inject(LogService);
    this.log = logService.getInstance('AdrService');

    // Reload on corpus changes through `reload()` instead of a params
    // revision: changing params clears the resource value while loading,
    // briefly unmounting the list rows during a background refresh.
    let lastRevision = untracked(() => this.refresh.corpusRevision());
    let pendingReload = false;
    effect(() => {
      const revision = this.refresh.corpusRevision();
      if (revision === lastRevision) {
        return;
      }
      lastRevision = revision;
      pendingReload = true;
      untracked(() => {
        if (this.adrs.reload()) {
          pendingReload = false;
        }
      });
    });
    effect(() => {
      if (!pendingReload || this.adrs.isLoading()) {
        return;
      }
      untracked(() => {
        if (this.adrs.reload()) {
          pendingReload = false;
        }
      });
    });
  }

  getAdrResource(adrUuid: Signal<string>): ResourceRef<AdrDetailResource | undefined> {
    return resource({
      params: () => {
        if (!this.settings.loaded()) {
          throw ResourceParamsStatus.LOADING;
        }
        return { adrUuid: adrUuid(), baseUrl: this.settings.apiBaseUrl(), revision: this.refresh.corpusRevision() };
      },
      loader: async ({ params }) => {
        if (!params.baseUrl) {
          throw new Error('errors.adr.settingsNotLoaded', {
            cause: { adrUuid: params.adrUuid },
          });
        }
        if (!params.adrUuid) {
          return undefined;
        }
        try {
          const result = await getAdr({ path: { adrUuid: params.adrUuid } });
          if (result.error || result.data === undefined) {
            throw new Error('errors.adr.loadDetailFailed', {
              cause: { adrUuid: params.adrUuid, status: result.response?.status },
            });
          }
          this.networkStatus.markReachable();
          return {
            detail: result.data,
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
  }

  async createAdr(payload: AdrCreatePayload): Promise<AdrDetailResource> {
    const result = await createAdr({ body: payload });
    if (result.error || result.data === undefined) {
      if (result.response?.status === HTTP_BAD_REQUEST) {
        throw new AdrValidationRejectedError();
      }
      if (result.response?.status === HTTP_UNPROCESSABLE_ENTITY) {
        throw new AdrSchemaRejectedError(apiValidationDetail(result.error));
      }
      throw new Error('errors.adr.createFailed', {
        cause: { status: result.response?.status },
      });
    }
    this.log.info(`Created ADR ${payload.id}`);
    return {
      detail: result.data,
      etag: result.response?.headers.get('etag') ?? '',
    };
  }

  /** Reads the current server copy (detail + ETag) without touching the form. */
  async fetchAdr(adrUuid: string): Promise<AdrDetailResource> {
    const result = await getAdr({ path: { adrUuid } });
    if (result.error || result.data === undefined) {
      throw new Error('errors.adr.loadDetailFailed', {
        cause: { adrUuid, status: result.response?.status },
      });
    }
    this.networkStatus.markReachable();
    return { detail: result.data, etag: result.response?.headers.get('etag') ?? '' };
  }

  async updateAdr(adrUuid: string, payload: AdrUpdatePayload, etag: string): Promise<AdrDetailResource> {    const result = await updateAdr({
      path: { adrUuid },
      headers: { 'If-Match': etag },
      body: payload,
    });
    if (result.error || result.data === undefined) {
      if (result.response?.status === HTTP_PRECONDITION_FAILED) {
        throw new PreconditionFailedError();
      }
      if (result.response?.status === HTTP_BAD_REQUEST) {
        throw new AdrValidationRejectedError();
      }
      if (result.response?.status === HTTP_UNPROCESSABLE_ENTITY) {
        throw new AdrSchemaRejectedError(apiValidationDetail(result.error));
      }
      throw new Error('errors.adr.updateFailed', {
        cause: { adrUuid, status: result.response?.status },
      });
    }
    this.log.info(`Updated ADR ${adrUuid}`);
    return {
      detail: result.data,
      etag: result.response?.headers.get('etag') ?? '',
    };
  }

  async validateAdr(payload: AdrCreatePayload): Promise<Finding[]> {
    const result = await validateAdr({ body: payload });
    if (result.error) {
      if (result.response?.status === HTTP_UNPROCESSABLE_ENTITY) {
        throw new AdrSchemaRejectedError(apiValidationDetail(result.error));
      }
      throw new Error('errors.adr.validateFailed', {
        cause: { status: result.response?.status },
      });
    }
    return result.data ?? [];
  }

  async validateAdrEdit(adrUuid: string, payload: AdrCreatePayload): Promise<Finding[]> {
    const result = await validateAdrEdit({ path: { adrUuid }, body: payload });
    if (result.error) {
      if (result.response?.status === HTTP_UNPROCESSABLE_ENTITY) {
        throw new AdrSchemaRejectedError(apiValidationDetail(result.error));
      }
      throw new Error('errors.adr.validateFailed', {
        cause: { adrUuid, status: result.response?.status },
      });
    }
    return result.data ?? [];
  }

  async suggestLabels(body: LabelSuggestionBody): Promise<LabelSuggestionResultBody> {
    const result = await suggestAdrLabels({ body });
    if (result.error || result.data === undefined) {
      throw new Error('errors.adr.labelSuggestionFailed', {
        cause: { status: result.response?.status },
      });
    }
    return result.data;
  }
}
