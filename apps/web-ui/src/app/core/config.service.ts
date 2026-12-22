import { Injectable, computed, inject, resource, ResourceParamsStatus, type ResourceRef } from '@angular/core';
import { deleteAiKey, deleteWebSearchKey, getAiKeyStatus, getConfig, getWebSearchKeyStatus, listAiModels, setAiKey, setWebSearchKey, testAiProvider, updateConfig } from './api/generated';
import type { ErrorModel } from './api/generated';
import type { AIModelOption, AIModelRole, AiKeyStatus, AiTestResult, ProjectConfig, ProjectConfigUpdate, WebSearchKeyStatus } from './model/config.model';
import { ConfigValidationError, PreconditionFailedError } from './errors';
import { apiValidationDetail } from './api/transport';
import { LogService } from './log.service';
import { NetworkStatusService, isNetworkLevelError } from './network-status.service';
import { HTTP_PRECONDITION_FAILED, HTTP_UNPROCESSABLE_ENTITY } from './http-status';
import { SettingsService } from './settings.service';

export interface ConfigResource {
  config: ProjectConfig;
  etag: string;
}

function normalizeConfig(config: Omit<ProjectConfig, 'labels' | 'templates' | 'serverPrompts' | 'supportedAiProviders' | 'webSearchProviders' | 'webSearchProviderDescriptors' | 'aiProviderDescriptors'> & {
  labels: string[] | null;
  templates: ProjectConfig['templates'] | null;
  serverPrompts: ProjectConfig['serverPrompts'] | null;
  supportedAiProviders: string[] | null;
  webSearchProviders: string[] | null;
  webSearchProviderDescriptors?: ProjectConfig['webSearchProviderDescriptors'] | null;
  aiProviderDefaults?: ProjectConfig['aiProviderDefaults'] | null;
  aiProviderDescriptors?: ProjectConfig['aiProviderDescriptors'] | null;
}): ProjectConfig {
  return {
    ...config,
    labels: config.labels ?? [],
    templates: config.templates ?? [],
    serverPrompts: config.serverPrompts ?? [],
    supportedAiProviders: config.supportedAiProviders ?? [],
    webSearchProviders: config.webSearchProviders ?? [],
    webSearchProviderDescriptors: config.webSearchProviderDescriptors ?? [],
    aiProviderDefaults: config.aiProviderDefaults ?? {},
    aiProviderDescriptors: config.aiProviderDescriptors ?? [],
  };
}

function validationMessage(error: ErrorModel | undefined): string | undefined {
  const detail = apiValidationDetail(error);
  return detail === '' ? undefined : detail;
}

@Injectable({ providedIn: 'root' })
export class ConfigService {
  private readonly log = inject(LogService).getInstance('ConfigService');
  private readonly settings = inject(SettingsService);
  private readonly networkStatus = inject(NetworkStatusService);

