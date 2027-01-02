import type { AiKeyStatusBody, AiModelBody, AiPromptBody, AiProviderDescriptorBody, AiTestResultBody, ConfigBody, ConfigTemplateRefBody, WebSearchKeyStatusBody, WebSearchProviderDescriptorBody } from '../api/generated';

export type ProjectConfigTemplate = ConfigTemplateRefBody;
export type AiProviderDescriptor = AiProviderDescriptorBody;
export type WebSearchProviderDescriptor = WebSearchProviderDescriptorBody;

/** The project configuration as loaded from the API, with list fields normalized. */
export type ProjectConfig = Omit<
  ConfigBody,
  | 'templates'
  | 'serverPrompts'
  | 'supportedAiProviders'
  | 'webSearchProviders'
  | 'webSearchProviderDescriptors'
  | 'aiProvider'
  | 'aiOpencodePlan'
  | 'aiKeyScope'
  | 'aiProviderDefaults'
  | 'aiProviderDescriptors'
  | 'projectId'
> & {
  aiProvider: string;
  aiOpencodePlan?: string;
  aiKeyScope?: 'global' | 'project';
  aiProviderDefaults?: Record<string, AiProviderDefaults>;
  aiProviderDescriptors: AiProviderDescriptor[];
  projectId?: string;
  labels: string[];
  templates: ProjectConfigTemplate[];
  serverPrompts: AiPromptBody[];
  supportedAiProviders: string[];
  webSearchProviders: string[];
  webSearchProviderDescriptors: WebSearchProviderDescriptor[];
};

/** Whether the configured provider needs no API key (local Ollama or fake). */
export function providerIsKeyless(config: ProjectConfig | undefined): boolean {
  if (config === undefined) {
    return false;
  }
  return (config.aiProviderDescriptors ?? []).find(descriptor => descriptor.id === config.aiProvider)?.keyless === true;
}

/**
 * Whether the configured provider exposes a live model catalog. Descriptors
 * without the server flag predate keyless catalogs, so only keyless ones lack one.
 */
export function providerHasCatalog(config: ProjectConfig | undefined): boolean {
  if (config === undefined) {
    return false;
  }
  const descriptor = (config.aiProviderDescriptors ?? []).find(candidate => candidate.id === config.aiProvider);
  return descriptor?.hasCatalog ?? descriptor?.keyless !== true;
}

/** Read-only model defaults for one provider. */
export interface AiProviderDefaults {
  chatModel: string;
  summaryModel: string;
  searchModel: string;
  embeddingModel: string;
}

/** The editable subset sent back to `PUT /api/config`. */
export interface ProjectConfigUpdate {
  adrDir: string;
  attachments: { maxFileBytes: number };
  labels: string[];
  templates: ProjectConfigTemplate[];
  aiProvider: string;
  aiOpencodePlan?: string;
  aiBaseUrl?: string;
  aiKeyScope?: 'global' | 'project';
  aiEnabled: boolean;
  watcherEnabled?: boolean | null;
  sidecarAutoUpdate?: boolean;
  aiAutoKeepOldestChanges?: boolean;
  /** `changed` validates only changed model roles; empty/all validates every role. */
  modelValidation?: 'all' | 'changed';
  aiEmbeddingModel: string;
  aiChatModel: string;
  aiSummaryModel: string;
  aiChatSystemPrompt: string;
  aiSearchModel?: string;
  aiSearchPrompt?: string;
  aiSearchAnswerPrompt?: string;
  aiCostCapUsd: number;
  aiRunTimeoutSeconds: number;
  aiWebSearchProvider: string;
}

export type AIModelRole = 'chat' | 'embedding';
export type AIModelOption = AiModelBody;

/** Whether a key is stored for the configured provider. Never contains the key. */
export type AiKeyStatus = AiKeyStatusBody;

/** Whether a web-search provider key is stored. Never contains the key. */
export type WebSearchKeyStatus = WebSearchKeyStatusBody;

/** Result of one saved-value provider connection test. */
export type AiTestResult = AiTestResultBody;
