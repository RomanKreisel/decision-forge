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