  readonly config: ResourceRef<ConfigResource | undefined> = resource({
    params: () => {
      if (!this.settings.loaded()) {
        throw ResourceParamsStatus.LOADING;
      }
      return { baseUrl: this.settings.apiBaseUrl() };
    },
    loader: async ({ params }) => {
      if (!params.baseUrl) {
        throw new Error('errors.adr.settingsNotLoaded');
      }
      try {
        const result = await getConfig();
        if (result.error || result.data === undefined) {
          const detail = result.response?.status === HTTP_UNPROCESSABLE_ENTITY ? validationMessage(result.error) : undefined;
          if (detail) {
            throw new Error(detail, { cause: { status: HTTP_UNPROCESSABLE_ENTITY } });
          }
          throw new Error('errors.config.loadFailed', {
            cause: { status: result.response?.status },
          });
        }
        this.networkStatus.markReachable();
        return {
          config: normalizeConfig(result.data),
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

  readonly keyStatus: ResourceRef<AiKeyStatus | undefined> = resource({
    params: () => {
      if (!this.settings.loaded()) {
        throw ResourceParamsStatus.LOADING;
      }
      return { baseUrl: this.settings.apiBaseUrl() };
    },
    loader: async ({ params }) => {
      if (!params.baseUrl) {
        throw new Error('errors.adr.settingsNotLoaded');
      }
      try {
        const result = await getAiKeyStatus();
        if (result.error || result.data === undefined) {
          throw new Error('errors.config.keyStatusFailed', {
            cause: { status: result.response?.status },
          });
        }
        this.networkStatus.markReachable();
        return result.data;
      } catch (err) {
        if (isNetworkLevelError(err)) {
          this.networkStatus.markUnreachable(err);
        }
        throw err;
      }
    },
  });

  readonly webSearchKeyStatus: ResourceRef<WebSearchKeyStatus | undefined> = resource({
    params: () => {
      if (!this.settings.loaded()) {
        throw ResourceParamsStatus.LOADING;
      }
      return { baseUrl: this.settings.apiBaseUrl() };
    },
    loader: async ({ params }) => {
      if (!params.baseUrl) {
        throw new Error('errors.adr.settingsNotLoaded');
      }
      try {
        const result = await getWebSearchKeyStatus();
        if (result.error || result.data === undefined) {
          throw new Error('errors.config.keyStatusFailed', {
            cause: { status: result.response?.status },
          });
        }
        this.networkStatus.markReachable();
        return result.data;
      } catch (err) {
        if (isNetworkLevelError(err)) {
          this.networkStatus.markUnreachable(err);
        }
        throw err;
      }
    },
  });

  /**
   * Display-safe snapshots. `ResourceRef.value()` throws while its resource is
   * in the error state, so consumers that only ask "is AI configured?" must use
   * these guarded reads instead; otherwise one failed request breaks the render
   * of every view that reads them.
   */
  readonly currentConfigResource = computed(() => (this.config.hasValue() ? this.config.value() : undefined));
  readonly currentConfig = computed(() => this.currentConfigResource()?.config);
  readonly currentKeyStatus = computed(() => (this.keyStatus.hasValue() ? this.keyStatus.value() : undefined));

  async updateConfig(payload: ProjectConfigUpdate, etag: string): Promise<ConfigResource> {
    const current = this.currentConfig();
    const result = await updateConfig({
      headers: { 'If-Match': etag },
      body: {
        adrDir: payload.adrDir,
        attachments: payload.attachments,
        labels: payload.labels,
        templates: payload.templates,
        aiProvider: payload.aiProvider,
        aiOpencodePlan: payload.aiOpencodePlan ?? current?.aiOpencodePlan ?? 'go',
        aiKeyScope: payload.aiKeyScope ?? current?.aiKeyScope ?? 'global',
        aiEnabled: payload.aiEnabled,
        watcherEnabled: payload.watcherEnabled,
        sidecarAutoUpdate: payload.sidecarAutoUpdate,
        aiAutoKeepOldestChanges: payload.aiAutoKeepOldestChanges,
        modelValidation: payload.modelValidation,
        aiEmbeddingModel: payload.aiEmbeddingModel,
        aiChatModel: payload.aiChatModel,
        aiSummaryModel: payload.aiSummaryModel,
        aiChatSystemPrompt: payload.aiChatSystemPrompt,
        aiSearchModel: payload.aiSearchModel ?? current?.aiSearchModel ?? '',
        aiSearchPrompt: payload.aiSearchPrompt ?? current?.aiSearchPrompt ?? '',
        aiSearchAnswerPrompt: payload.aiSearchAnswerPrompt ?? current?.aiSearchAnswerPrompt ?? '',
        aiCostCapUsd: payload.aiCostCapUsd,
        aiRunTimeoutSeconds: payload.aiRunTimeoutSeconds,
        aiWebSearchProvider: payload.aiWebSearchProvider,
      },
    });
    if (result.error || result.data === undefined) {
      if (result.response?.status === HTTP_PRECONDITION_FAILED) {
        throw new PreconditionFailedError();
      }
      if (result.response?.status === HTTP_UNPROCESSABLE_ENTITY) {
        throw new ConfigValidationError(validationMessage(result.error));
      }
      throw new Error('errors.config.updateFailed', {
        cause: { status: result.response?.status },
      });
    }
    this.networkStatus.markReachable();
    this.keyStatus.reload();
    this.log.info('Updated the project configuration');
    return {
      config: normalizeConfig(result.data),
      etag: result.response?.headers.get('etag') ?? '',
    };
  }

  /**
   * Lists role-compatible models. Settings passes the staged provider/plan so
   * the picker shows the new provider's catalog before the change is saved.
   */
  async listAiModels(role: AIModelRole, options?: { provider?: string; plan?: string }): Promise<AIModelOption[]> {
    const result = await listAiModels({
      query: {
        role,
        provider: options?.provider,
        plan: options?.plan,
      },
    });
    if (result.error || result.data === undefined) {
      throw new Error('errors.config.modelCatalogFailed', {
        cause: { status: result.response?.status },
      });
    }
    return result.data ?? [];
  }

  async testAiProvider(mode: 'credentials' | 'completion'): Promise<AiTestResult> {
    const result = await testAiProvider({ body: { mode } });
    if (result.error || result.data === undefined) {
      throw new Error('errors.config.testFailed', {
        cause: { status: result.response?.status },
      });
    }
    this.networkStatus.markReachable();
    return result.data;
  }

  /** Reads the key status for one provider/scope account (staged or saved). */
  async loadKeyStatus(provider: string, scope?: string): Promise<AiKeyStatus> {
    const query = provider
      ? { provider, ...(scope ? { scope } : {}) }
      : scope ? { scope } : undefined;
    const result = await getAiKeyStatus({ query });
    if (result.error || result.data === undefined) {
      throw new Error('errors.config.keyStatusFailed', {
        cause: { status: result.response?.status },
      });
    }
    this.networkStatus.markReachable();
    return result.data;
  }

  async setAiKey(apiKey: string, provider?: string, scope?: string): Promise<AiKeyStatus> {
    const result = await setAiKey({
      body: { apiKey, ...(provider ? { provider } : {}), ...(scope ? { scope } : {}) },
    });
    if (result.error || result.data === undefined) {
      if (result.response?.status === HTTP_UNPROCESSABLE_ENTITY) {
        throw new ConfigValidationError(validationMessage(result.error));
      }
      throw new Error('errors.config.keyUpdateFailed', {
        cause: { status: result.response?.status },
      });
    }
    this.networkStatus.markReachable();
    this.keyStatus.reload();
    this.log.info('Stored the provider API key');
    return result.data;
  }

  async deleteAiKey(provider?: string, scope?: string): Promise<AiKeyStatus> {
    const query = provider
      ? { provider, ...(scope ? { scope } : {}) }
      : scope ? { scope } : undefined;
    const result = await deleteAiKey({ query });
    if (result.error || result.data === undefined) {
      throw new Error('errors.config.keyUpdateFailed', {
        cause: { status: result.response?.status },
      });
    }
    this.networkStatus.markReachable();
    this.keyStatus.reload();
    this.log.info('Removed the provider API key');
    return result.data;
  }

  async setWebSearchKey(apiKey: string): Promise<WebSearchKeyStatus> {
    const result = await setWebSearchKey({ body: { apiKey } });
    if (result.error || result.data === undefined) {
      if (result.response?.status === HTTP_UNPROCESSABLE_ENTITY) {
        throw new ConfigValidationError(validationMessage(result.error));
      }
      throw new Error('errors.config.keyUpdateFailed', {
        cause: { status: result.response?.status },
      });
    }
    this.networkStatus.markReachable();
    this.webSearchKeyStatus.reload();
    this.log.info('Stored the web-search provider API key');
    return result.data;
  }

  async deleteWebSearchKey(): Promise<WebSearchKeyStatus> {
    const result = await deleteWebSearchKey();
    if (result.error || result.data === undefined) {
      throw new Error('errors.config.keyUpdateFailed', {
        cause: { status: result.response?.status },
      });
    }
    this.networkStatus.markReachable();
    this.webSearchKeyStatus.reload();
    this.log.info('Removed the web-search provider API key');
    return result.data;
  }
}
