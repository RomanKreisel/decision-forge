import { afterRenderEffect, Component, DestroyRef, computed, effect, inject, signal, viewChild, type ElementRef, type OnInit } from '@angular/core';
import { Router } from '@angular/router';
import { Title } from '@angular/platform-browser';
import { TranslocoPipe, TranslocoService, translateSignal } from '@jsverse/transloco';
import { MatButtonModule } from '@angular/material/button';
import { MatAutocompleteModule } from '@angular/material/autocomplete';
import { MatCardModule } from '@angular/material/card';
import { MatChipsModule } from '@angular/material/chips';
import { MatDialog, MatDialogModule } from '@angular/material/dialog';
import { MatDividerModule } from '@angular/material/divider';
import { MatExpansionModule } from '@angular/material/expansion';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { MatRadioModule } from '@angular/material/radio';
import { MatSelectModule } from '@angular/material/select';
import { MatSlideToggleModule } from '@angular/material/slide-toggle';
import type { MatSlideToggleChange } from '@angular/material/slide-toggle';
import { MatSnackBar } from '@angular/material/snack-bar';
import { MatTooltipModule } from '@angular/material/tooltip';
import { VERSION } from '../../core/version.token';
import { SkeletonComponent } from '../../shared/skeleton/skeleton.component';
import { LabelChipComponent } from '../../shared/label-chip/label-chip.component';
import { ConfirmDialogComponent } from '../../shared/confirm-dialog/confirm-dialog.component';
import { firstValueFrom } from 'rxjs';
import { ConfigService, type ConfigResource } from '../../core/config.service';
import { MaintenanceService, type MaintenanceScope } from '../../core/maintenance.service';
import { AdrService } from '../../core/adr.service';
import { ConfigValidationError, PreconditionFailedError } from '../../core/errors';
import { installBeforeUnloadPrompt } from '../../core/before-unload';
import type { CanDeactivateComponent, UnsavedChangesDialogResult } from '../../core/has-unsaved-changes.guard';
import { PageHeadlineService } from '../../core/page-headline.service';
import { UnsavedChangesDialogComponent } from '../../core/unsaved-changes-dialog.component';
import type { AIModelOption, AiKeyStatus, AiProviderDescriptor, AiTestResult, ProjectConfigTemplate, WebSearchProviderDescriptor } from '../../core/model/config.model';
import { ProviderPickerDialogComponent, type ProviderPickerResult } from './provider-picker-dialog/provider-picker-dialog.component';
import { TestDetailsDialogComponent } from './test-details-dialog.component';

/** Model pricing is stored as US dollars per token; the UI shows price per million tokens. */
const PRICE_TOKEN_UNIT = 1_000_000;
const PRICE_DECIMALS = 2;
const DEFAULT_PENDING_CHANGE_LIMIT = 200;
const BYTES_PER_MB = 1_048_576;
const BYTES_PER_KIB = 1024;
const KIB_FRACTION_FACTOR = 100;
const DEFAULT_ATTACHMENT_MAX_MB = 10;
const MAX_LABELS = 100;
const MAX_LABEL_LENGTH = 48;
/** Server prefix for a 422 caused by an unavailable selected model. */
const MODEL_VALIDATION_MESSAGE = 'AI model selection is invalid';
/** Wait for the expansion animation before scrolling to a model field. */
const MODEL_ERROR_SCROLL_DELAY_MS = 250;

/** UTF-8 payload size; matches the server's byte-based prompt limits. */
function utf8ByteLength(value: string): number {
  return new TextEncoder().encode(value).length;
}

@Component({
  selector: 'df-app-settings',
  standalone: true,
  imports: [
    MatAutocompleteModule,
    MatButtonModule,
    MatCardModule,
    MatChipsModule,
    MatDialogModule,
    MatDividerModule,
    MatExpansionModule,
    MatFormFieldModule,
    MatIconModule,
    MatInputModule,
    MatProgressBarModule,
    MatRadioModule,
    MatSelectModule,
    MatSlideToggleModule,
    MatTooltipModule,
    TranslocoPipe,
    SkeletonComponent,
    LabelChipComponent,
  ],
  templateUrl: './app-settings.component.html',
  styles: [
    `
      :host { display: block; width: 100%; max-width: var(--df-content-max); margin: 0 auto; padding: var(--df-space-6); box-sizing: border-box; }
      h1 { margin: 0 0 4px; font: var(--mat-sys-headline-small); color: var(--mat-sys-on-surface); }
      .intro { margin: 0 0 20px; }
      .section { margin-bottom: 20px; }
      .scope-tabs { display: flex; gap: var(--df-space-2); flex-wrap: wrap; margin: 0 0 var(--df-space-4); border-bottom: 1px solid var(--mat-sys-outline-variant); }
      .scope-tab { appearance: none; border: 0; border-bottom: 2px solid transparent; background: transparent; color: var(--mat-sys-on-surface-variant); font: var(--mat-sys-label-large); padding: var(--df-space-2) var(--df-space-3); cursor: pointer; border-radius: var(--df-radius-sm) var(--df-radius-sm) 0 0; }
      .scope-tab:hover { background: var(--mat-sys-surface-container-high); }
      .scope-tab.active { color: var(--mat-sys-primary); border-bottom-color: var(--mat-sys-primary); }
      .scope-tab:focus-visible { outline: 2px solid var(--mat-sys-primary); outline-offset: 2px; }
      .scope-panel { min-width: 0; }
      .scope-storage { margin: 0 0 var(--df-space-4); padding: 10px 12px; border-radius: var(--df-radius-sm); background: var(--mat-sys-surface-container-low); color: var(--mat-sys-on-surface-variant); font: var(--mat-sys-body-small); }
      .section mat-card-content { padding-top: 8px; }
      /* Consecutive stacked fields need room for the next field's floating
         outline label, which protrudes above its own top edge. */
      .section mat-card-content > mat-form-field + mat-form-field { margin-top: var(--df-space-4); }
      .full-width { width: 100%; }
      .hint { margin: 4px 0 12px; font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface-variant); }
      .hint.warn { color: var(--df-warning-fg); }
      .notice { margin: 12px 0; padding: 10px 12px; border-radius: var(--df-radius-sm); background: var(--mat-sys-secondary-container); color: var(--mat-sys-on-secondary-container); font: var(--mat-sys-body-small); }
      .provider-banner { display: flex; align-items: center; justify-content: space-between; gap: var(--df-space-3); flex-wrap: wrap; }
      .test-result { display: flex; flex-direction: column; gap: 4px; }
      .test-meta { font-family: ui-monospace, monospace; }
      .field { display: flex; flex-direction: column; gap: var(--df-space-2); margin-bottom: var(--df-space-4); }
      .field > .hint { margin: 0; }
      .field label, .field-label { font-size: 13px; font-weight: 500; }
      .field-label { display: block; margin: 0 0 8px; }
      .field input, .field select { width: 100%; padding: 8px; font: inherit; border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-sm); background: var(--mat-sys-surface); color: var(--mat-sys-on-surface); }
      .field > span { display: block; }
      .field select { min-height: 38px; }
      .model-search { margin-bottom: 6px; }
      .templates { margin: 8px 0 16px; }
      .labels { margin: 8px 0 16px; }
      .label-chips { display: flex; flex-wrap: wrap; gap: 6px; margin-bottom: 8px; }
      .label-count { color: var(--mat-sys-on-surface-variant); }
      .label-chips .remove-label { width: 32px; height: 32px; padding: 4px; }
      /* The Material icon glyph sits below the optical centre; lift only the
         glyph so the button's hover/ripple target stays centred. */
      .label-chips .remove-label mat-icon { font-size: 16px; width: 16px; height: 16px; transform: translateY(-3px); }
      .label-add { display: flex; gap: 8px; align-items: flex-start; flex-wrap: wrap; }
      .label-add > button { margin-top: 8px; }
      .label-add-field { flex: 1 1 200px; min-width: 0; }
      .template-row { display: flex; gap: 8px; align-items: flex-start; margin-bottom: 8px; flex-wrap: wrap; }
      .template-fields { display: flex; flex: 1 1 280px; gap: 8px; min-width: 0; flex-wrap: wrap; }
      .template-field { flex: 1 1 160px; min-width: 0; }
      .template-actions { display: flex; align-items: center; gap: 4px; margin-left: auto; flex-wrap: wrap; padding-top: 8px; }
      .toggle-row { display: flex; flex-direction: column; gap: 4px; margin-bottom: 12px; }
      .toggle-row .hint { margin: 0; }
      .ai-options { border: 0; padding: 0; margin: 8px 0 0; min-width: 0; }
      .ai-options[disabled] { opacity: 0.55; }
      .disabled-hint { color: var(--df-warning-fg); }
      .inline-actions { display: flex; justify-content: flex-end; margin-bottom: 12px; }
      .prompt-revert { align-self: flex-start; margin-top: 10px; }
      .builtin-prompts-section { display: flex; align-items: center; justify-content: space-between; gap: var(--df-space-4); flex-wrap: wrap; border-top: 1px solid var(--mat-sys-outline-variant); margin-top: var(--df-space-3); padding-top: var(--df-space-3); }
      .builtin-prompts-section strong { font: var(--mat-sys-title-small); }
      .builtin-prompts-section .hint { margin: 4px 0 0; }
      .key-divider { margin: 20px 0; }
      .key-section h3 { margin: 0 0 4px; }
      .web-search-key-section { margin: 8px 0 var(--df-space-4); }
      .key-scope { display: flex; flex-wrap: wrap; gap: var(--df-space-4); margin: 4px 0 6px; }
      .project-id { font-family: ui-monospace, monospace; }
      .key-status { font-family: monospace; margin: 0 0 12px; }
      .key-controls { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
      .settings { padding-bottom: 96px; }
      .settings-actions { display: flex; gap: 8px; justify-content: flex-end; flex-wrap: wrap; margin-top: 8px; }
      .floating-save { position: fixed; left: calc((100% - var(--df-chat-drawer-width, 0px)) / 2); bottom: var(--df-space-4); transform: translateX(-50%); z-index: 10; width: min(calc(100% - var(--df-chat-drawer-width, 0px) - 2 * var(--df-space-6)), var(--df-content-max)); align-items: center; margin: 0; padding: var(--df-space-3) var(--df-space-4); border: 1px solid var(--mat-sys-outline-variant); border-radius: var(--df-radius-md); background: color-mix(in srgb, var(--mat-sys-surface-container-low) 96%, transparent); box-shadow: 0 8px 24px color-mix(in srgb, var(--mat-sys-shadow, #000) 18%, transparent); backdrop-filter: blur(8px); }
      .floating-save .spacer { flex: 1 1 auto; }
      .app-version { margin: var(--df-space-6) 0 0; text-align: center; font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface-variant); }
      .app-about-row { display: flex; justify-content: center; margin-top: var(--df-space-2); }
      .dirty-indicator { font: var(--mat-sys-label-medium); color: var(--mat-sys-on-surface-variant); }
      .advanced-panel { margin-top: var(--df-space-2); }
      .advanced-panel mat-form-field { margin-bottom: var(--df-space-3); }
      .advanced-panel .limit-row { margin-bottom: var(--df-space-3); }
      .advanced-panel .limit-row mat-form-field { margin-bottom: 0; }
      .model-invalid .mat-mdc-form-field-flex { border-radius: var(--df-radius-sm); box-shadow: 0 0 0 1px var(--mat-sys-error); }
      .limit-row { display: flex; gap: var(--df-space-3); flex-wrap: wrap; align-items: flex-start; }
      .limit-row mat-form-field { flex: 1 1 220px; }
      .key-field { flex: 1 1 320px; }
      .key-status-chips { margin-bottom: var(--df-space-2); }
      .warn { color: var(--df-warning-fg); }
      .scope-table-wrap { overflow-x: auto; }
      .scope-table { width: 100%; border-collapse: collapse; }
      .scope-table th, .scope-table td { padding: var(--df-space-2) var(--df-space-3); border-bottom: 1px solid var(--mat-sys-outline-variant); vertical-align: middle; }
      .scope-table thead th { padding-top: 0; text-align: left; font: var(--mat-sys-label-medium); color: var(--mat-sys-on-surface-variant); }
      .scope-table tbody tr:last-child th, .scope-table tbody tr:last-child td { border-bottom: 0; }
      .scope-table th:first-child, .scope-table td:first-child { padding-left: 0; }
      .scope-table th:last-child, .scope-table td:last-child { padding-right: 0; }
      .scope-table .scope-name { text-align: left; font: var(--mat-sys-body-medium); font-weight: 500; }
      .scope-table .scope-count { font: var(--mat-sys-body-small); color: var(--mat-sys-on-surface-variant); white-space: nowrap; }
      .scope-table .scope-action { text-align: right; white-space: nowrap; }
      .scope-table .scope-buttons { display: inline-flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--df-space-2); }
      .recalculate-progress { display: flex; flex-direction: column; gap: var(--df-space-2); margin-top: var(--df-space-3); }
      .recalculate-progress .hint { margin: 0; }
      .local-data-actions { display: flex; justify-content: flex-end; margin-top: var(--df-space-3); }
      .unfinished { margin-top: var(--df-space-3); }
      .journal-line { font-family: ui-monospace, monospace; font-size: 12px; margin: 2px 0; }
      .error-state { text-align: center; padding: 48px; color: var(--mat-sys-error); }
      .error-state button { margin: 8px; }
      .error-detail { font-family: ui-monospace, monospace; font-size: 13px; }
      @media (prefers-reduced-motion: reduce) { .floating-save { backdrop-filter: none; } }
      @media (max-width: 720px), (pointer: coarse) {
        .label-chips .remove-label { width: 44px; height: 44px; }
      }
      @media (max-width: 720px) {
        :host { padding: var(--df-space-4); }
        .floating-save { left: var(--df-space-4); right: var(--df-space-4); bottom: var(--df-space-3); width: auto; transform: none; }
        .settings { padding-bottom: 112px; }
        .template-fields { flex-basis: 100%; }
        .scope-table th, .scope-table td { padding-left: var(--df-space-2); padding-right: var(--df-space-2); }
        .scope-table th:first-child, .scope-table td:first-child { padding-left: 0; }
        .scope-table th:last-child, .scope-table td:last-child { padding-right: 0; }
        .scope-table .scope-action { white-space: normal; }
        .scope-table .scope-action button { line-height: 1.2; }
      }
    `,
  ],
})
export class AppSettingsComponent implements OnInit, CanDeactivateComponent {
  private readonly configService = inject(ConfigService);
  private readonly adrService = inject(AdrService);
  readonly maintenance = inject(MaintenanceService);
  private readonly router = inject(Router);
  private readonly snackBar = inject(MatSnackBar);
  private readonly dialog = inject(MatDialog);
  private readonly pageTitle = inject(Title);
  private readonly pageHeadline = inject(PageHeadlineService);
  private readonly transloco = inject(TranslocoService);
  readonly version = inject(VERSION);

  readonly configRes = this.configService.config;
  readonly keyStatusRes = this.configService.keyStatus;
  readonly webSearchKeyStatusRes = this.configService.webSearchKeyStatus;
  readonly webSearchKeyStatus = computed(() =>
    (this.webSearchKeyStatusRes.hasValue() ? this.webSearchKeyStatusRes.value() : undefined));
  readonly webSearchKeyStatusError = computed<string | null>(() =>
    this.errorMessage(this.webSearchKeyStatusRes.error()));
  private readonly webSearchProviderDescriptors = computed(() =>
    new Map<string, WebSearchProviderDescriptor>(
      (this.config()?.webSearchProviderDescriptors ?? []).map(descriptor => [descriptor.id, descriptor]),
    ),
  );
  readonly showsWebSearchKey = computed(() => {
    const descriptor = this.webSearchProviderDescriptors().get(this.aiWebSearchProvider());
    return descriptor ? descriptor.requiresKey : this.aiWebSearchProvider() === 'tavily';
  });
  readonly activeScope = signal<'project' | 'personal' | 'local'>('project');
  readonly config = computed(() => (this.configRes.hasValue() ? this.configRes.value()?.config : undefined));
  readonly projectId = computed(() => this.config()?.projectId ?? '');
  readonly savedProvider = computed(() => this.config()?.aiProvider ?? '');
  readonly savedKeyScope = computed(() => this.config()?.aiKeyScope ?? 'global');
  /** Key status for the staged provider/scope, independent of the saved config. */
  private readonly keyStatusForStaged = signal<AiKeyStatus | undefined>(undefined);
  private readonly keyStatusLoadError = signal(false);
  readonly keyStatus = computed(() => {
    if (this.aiProvider() === this.savedProvider() && this.aiKeyScope() === this.savedKeyScope() && this.keyStatusRes.hasValue()) {
      const saved = this.keyStatusRes.value();
      return saved?.provider === this.savedProvider() && saved?.scope === this.savedKeyScope() ? saved : undefined;
    }
    const status = this.keyStatusForStaged();
    return status?.provider === this.aiProvider() && status?.scope === this.aiKeyScope() ? status : undefined;
  });
  readonly projectKeyMissing = computed(() =>
    !this.activeProviderKeyless() && this.aiKeyScope() === 'project' && this.keyStatus()?.configured === false);
  /** Model and prompt controls need the AI switch and either a stored key or a keyless provider. */
  readonly aiControlsEnabled = computed(() =>
    this.aiEnabled() && (this.activeProviderKeyless() || this.keyStatus()?.configured === true));
  readonly errorCode = computed<string | null>(() => this.errorMessage(this.configRes.error()));
  readonly loadErrorMessage = computed<string | null>(() => {
    const error = this.configRes.error();
    if (!(error instanceof Error) || error.message.startsWith('errors.')) {
      return null;
    }
    return error.message;
  });
  readonly keyStatusError = computed<string | null>(() => {
    if (this.aiProvider() === this.savedProvider() && this.aiKeyScope() === this.savedKeyScope()) {
      return this.errorMessage(this.keyStatusRes.error());
    }
    return this.keyStatusLoadError() ? 'errors.config.keyStatusFailed' : null;
  });

  readonly adrDir = signal('');
  readonly attachmentMaxSizeMb = signal(DEFAULT_ATTACHMENT_MAX_MB);
  readonly labels = signal<string[]>([]);
  readonly newLabel = signal('');
  readonly labelError = signal<string | null>(null);
  /** False until the corpus has loaded, so counts never render as zero. */
  readonly adrCountsReady = computed(() => this.adrService.adrs.hasValue());
  /** Number of ADRs carrying each configured label, across every status. */
  readonly labelCounts = computed<Record<string, number>>(() => {
    const counts: Record<string, number> = {};
    const adrs = this.adrService.adrs.hasValue() ? (this.adrService.adrs.value() ?? []) : [];
    for (const adr of adrs) {
      for (const label of adr.labels ?? []) {
        counts[label] = (counts[label] ?? 0) + 1;
      }
    }
    return counts;
  });
  readonly templates = signal<ProjectConfigTemplate[]>([]);
  readonly aiProvider = signal('');
  readonly aiKeyScope = signal<'global' | 'project'>('global');
  readonly aiOpencodePlan = signal('go');
  readonly aiBaseUrl = signal('');
  readonly aiEnabled = signal(false);
  /** Provider metadata comes from the server descriptor registry. */
  private readonly providerDescriptors = computed(() =>
    new Map<string, AiProviderDescriptor>(
      (this.config()?.aiProviderDescriptors ?? []).map(descriptor => [descriptor.id, descriptor]),
    ),
  );
  /** Dropdown offers selectable providers; test/demo providers stay config-only. */
  readonly providerOptions = computed(() => {
    const descriptors = this.config()?.aiProviderDescriptors ?? [];
    if (descriptors.length > 0) {
      return descriptors.filter(descriptor => descriptor.selectable).map(descriptor => descriptor.id);
    }
    return this.config()?.supportedAiProviders ?? [];
  });
  readonly providerDefaults = computed(() => this.config()?.aiProviderDefaults ?? {});
  readonly activeProviderDescriptor = computed(() => this.providerDescriptors().get(this.aiProvider()));
  readonly activeProviderPlans = computed(() => this.activeProviderDescriptor()?.plans ?? []);
  readonly activeProviderKeyless = computed(() => this.activeProviderDescriptor()?.keyless === true);
  readonly savedProviderKeyless = computed(() => this.providerDescriptors().get(this.savedProvider())?.keyless === true);
  /** Descriptors without the flag predate keyless catalogs; only keyless ones lack a catalog. */
  readonly activeProviderHasCatalog = computed(() => {
    const descriptor = this.activeProviderDescriptor();
    return descriptor?.hasCatalog ?? descriptor?.keyless !== true;
  });
  readonly activeProviderKeyURL = computed(() => this.activeProviderDescriptor()?.keyURL ?? '');
  readonly activeProviderDefaultBaseUrl = computed(() => this.activeProviderDescriptor()?.defaultBaseUrl ?? '');
  readonly activeProviderBaseURLRequired = computed(() => this.activeProviderDescriptor()?.requiresBaseUrl === true);
  readonly activeProviderSupportsBaseURL = computed(() => {
    const descriptor = this.activeProviderDescriptor();
    return descriptor?.requiresBaseUrl === true || (descriptor?.defaultBaseUrl ?? '') !== '';
  });
  readonly activeWebSearchProviderKeyURL = computed(() =>
    this.webSearchProviderDescriptors().get(this.aiWebSearchProvider())?.keyURL ?? '');
  /** A staged provider differs from the saved one until Save. */
  readonly providerChangeUnsaved = computed(() => this.aiProvider() !== this.savedProvider());
  readonly providerInvalid = computed(() => this.aiEnabled() && this.aiProvider() === '');
  readonly chooseProviderBanner = computed(() => this.config()?.aiEnabled === true && this.config()?.aiProvider === '');
  readonly connectionTestRunning = signal<'credentials' | 'completion' | null>(null);
  readonly connectionTestResult = signal<{ mode: 'credentials' | 'completion'; result: AiTestResult } | null>(null);
  readonly canTestConnection = computed(() =>
    this.aiEnabled() &&
    this.savedProvider() !== '' &&
    (this.savedProviderKeyless() || this.keyStatus()?.configured === true) &&
    !this.dirty() &&
    !this.providerChangeUnsaved(),
  );
  /** A rebuild uses the saved provider, models, and key, never staged edits. */
  readonly canRecalculateSidecars = computed(() =>
    this.config()?.aiEnabled === true &&
    this.savedProvider() !== '' &&
    this.keyStatusRes.hasValue() &&
    (this.savedProviderKeyless() || this.keyStatusRes.value()?.configured === true),
  );
  readonly sidecarAutoUpdateActive = computed(() => this.config()?.sidecarAutoUpdate ?? true);
  readonly sidecarRecalculationDisabled = computed(() =>
    this.maintenance.running() || this.maintenance.recalculating() || !this.sidecarUpdateAllowed(),
  );
  readonly sidecarUpdateTooltip = computed(() => {
    if (this.sidecarAutoUpdateActive()) {
      return 'settings.localData.sidecarAutoUpdateActive';
    }
    return this.canRecalculateSidecars() ? '' : 'settings.localData.recalculateUnavailable';
  });
  readonly sidecarUpdateAllowed = computed(() => !this.sidecarAutoUpdateActive() && this.canRecalculateSidecars());
  readonly watcherEnabled = signal(true);
  readonly sidecarAutoUpdate = signal(true);
  readonly autoKeepOldest = signal(true);
  readonly aiEmbeddingModel = signal('');
  readonly aiChatModel = signal('');
  readonly aiSummaryModel = signal('');
  readonly aiSearchModel = signal('');
  readonly pendingChangeLimit = computed(() => this.config()?.pendingChangeLimit ?? DEFAULT_PENDING_CHANGE_LIMIT);
  readonly promptDefaults = computed(() => this.config()?.promptDefaults ?? null);
  readonly promptLimits = computed(() => this.config()?.promptLimits);
  readonly aiChatSystemPrompt = signal('');
  readonly aiSearchPrompt = signal('');
  readonly aiSearchAnswerPrompt = signal('');
  readonly chatSystemPromptBytes = computed(() => utf8ByteLength(this.aiChatSystemPrompt()));
  readonly searchRerankPromptBytes = computed(() => utf8ByteLength(this.aiSearchPrompt()));
  readonly searchAnswerPromptBytes = computed(() => utf8ByteLength(this.aiSearchAnswerPrompt()));
  readonly chatSystemPromptTooLarge = computed(() => {
    const limit = this.promptLimits()?.chatSystem;
    return limit !== undefined && this.chatSystemPromptBytes() > limit;
  });
  readonly searchRerankPromptTooLarge = computed(() => {
    const limit = this.promptLimits()?.searchRerank;
    return limit !== undefined && this.searchRerankPromptBytes() > limit;
  });
  readonly searchAnswerPromptTooLarge = computed(() => {
    const limit = this.promptLimits()?.searchAnswer;
    return limit !== undefined && this.searchAnswerPromptBytes() > limit;
  });
  readonly promptsInvalid = computed(
    () => this.chatSystemPromptTooLarge() || this.searchRerankPromptTooLarge() || this.searchAnswerPromptTooLarge(),
  );
  readonly aiCostCapUsd = signal(0);
  readonly aiRunTimeoutSeconds = signal(0);
  /**
   * Raw input text for the numeric limit fields. Binding the parsed number
   * directly would rewrite the field on every keystroke and eat intermediate
   * values such as "2." while the user types a decimal.
   */
  readonly aiCostCapDisplay = signal('');
  readonly aiRunTimeoutDisplay = signal('');
  readonly aiWebSearchProvider = signal('');
  readonly embeddingModelSearch = signal('');
  readonly chatModelSearch = signal('');
  readonly summaryModelSearch = signal('');
  readonly searchModelSearch = signal('');
  readonly embeddingModelDisplay = signal('');
  readonly chatModelDisplay = signal('');
  readonly summaryModelDisplay = signal('');
  readonly searchModelDisplay = signal('');
  readonly keyVisible = signal(false);
  readonly webSearchKeyVisible = signal(false);
  readonly embeddingModels = signal<AIModelOption[]>([]);
  readonly chatModels = signal<AIModelOption[]>([]);
  readonly modelCatalogError = signal(false);
  readonly filteredEmbeddingModels = computed(() => this.filterModels(this.embeddingModels(), this.embeddingModelSearch()));
  readonly filteredChatModels = computed(() => this.filterModels(this.chatModels(), this.chatModelSearch()));
  readonly filteredSummaryModels = computed(() => this.filterModels(this.chatModels(), this.summaryModelSearch()));
  readonly filteredSearchModels = computed(() => this.filterModels(this.chatModels(), this.searchModelSearch()));
  /** Model availability states shown in the selection boxes and used on save. */
  readonly embeddingModelState = computed(() => this.modelState(this.embeddingModels(), this.aiEmbeddingModel()));
  readonly chatModelState = computed(() => this.modelState(this.chatModels(), this.aiChatModel()));
  readonly summaryModelState = computed(() => this.modelState(this.chatModels(), this.aiSummaryModel()));
  readonly searchModelState = computed(() => this.modelState(this.chatModels(), this.aiSearchModel()));
  readonly embeddingModelMissing = computed(() => this.embeddingModelState() !== 'ok');
  readonly chatModelMissing = computed(() => this.chatModelState() !== 'ok');
  readonly summaryModelMissing = computed(() => this.summaryModelState() !== 'ok');
  readonly searchModelMissing = computed(() => this.searchModelState() !== 'ok');
  readonly catalogEmpty = computed(() => this.catalogLoaded()
    && (this.embeddingModels().length === 0 || this.chatModels().length === 0));
  /** A selected model is invalid only after a successful catalog read. */
  readonly modelSelectionInvalid = computed(() => this.aiEnabled()
    && this.aiProvider() !== ''
    && this.catalogLoaded()
    && !this.modelCatalogError()
    && this.activeProviderHasCatalog()
    && (this.chatModelState() !== 'ok'
      || this.embeddingModelState() !== 'ok'
      || this.summaryModelState() !== 'ok'
      || this.searchModelState() !== 'ok'));
  /** Expand the advanced panel when a save must reveal a model error. */
  readonly advancedExpanded = signal(false);
  /** A negative or non-numeric limit is invalid; empty means 0 (disabled). */
  readonly costCapInvalid = computed(() => this.isLimitInvalid(this.aiCostCapDisplay()));
  readonly runTimeoutInvalid = computed(() => this.isLimitInvalid(this.aiRunTimeoutDisplay()));
  readonly attachmentMaxSizeInvalid = computed(() => !Number.isFinite(this.attachmentMaxSizeMb()) || this.attachmentMaxSizeMb() < 0);
  readonly labelsInvalid = computed(() => {
    const labels = this.labels();
    return labels.length > MAX_LABELS
      || labels.some(label => label.trim().length === 0 || label.trim().length > MAX_LABEL_LENGTH)
      || new Set(labels.map(label => label.trim())).size !== labels.length;
  });
  readonly limitsInvalid = computed(
    () => this.costCapInvalid() || this.runTimeoutInvalid() || this.attachmentMaxSizeInvalid() || this.promptsInvalid() || this.providerInvalid(),
  );

  private readonly keyInput = viewChild<ElementRef<HTMLInputElement>>('keyInput');
  private readonly webSearchKeyInput = viewChild<ElementRef<HTMLInputElement>>('webSearchKeyInput');
  private readonly catalogLoaded = signal(false);
  /** Guards against a slower catalog response for a previous provider. */
  private catalogRequestToken = 0;

  private readonly initialSnapshot = signal('');
  private readonly snapshotReady = signal(false);
  /** True while catalog validation/save is in flight; the form is inert then. */
  readonly saving = signal(false);
  readonly dirty = computed(() => this.snapshotReady() && this.serialize() !== this.initialSnapshot());

  private readonly tPageTitle = translateSignal('settings.pageTitle');
  private readonly tHeadline = translateSignal('settings.title');
  private readonly tSaved = translateSignal('settings.saved');
  private readonly tSaveFailed = translateSignal('errors.config.updateFailed');
  private readonly tConflict = translateSignal('settings.conflict');
  private readonly tValidationRejected = translateSignal('settings.validationRejected');
  private readonly tApiKeyRequired = translateSignal('settings.apiKeyRequired');
  private readonly tApiKeySaved = translateSignal('settings.apiKeySaved');
  private readonly tApiKeyRemoved = translateSignal('settings.apiKeyRemoved');
  private readonly tEditTemplateSaveFirst = translateSignal('settings.editTemplateSaveConfigFirst');
  private readonly tKeyUpdateFailed = translateSignal('errors.config.keyUpdateFailed');
  private readonly tModelSelectionBlocked = translateSignal('settings.modelSelectionBlocked');
  private readonly tLabelsInvalid = translateSignal('settings.labelsInvalid');

  private appliedEtag: string | null = null;
  private forcePrefill = false;
  private discarding = false;

  constructor() {
    afterRenderEffect(() => {
      this.filteredEmbeddingModels();
      this.filteredChatModels();
      this.filteredSummaryModels();
      this.filteredSearchModels();
      if (this.embeddingModelDisplay() === '' && this.aiEmbeddingModel()) this.embeddingModelDisplay.set(this.aiEmbeddingModel());
      if (this.chatModelDisplay() === '' && this.aiChatModel()) this.chatModelDisplay.set(this.aiChatModel());
      if (this.summaryModelDisplay() === '' && this.aiSummaryModel()) this.summaryModelDisplay.set(this.aiSummaryModel());
      if (this.searchModelDisplay() === '' && this.aiSearchModel()) this.searchModelDisplay.set(this.aiSearchModel());
    });

    effect(() => {
      const loaded = this.configRes.hasValue() ? this.configRes.value() : undefined;
      if (!loaded || loaded.etag === this.appliedEtag) {
        return;
      }
      if (this.dirty() && !this.forcePrefill) {
        return;
      }
      this.forcePrefill = false;
      this.appliedEtag = loaded.etag;
      this.adrDir.set(loaded.config.adrDir);
      this.attachmentMaxSizeMb.set(Math.round(loaded.config.attachments.maxFileBytes / (BYTES_PER_MB)));
      this.templates.set(loaded.config.templates.map(template => ({ ...template })));
      this.labels.set([...loaded.config.labels]);
      this.newLabel.set('');
      this.labelError.set(null);
      this.aiProvider.set(loaded.config.aiProvider);
      this.aiKeyScope.set(loaded.config.aiKeyScope ?? 'global');
      this.aiOpencodePlan.set(this.resolvedPlan(loaded.config.aiProvider, loaded.config.aiOpencodePlan));
      this.aiBaseUrl.set(loaded.config.aiBaseUrl ?? '');
      this.aiEnabled.set(loaded.config.aiEnabled);
      this.watcherEnabled.set(loaded.config.watcherEnabled ?? true);
      this.sidecarAutoUpdate.set(loaded.config.sidecarAutoUpdate ?? true);
      this.autoKeepOldest.set(loaded.config.aiAutoKeepOldestChanges ?? true);
      this.aiEmbeddingModel.set(loaded.config.aiEmbeddingModel);
      this.aiChatModel.set(loaded.config.aiChatModel);
      this.aiSummaryModel.set(loaded.config.aiSummaryModel);
      this.aiSearchModel.set(loaded.config.aiSearchModel ?? loaded.config.aiChatModel);
      this.aiChatSystemPrompt.set(loaded.config.aiChatSystemPrompt);
      this.aiSearchPrompt.set(loaded.config.aiSearchPrompt ?? '');
      this.aiSearchAnswerPrompt.set(loaded.config.aiSearchAnswerPrompt ?? '');
      this.aiCostCapUsd.set(loaded.config.aiCostCapUsd);
      this.aiRunTimeoutSeconds.set(loaded.config.aiRunTimeoutSeconds);
      this.aiCostCapDisplay.set(String(loaded.config.aiCostCapUsd));
      this.aiRunTimeoutDisplay.set(String(loaded.config.aiRunTimeoutSeconds));
      this.aiWebSearchProvider.set(loaded.config.aiWebSearchProvider);
      this.embeddingModelDisplay.set(loaded.config.aiEmbeddingModel);
      this.chatModelDisplay.set(loaded.config.aiChatModel);
      this.summaryModelDisplay.set(loaded.config.aiSummaryModel);
      this.searchModelDisplay.set(loaded.config.aiSearchModel ?? loaded.config.aiChatModel);
      this.takeSnapshot();
      if (loaded.config.aiProvider) {
        void this.loadModelCatalogs();
      }
    });

    effect(() => {
      this.pageHeadline.setHeadline(this.tHeadline());
      this.pageTitle.setTitle(this.tPageTitle());
    });

    // A connection-test result describes the saved provider/plan/model/key. Any
    // change to those inputs invalidates it.
    effect(() => {
      this.aiProvider();
      this.aiOpencodePlan();
      this.aiBaseUrl();
      this.aiChatModel();
      this.aiEmbeddingModel();
      this.keyStatus();
      this.connectionTestResult.set(null);
    });

    // The key panel follows the staged provider and scope so a newly selected
    // pair can receive its key before Save. The saved pair uses the shared
    // keyStatus resource; only a staged pair needs a separate lookup.
    effect(() => {
      const provider = this.aiProvider();
      const scope = this.aiKeyScope();
      if (provider && (provider !== this.savedProvider() || scope !== this.savedKeyScope())) {
        void this.refreshKeyStatus(provider, scope);
      } else {
        this.keyStatusForStaged.set(undefined);
        this.keyStatusLoadError.set(false);
      }
    });

    const removeBeforeUnload = installBeforeUnloadPrompt(() => this.dirty());
    inject(DestroyRef).onDestroy(removeBeforeUnload);
  }

  ngOnInit(): void {
    this.pageHeadline.registerRefresh(() => {
      void this.refresh();
    });
    void this.loadModelCatalogs();
    void this.maintenance.load();
    if (!this.adrService.adrs.hasValue()) {
      this.adrService.adrs.reload();
    }
  }

  setScope(scope: 'project' | 'personal' | 'local'): void {
    this.activeScope.set(scope);
  }

  /** One button per scope; the dialog lists the counts before deleting. */
  async cleanupScope(scope: MaintenanceScope): Promise<void> {
    const dialogRef = this.dialog.open(ConfirmDialogComponent, {
      width: '460px',
      data: {
        titleKey: 'settings.localData.confirmTitle',
        messageKey: `settings.localData.confirm.${scope}`,
        confirmKey: 'settings.localData.confirmButton',
        confirmColor: 'warn',
      },
    });
    const confirmed = (await firstValueFrom(dialogRef.afterClosed())) as boolean | undefined;
    if (confirmed) {
      await this.maintenance.cleanup([scope]);
    }
  }

  /** Creates only missing or outdated sidecars with the saved AI settings. */
  async updateMissingSidecars(): Promise<void> {
    const dialogRef = this.dialog.open(ConfirmDialogComponent, {
      width: '460px',
      data: {
        titleKey: 'settings.localData.updateMissingTitle',
        messageKey: 'settings.localData.updateMissingConfirm',
        confirmKey: 'settings.localData.updateMissingButton',
        confirmColor: 'primary',
      },
    });
    const confirmed = (await firstValueFrom(dialogRef.afterClosed())) as boolean | undefined;
    if (!confirmed) {
      return;
    }
    const result = await this.maintenance.updateMissing();
    this.showSidecarResult(result);
  }

  /** Rebuilds every sidecar with the saved AI settings; the action costs tokens. */
  async recalculateSidecars(): Promise<void> {
    const dialogRef = this.dialog.open(ConfirmDialogComponent, {
      width: '460px',
      data: {
        titleKey: 'settings.localData.recalculateTitle',
        messageKey: 'settings.localData.recalculateConfirm',
        confirmKey: 'settings.localData.recalculateButton',
        confirmColor: 'primary',
      },
    });
    const confirmed = (await firstValueFrom(dialogRef.afterClosed())) as boolean | undefined;
    if (!confirmed) {
      return;
    }
    const result = await this.maintenance.recalculate();
    this.showSidecarResult(result);
  }

  private showSidecarResult(result: { embeddings: number; summaries: number } | undefined): void {
    if (!result) {
      return;
    }
    this.snackBar.open(
      this.transloco.translate('settings.localData.recalculateDone', {
        embeddings: result.embeddings,
        summaries: result.summaries,
      }),
      undefined,
      { duration: 4000, panelClass: 'df-snackbar' },
    );
  }

  async cleanupAll(): Promise<void> {
    const dialogRef = this.dialog.open(ConfirmDialogComponent, {
      width: '460px',
      data: {
        titleKey: 'settings.localData.confirmTitle',
        messageKey: 'settings.localData.confirm.all',
        confirmKey: 'settings.localData.confirmButton',
        confirmColor: 'warn',
      },
    });
    const confirmed = (await firstValueFrom(dialogRef.afterClosed())) as boolean | undefined;
    if (confirmed) {
      await this.maintenance.cleanup(['cache', 'orphans']);
    }
  }

  /** Cache sizes use KiB; cap the fraction at two digits for readability. */
  formatKiB(bytes: number): number {
    return Math.round((bytes / BYTES_PER_KIB) * KIB_FRACTION_FACTOR) / KIB_FRACTION_FACTOR;
  }

  canDeactivate(): boolean {
    if (this.discarding) {
      return true;
    }
    return !this.dirty();
  }

  providerLabel(provider: string): string {
    const descriptor = this.providerDescriptors().get(provider);
    return descriptor?.labelKey ? this.transloco.translate(descriptor.labelKey) : provider;
  }

  webSearchProviderLabel(provider: string): string {
    const descriptor = this.webSearchProviderDescriptors().get(provider);
    if (descriptor?.labelKey) {
      return this.transloco.translate(descriptor.labelKey);
    }
    return this.transloco.translate('settings.webSearchProvider.' + provider);
  }

  planLabel(plan: string): string {
    const descriptor = this.activeProviderDescriptor();
    const key = descriptor?.planLabelKeys?.[plan];
    return key ? this.transloco.translate(key) : plan;
  }

  setAdrDir(event: Event): void {
    this.adrDir.set((event.target as HTMLInputElement).value);
  }

  setNewLabel(event: Event): void {
    this.newLabel.set((event.target as HTMLInputElement).value);
    this.labelError.set(null);
  }

  addLabel(): void {
    const value = this.newLabel().trim();
    if (!value) {
      this.labelError.set('settings.labelEmpty');
      return;
    }
    if (value.length > MAX_LABEL_LENGTH) {
      this.labelError.set('settings.labelTooLong');
      return;
    }
    if (this.labels().includes(value)) {
      this.labelError.set('settings.labelDuplicate');
      return;
    }
    if (this.labels().length >= MAX_LABELS) {
      this.labelError.set('settings.labelsTooMany');
      return;
    }
    this.labels.update(labels => [...labels, value]);
    this.newLabel.set('');
    this.labelError.set(null);
  }

  removeLabel(index: number): void {
    this.labels.update(labels => labels.filter((_, i) => i !== index));
    this.labelError.set(null);
  }

  setAIKeyScope(scope: 'global' | 'project'): void {
    this.aiKeyScope.set(scope);
  }

  setAttachmentMaxSizeMb(event: Event): void {
    const value = Number.parseFloat((event.target as HTMLInputElement).value);
    this.attachmentMaxSizeMb.set(Number.isFinite(value) ? value : Number.NaN);
  }

  async setAIEnabled(event: MatSlideToggleChange): Promise<void> {
    if (!event.checked) {
      this.aiEnabled.set(false);
      return;
    }
    if (this.aiProvider()) {
      this.aiEnabled.set(true);
      return;
    }
    // Reflect the toggle while the picker is open so cancelling is a real
    // true -> false transition; MatSlideToggle otherwise keeps its own
    // checked state when the bound signal never changed.
    this.aiEnabled.set(true);
    const choice = await this.pickProvider();
    if (choice) {
      this.applyProviderChoice(choice, true);
    } else {
      this.aiEnabled.set(false);
    }
  }

  setProvider(next: string): void {
    if (next === this.aiProvider()) {
      return;
    }
    const previous = this.aiProvider();
    this.rewriteProviderModels(previous, next);
    this.rewriteProviderBaseUrl(previous, next);
    this.aiProvider.set(next);
    this.ensureValidPlan(next);
    this.connectionTestResult.set(null);
    this.reloadModelCatalogs();
  }

  setBaseUrl(event: Event): void {
    const value = (event.target as HTMLInputElement).value;
    this.aiBaseUrl.set(value);
    this.connectionTestResult.set(null);
  }

  setOpencodePlan(plan: string): void {
    this.aiOpencodePlan.set(plan);
    this.connectionTestResult.set(null);
    this.reloadModelCatalogs();
  }

  async openProviderPickerForBanner(): Promise<void> {
    const choice = await this.pickProvider();
    if (choice) {
      this.applyProviderChoice(choice, false);
    }
  }

  private async pickProvider(): Promise<ProviderPickerResult | undefined> {
    const ref = this.dialog.open(ProviderPickerDialogComponent, {
      width: '560px',
      data: { providers: [...this.providerDescriptors().values()] },
    });
    return (await firstValueFrom(ref.afterClosed())) as ProviderPickerResult | undefined;
  }

  private applyProviderChoice(choice: ProviderPickerResult, enable: boolean): void {
    const previous = this.aiProvider();
    this.rewriteProviderModels(previous, choice.provider);
    this.rewriteProviderBaseUrl(previous, choice.provider);
    this.aiProvider.set(choice.provider);
    const descriptor = this.providerDescriptors().get(choice.provider);
    const plans = descriptor?.plans ?? [];
    if (plans.length > 0) {
      const nextPlan = plans.includes(choice.plan)
        ? choice.plan
        : descriptor?.defaultPlan && plans.includes(descriptor.defaultPlan)
          ? descriptor.defaultPlan
          : plans[0] ?? '';
      this.aiOpencodePlan.set(nextPlan);
    } else if (choice.plan) {
      this.aiOpencodePlan.set(choice.plan);
    }
    if (enable) {
      this.aiEnabled.set(true);
    }
    this.connectionTestResult.set(null);
    this.reloadModelCatalogs();
  }

  private resolvedPlan(provider: string, plan: string | undefined): string {
    if (plan) {
      return plan;
    }
    return this.defaultPlanFor(provider);
  }

  private defaultPlanFor(provider: string): string {
    const descriptor = this.providerDescriptors().get(provider);
    const plans = descriptor?.plans ?? [];
    if (descriptor?.defaultPlan && plans.includes(descriptor.defaultPlan)) {
      return descriptor.defaultPlan;
    }
    if (plans.length > 0) {
      return plans[0] ?? '';
    }
    return this.aiOpencodePlan();
  }

  private ensureValidPlan(provider: string): void {
    const descriptor = this.providerDescriptors().get(provider);
    const plans = descriptor?.plans ?? [];
    if (plans.length === 0) {
      return;
    }
    if (!plans.includes(this.aiOpencodePlan())) {
      this.aiOpencodePlan.set(this.defaultPlanFor(provider));
    }
  }

  /** On a provider switch, replace only a default or empty connection address. */
  private rewriteProviderBaseUrl(previous: string, next: string): void {
    const previousDefault = this.providerDescriptors().get(previous)?.defaultBaseUrl ?? '';
    const nextDefault = this.providerDescriptors().get(next)?.defaultBaseUrl ?? '';
    const current = this.aiBaseUrl().trim();
    if (current === '' || current === previousDefault) {
      this.aiBaseUrl.set(nextDefault);
    }
  }

  /**
   * On a provider switch, rewrite only model fields that are empty or still
   * equal to the previous provider's default. Custom values are preserved.
   */
  private rewriteProviderModels(previous: string, next: string): void {
    const previousDefaults = this.providerDefaults()[previous];
    const nextDefaults = this.providerDefaults()[next];
    if (!nextDefaults) {
      return;
    }
    const rewrite = (value: string, previousDefault: string | undefined, nextDefault: string): string =>
      value === '' || value === previousDefault ? nextDefault : value;
    const embedding = rewrite(this.aiEmbeddingModel(), previousDefaults?.embeddingModel, nextDefaults.embeddingModel);
    const chat = rewrite(this.aiChatModel(), previousDefaults?.chatModel, nextDefaults.chatModel);
    const summary = rewrite(this.aiSummaryModel(), previousDefaults?.summaryModel, nextDefaults.summaryModel);
    const search = rewrite(this.aiSearchModel(), previousDefaults?.searchModel, nextDefaults.searchModel);
    this.aiEmbeddingModel.set(embedding);
    this.aiChatModel.set(chat);
    this.aiSummaryModel.set(summary);
    this.aiSearchModel.set(search);
    this.embeddingModelDisplay.set(embedding);
    this.chatModelDisplay.set(chat);
    this.summaryModelDisplay.set(summary);
    this.searchModelDisplay.set(search);
  }

  setWatcherEnabled(event: MatSlideToggleChange): void {
    this.watcherEnabled.set(event.checked);
  }

  setSidecarAutoUpdate(event: MatSlideToggleChange): void {
    this.sidecarAutoUpdate.set(event.checked);
  }

  setAutoKeepOldest(event: MatSlideToggleChange): void {
    this.autoKeepOldest.set(event.checked);
  }

  setEmbeddingModel(event: Event): void {
    const value = (event.target as HTMLInputElement | HTMLSelectElement).value;
    this.embeddingModelDisplay.set(value);
    this.embeddingModelSearch.set(value);
    if (!value) this.aiEmbeddingModel.set('');
  }

  selectEmbeddingModel(id: string): void {
    this.aiEmbeddingModel.set(id);
    this.embeddingModelDisplay.set(id);
    this.embeddingModelSearch.set('');
  }

  setChatModel(event: Event): void {
    const value = (event.target as HTMLInputElement | HTMLSelectElement).value;
    this.chatModelDisplay.set(value);
    this.chatModelSearch.set(value);
    if (!value) this.aiChatModel.set('');
  }

  selectChatModel(id: string): void {
    this.aiChatModel.set(id);
    this.chatModelDisplay.set(id);
    this.chatModelSearch.set('');
  }

  setSummaryModel(event: Event): void {
    const value = (event.target as HTMLInputElement | HTMLSelectElement).value;
    this.summaryModelDisplay.set(value);
    this.summaryModelSearch.set(value);
    if (!value) this.aiSummaryModel.set('');
  }

  selectSummaryModel(id: string): void {
    this.aiSummaryModel.set(id);
    this.summaryModelDisplay.set(id);
    this.summaryModelSearch.set('');
  }

  setSearchModel(event: Event): void {
    const value = (event.target as HTMLInputElement | HTMLSelectElement).value;
    this.searchModelDisplay.set(value);
    this.searchModelSearch.set(value);
    if (!value) this.aiSearchModel.set('');
  }

  selectSearchModel(id: string): void {
    this.aiSearchModel.set(id);
    this.searchModelDisplay.set(id);
    this.searchModelSearch.set('');
  }

  setChatSystemPrompt(event: Event): void {
    this.aiChatSystemPrompt.set((event.target as HTMLTextAreaElement).value);
  }

  setSearchRerankPrompt(event: Event): void {
    this.aiSearchPrompt.set((event.target as HTMLTextAreaElement).value);
  }

  setSearchAnswerPrompt(event: Event): void {
    this.aiSearchAnswerPrompt.set((event.target as HTMLTextAreaElement).value);
  }

  revertChatSystemPrompt(): void {
    const value = this.promptDefaults()?.chatSystem;
    if (value !== undefined) this.aiChatSystemPrompt.set(value);
  }

  revertSearchRerankPrompt(): void {
    const value = this.promptDefaults()?.searchRerank;
    if (value !== undefined) this.aiSearchPrompt.set(value);
  }

  revertSearchAnswerPrompt(): void {
    const value = this.promptDefaults()?.searchAnswer;
    if (value !== undefined) this.aiSearchAnswerPrompt.set(value);
  }

  setWebSearchProvider(provider: string): void {
    this.aiWebSearchProvider.set(provider);
  }

  /** Numbers below the accepted minimum fall back to 0 ("use the default"). */
  setCostCap(event: Event): void {
    const raw = (event.target as HTMLInputElement).value;
    this.aiCostCapDisplay.set(raw);
    this.aiCostCapUsd.set(this.parseNonNegativeNumber(raw));
  }

  setRunTimeout(event: Event): void {
    const raw = (event.target as HTMLInputElement).value;
    this.aiRunTimeoutDisplay.set(raw);
    this.aiRunTimeoutSeconds.set(Math.trunc(this.parseNonNegativeNumber(raw)));
  }

  setEmbeddingModelSearch(event: Event): void {
    const v = (event.target as HTMLInputElement).value;
    this.embeddingModelSearch.set(v);
    this.embeddingModelDisplay.set(v);
  }

  setChatModelSearch(event: Event): void {
    const v = (event.target as HTMLInputElement).value;
    this.chatModelSearch.set(v);
    this.chatModelDisplay.set(v);
  }

  setSummaryModelSearch(event: Event): void {
    const v = (event.target as HTMLInputElement).value;
    this.summaryModelSearch.set(v);
    this.summaryModelDisplay.set(v);
  }

  modelDescription(model: AIModelOption): string {
    const input = this.pricePerMillion(model.promptPricePerToken);
    const output = this.pricePerMillion(model.completionPricePerToken);
    const base = this.transloco.translate('settings.modelOption', {
      name: model.name,
      id: model.id,
      context: model.contextLength,
      input,
      output,
    });
    return model.available === false
      ? `${base} · ${this.transloco.translate('settings.freeModelUnavailable')}`
      : base;
  }

  async runConnectionTest(mode: 'credentials' | 'completion'): Promise<void> {
    if (!this.canTestConnection() || this.connectionTestRunning()) {
      return;
    }
    this.connectionTestRunning.set(mode);
    this.connectionTestResult.set(null);
    try {
      const result = await this.configService.testAiProvider(mode);
      this.connectionTestResult.set({ mode, result });
    } catch {
      this.connectionTestResult.set({
        mode,
        result: {
          ok: false,
          provider: this.savedProvider(),
          plan: this.aiOpencodePlan(),
          model: this.aiChatModel(),
          latencyMs: 0,
          code: 'provider_error',
          message: '',
        },
      });
    } finally {
      this.connectionTestRunning.set(null);
    }
  }

  openTestDetails(test: { mode: 'credentials' | 'completion'; result: AiTestResult }): void {
    this.dialog.open(TestDetailsDialogComponent, {
      width: '560px',
      maxWidth: '92vw',
      data: test,
    });
  }

  connectionTestMessageKey(result: AiTestResult): string {
    if (result.ok) {
      return 'settings.testOk';
    }
    switch (result.code) {
      case 'auth_failed':
        return 'settings.testAuthFailed';
      case 'entitlement_failed':
        return 'settings.testEntitlementFailed';
      case 'catalog_scope':
        return 'settings.testCatalogScope';
      case 'model_missing':
        return 'settings.testModelMissing';
      case 'network_failed':
        return 'settings.testNetworkFailed';
      case undefined:
      default:
        return 'settings.testProviderError';
    }
  }

  hasSelectedModel(role: 'chat' | 'embedding' | 'summary' | 'search'): boolean {
    switch (role) {
      case 'chat':
        return this.chatModelState() === 'ok';
      case 'embedding':
        return this.embeddingModelState() === 'ok';
      case 'search':
        return this.searchModelState() === 'ok';
      case 'summary':
        return this.summaryModelState() === 'ok';
      default:
        return false;
    }
  }

  setTemplateName(index: number, event: Event): void {
    this.updateTemplate(index, { name: (event.target as HTMLInputElement).value });
  }

  setTemplatePath(index: number, event: Event): void {
    this.updateTemplate(index, { path: (event.target as HTMLInputElement).value });
  }

  addTemplate(): void {
    this.templates.update(rows => [...rows, { name: '', path: '' }]);
  }

  removeTemplate(index: number): void {
    this.templates.update(rows => rows.filter((_, i) => i !== index));
  }

  moveTemplateUp(index: number): void {
    this.templates.update(rows => this.swap(rows, index, index - 1));
  }

  moveTemplateDown(index: number): void {
    this.templates.update(rows => this.swap(rows, index, index + 1));
  }

  async editTemplate(name: string): Promise<void> {
    if (this.dirty()) {
      this.snackBar.open(this.tEditTemplateSaveFirst(), undefined, { duration: 4000 });
      return;
    }
    const { TemplateEditorDialogComponent } = await import('../template/template-editor-dialog.component');
    this.dialog.open(TemplateEditorDialogComponent, {
      data: { name },
      width: '1200px',
      maxWidth: '95vw',
      maxHeight: '92vh',
      disableClose: true,
    });
  }

  async openAbout(): Promise<void> {
    const { AboutDialogComponent } = await import('../../shared/about-dialog/about-dialog.component');
    this.dialog.open(AboutDialogComponent, { width: '760px', maxWidth: '95vw', maxHeight: '90vh' });
  }

  async openServerPrompts(): Promise<void> {
    const prompts = this.config()?.serverPrompts ?? [];
    const { BuiltinPromptsDialogComponent } = await import('./builtin-prompts-dialog.component');
    this.dialog.open(BuiltinPromptsDialogComponent, {
      data: prompts,
      width: '900px',
      maxWidth: '95vw',
      maxHeight: '90vh',
    });
  }

  async save(event?: Event): Promise<void> {
    event?.preventDefault();
    if (this.saving()) {
      return;
    }
    if (this.labelsInvalid()) {
      this.snackBar.open(this.tLabelsInvalid(), undefined, { duration: 6000 });
      return;
    }
    if (this.limitsInvalid()) {
      return;
    }
    this.saving.set(true);
    try {
      // Snapshot the submitted payload and live state before any await. Any
      // newer edits stay dirty against this baseline instead of being marked
      // clean (or overwritten by the server response).
      const submittedSnapshot = this.serialize();
      const submittedPayload = {
        adrDir: this.adrDir().trim(),
        attachments: { maxFileBytes: Math.round(this.attachmentMaxSizeMb() * BYTES_PER_MB) },
        labels: this.labels(),
        templates: this.templates(),
        aiProvider: this.aiProvider(),
        aiOpencodePlan: this.aiOpencodePlan(),
        aiBaseUrl: this.aiBaseUrl().trim(),
        aiKeyScope: this.aiKeyScope(),
        aiEnabled: this.aiEnabled(),
        watcherEnabled: this.watcherEnabled(),
        sidecarAutoUpdate: this.sidecarAutoUpdate(),
        aiAutoKeepOldestChanges: this.autoKeepOldest(),
        aiEmbeddingModel: this.aiEmbeddingModel(),
        aiChatModel: this.aiChatModel(),
        aiSummaryModel: this.aiSummaryModel(),
        aiSearchModel: this.aiSearchModel(),
        aiChatSystemPrompt: this.aiChatSystemPrompt(),
        aiSearchPrompt: this.aiSearchPrompt(),
        aiSearchAnswerPrompt: this.aiSearchAnswerPrompt(),
        aiCostCapUsd: this.aiCostCapUsd(),
        aiRunTimeoutSeconds: this.aiRunTimeoutSeconds(),
        aiWebSearchProvider: this.aiWebSearchProvider(),
      };
      if (this.aiEnabled() && this.aiProvider() !== '') {
        await this.loadModelCatalogs();
      }
      if (this.modelSelectionInvalid()) {
        this.revealModelErrors();
        this.snackBar.open(this.tModelSelectionBlocked(), undefined, { duration: 6000 });
        return;
      }
      const current = this.configRes.hasValue() ? this.configRes.value() : undefined;
      if (!current) {
        this.snackBar.open(this.tSaveFailed(), undefined, { duration: 4000 });
        return;
      }
      try {
        const updated = await this.configService.updateConfig(submittedPayload, current.etag);
        this.advancedExpanded.set(false);
        if (this.serialize() === submittedSnapshot) {
          this.applySaved(updated);
        } else {
          this.applySavedPreservingEdits(updated, submittedSnapshot);
        }
        this.reloadModelCatalogs();
        this.snackBar.open(this.tSaved(), undefined, { duration: 3000, panelClass: 'df-snackbar' });
      } catch (error) {
        if (error instanceof PreconditionFailedError) {
          this.snackBar.open(this.tConflict(), undefined, { duration: 5000 });
          return;
        }
        if (error instanceof ConfigValidationError) {
          const detail = this.validationText(error);
          this.snackBar.open(`${this.tValidationRejected()}: ${detail}`, undefined, { duration: 6000 });
          if (detail.includes(MODEL_VALIDATION_MESSAGE)) {
            await this.reloadModelCatalogsAsync();
            this.revealModelErrors();
          }
          return;
        }
        this.snackBar.open(this.tSaveFailed(), undefined, { duration: 4000 });
      }
    } finally {
      this.saving.set(false);
    }
  }

  /**
   * Brings an invalid model selection into view: expands the advanced panel,
   * scrolls to the first failing box, and focuses it. Save stays clickable for
   * model errors so the user gets this feedback instead of a dead button.
   */
  private revealModelErrors(): void {
    this.advancedExpanded.set(true);
    const first = this.firstInvalidModelField();
    if (first === null) {
      return;
    }
    // Wait for the expansion animation before scrolling.
    setTimeout(() => {
      const element = document.getElementById(first);
      if (typeof element?.scrollIntoView === 'function') {
        element.scrollIntoView({ behavior: 'smooth', block: 'center' });
      }
      element?.focus?.();
    }, MODEL_ERROR_SCROLL_DELAY_MS);
  }

  private firstInvalidModelField(): string | null {
    const fields: [string, boolean][] = [
      ['chatModel', this.chatModelState() !== 'ok'],
      ['embeddingModel', this.embeddingModelState() !== 'ok'],
      ['summaryModel', this.summaryModelState() !== 'ok'],
      ['searchModel', this.searchModelState() !== 'ok'],
    ];
    return fields.find(([, invalid]) => invalid)?.[0] ?? null;
  }

  async saveKey(): Promise<void> {
    const input = this.keyInput()?.nativeElement;
    const apiKey = input?.value ?? '';
    if (!apiKey.trim()) {
      this.snackBar.open(this.tApiKeyRequired(), undefined, { duration: 4000 });
      return;
    }
    try {
      await this.configService.setAiKey(apiKey, this.aiProvider(), this.aiKeyScope());
      await this.refreshKeyStatus();
      if (input) {
        input.value = '';
      }
      this.snackBar.open(this.tApiKeySaved(), undefined, { duration: 3000, panelClass: 'df-snackbar' });
    } catch (error) {
      if (error instanceof ConfigValidationError) {
        this.snackBar.open(`${this.tValidationRejected()}: ${this.validationText(error)}`, undefined, { duration: 6000 });
        return;
      }
      this.snackBar.open(this.tKeyUpdateFailed(), undefined, { duration: 4000 });
    }
  }

  async removeKey(): Promise<void> {
    const dialogRef = this.dialog.open(ConfirmDialogComponent, {
      width: '420px',
      data: {
        titleKey: 'settings.apiKeyRemove',
        messageKey: 'settings.apiKeyRemoveConfirm',
        confirmKey: 'settings.apiKeyRemove',
        confirmColor: 'warn',
      },
    });
    const confirmed = (await firstValueFrom(dialogRef.afterClosed())) as boolean | undefined;
    if (!confirmed) {
      return;
    }
    try {
      await this.configService.deleteAiKey(this.aiProvider(), this.aiKeyScope());
      await this.refreshKeyStatus();
      this.snackBar.open(this.tApiKeyRemoved(), undefined, { duration: 3000, panelClass: 'df-snackbar' });
    } catch {
      this.snackBar.open(this.tKeyUpdateFailed(), undefined, { duration: 4000 });
    }
  }

  async saveWebSearchKey(): Promise<void> {
    const input = this.webSearchKeyInput()?.nativeElement;
    const apiKey = input?.value ?? '';
    if (!apiKey.trim()) {
      this.snackBar.open(this.tApiKeyRequired(), undefined, { duration: 4000 });
      return;
    }
    try {
      await this.configService.setWebSearchKey(apiKey);
      if (input) {
        input.value = '';
      }
      this.snackBar.open(this.tApiKeySaved(), undefined, { duration: 3000, panelClass: 'df-snackbar' });
    } catch (error) {
      if (error instanceof ConfigValidationError) {
        this.snackBar.open(`${this.tValidationRejected()}: ${this.validationText(error)}`, undefined, { duration: 6000 });
        return;
      }
      this.snackBar.open(this.tKeyUpdateFailed(), undefined, { duration: 4000 });
    }
  }

  async removeWebSearchKey(): Promise<void> {
    const dialogRef = this.dialog.open(ConfirmDialogComponent, {
      width: '420px',
      data: {
        titleKey: 'settings.apiKeyRemove',
        messageKey: 'settings.apiKeyRemoveConfirm',
        confirmKey: 'settings.apiKeyRemove',
        confirmColor: 'warn',
      },
    });
    const confirmed = (await firstValueFrom(dialogRef.afterClosed())) as boolean | undefined;
    if (!confirmed) {
      return;
    }
    try {
      await this.configService.deleteWebSearchKey();
      this.snackBar.open(this.tApiKeyRemoved(), undefined, { duration: 3000, panelClass: 'df-snackbar' });
    } catch {
      this.snackBar.open(this.tKeyUpdateFailed(), undefined, { duration: 4000 });
    }
  }

  cancel(): void {
    this.discarding = true;
    void this.router.navigate(['/']);
  }

  retry(): void {
    this.appliedEtag = null;
    this.forcePrefill = true;
    this.configRes.reload();
    this.keyStatusRes.reload();
    void this.refreshKeyStatus();
  }

  /** Loads the key status for the staged provider/scope (or the saved pair). */
  private async refreshKeyStatus(provider = this.aiProvider(), scope = this.aiKeyScope()): Promise<void> {
    if (!provider) {
      this.keyStatusForStaged.set(undefined);
      this.keyStatusLoadError.set(false);
      return;
    }
    try {
      const status = await this.configService.loadKeyStatus(provider, scope);
      if (this.aiProvider() === provider && this.aiKeyScope() === scope) {
        this.keyStatusForStaged.set(status);
        this.keyStatusLoadError.set(false);
      }
    } catch {
      if (this.aiProvider() === provider && this.aiKeyScope() === scope) {
        this.keyStatusForStaged.set(undefined);
        this.keyStatusLoadError.set(true);
      }
    }
  }

  async refresh(): Promise<void> {
    if (this.canDeactivate()) {
      this.retry();
      return;
    }
    const dialogRef = this.dialog.open(UnsavedChangesDialogComponent, { width: '420px' });
    const result = (await firstValueFrom(dialogRef.afterClosed())) as UnsavedChangesDialogResult | undefined;
    if (result === 'leave') {
      this.discarding = true;
      this.retry();
    }
  }

  private updateTemplate(index: number, patch: Partial<ProjectConfigTemplate>): void {
    this.templates.update(rows => rows.map((row, i) => (i === index ? { ...row, ...patch } : row)));
  }

  private swap(rows: ProjectConfigTemplate[], from: number, to: number): ProjectConfigTemplate[] {
    if (from < 0 || to < 0 || from >= rows.length || to >= rows.length || from === to) {
      return rows;
    }
    const next = [...rows];
    const moved = next[from];
    const displaced = next[to];
    if (!moved || !displaced) {
      return rows;
    }
    next[from] = displaced;
    next[to] = moved;
    return next;
  }

  private applySaved(updated: ConfigResource): void {
    this.adrDir.set(updated.config.adrDir);
    this.attachmentMaxSizeMb.set(Math.round(updated.config.attachments.maxFileBytes / (BYTES_PER_MB)));
    this.templates.set(updated.config.templates.map(template => ({ ...template })));
    this.labels.set([...updated.config.labels]);
    this.newLabel.set('');
    this.labelError.set(null);
    this.aiProvider.set(updated.config.aiProvider);
    this.aiKeyScope.set(updated.config.aiKeyScope ?? 'global');
    this.aiOpencodePlan.set(this.resolvedPlan(updated.config.aiProvider, updated.config.aiOpencodePlan));
    this.aiBaseUrl.set(updated.config.aiBaseUrl ?? '');
    this.aiEnabled.set(updated.config.aiEnabled);
    this.watcherEnabled.set(updated.config.watcherEnabled ?? true);
    this.sidecarAutoUpdate.set(updated.config.sidecarAutoUpdate ?? true);
    this.autoKeepOldest.set(updated.config.aiAutoKeepOldestChanges ?? true);
    this.aiEmbeddingModel.set(updated.config.aiEmbeddingModel);
    this.aiChatModel.set(updated.config.aiChatModel);
    this.aiSummaryModel.set(updated.config.aiSummaryModel);
    this.aiSearchModel.set(updated.config.aiSearchModel ?? updated.config.aiChatModel);
    this.aiChatSystemPrompt.set(updated.config.aiChatSystemPrompt);
    this.aiSearchPrompt.set(updated.config.aiSearchPrompt ?? '');
    this.aiSearchAnswerPrompt.set(updated.config.aiSearchAnswerPrompt ?? '');
    this.aiCostCapUsd.set(updated.config.aiCostCapUsd);
    this.aiRunTimeoutSeconds.set(updated.config.aiRunTimeoutSeconds);
    this.aiCostCapDisplay.set(String(updated.config.aiCostCapUsd));
    this.aiRunTimeoutDisplay.set(String(updated.config.aiRunTimeoutSeconds));
    this.aiWebSearchProvider.set(updated.config.aiWebSearchProvider);
    this.embeddingModelDisplay.set(updated.config.aiEmbeddingModel);
    this.chatModelDisplay.set(updated.config.aiChatModel);
    this.summaryModelDisplay.set(updated.config.aiSummaryModel);
    this.searchModelDisplay.set(updated.config.aiSearchModel ?? updated.config.aiChatModel);
    this.takeSnapshot();
    this.appliedEtag = updated.etag;
    this.configRes.set(updated);
  }

  /**
   * Keeps the newer live edits when the form changed while the save request was
   * in flight; the submitted snapshot becomes the dirty baseline.
   */
  private applySavedPreservingEdits(updated: ConfigResource, submittedSnapshot: string): void {
    this.initialSnapshot.set(submittedSnapshot);
    this.appliedEtag = updated.etag;
    this.configRes.set(updated);
  }

  private serialize(): string {
    return JSON.stringify({
      adrDir: this.adrDir(),
      attachments: { maxFileBytes: Math.round(this.attachmentMaxSizeMb() * BYTES_PER_MB) },
      labels: this.labels(),
      templates: this.templates(),
      aiProvider: this.aiProvider(),
      aiOpencodePlan: this.aiOpencodePlan(),
      aiBaseUrl: this.aiBaseUrl().trim(),
      aiKeyScope: this.aiKeyScope(),
      aiEnabled: this.aiEnabled(),
      watcherEnabled: this.watcherEnabled(),
      sidecarAutoUpdate: this.sidecarAutoUpdate(),
      aiAutoKeepOldestChanges: this.autoKeepOldest(),
      aiEmbeddingModel: this.aiEmbeddingModel(),
      aiChatModel: this.aiChatModel(),
      aiSummaryModel: this.aiSummaryModel(),
      aiSearchModel: this.aiSearchModel(),
      aiChatSystemPrompt: this.aiChatSystemPrompt(),
      aiSearchPrompt: this.aiSearchPrompt(),
      aiSearchAnswerPrompt: this.aiSearchAnswerPrompt(),
      aiCostCapUsd: this.aiCostCapUsd(),
      aiRunTimeoutSeconds: this.aiRunTimeoutSeconds(),
      aiWebSearchProvider: this.aiWebSearchProvider(),
    });
  }

  private takeSnapshot(): void {
    this.initialSnapshot.set(this.serialize());
    this.snapshotReady.set(true);
  }

  /**
   * Parses a numeric input. Empty and non-numeric values collapse to 0, which
   * disables the limit; negatives are invalid and handled by
   * {@link limitsInvalid} while the raw text is still shown.
   */
  private parseNonNegativeNumber(raw: string): number {
    const numeric = Number(raw.trim());
    return Number.isFinite(numeric) && numeric > 0 ? numeric : 0;
  }

  /** Empty is valid (0 = disabled); anything below 0 or non-numeric is not. */
  private isLimitInvalid(raw: string): boolean {
    const text = raw.trim();
    if (text === '') {
      return false;
    }
    const numeric = Number(text);
    return !Number.isFinite(numeric) || numeric < 0;
  }

  private validationText(error: ConfigValidationError): string {
    return error.message.startsWith('errors.') ? this.transloco.translate(error.message) : error.message;
  }

  private errorMessage(error: unknown): string | null {
    if (error === null || error === undefined) {
      return null;
    }
    return error instanceof Error ? error.message : 'errors.config.loadFailed';
  }

  private filterModels(models: AIModelOption[], search: string): AIModelOption[] {
    const query = search.trim().toLowerCase();
    if (query === '') {
      return models;
    }
    return models.filter(model =>
      [model.id, model.name, model.description ?? ''].some(value => value.toLowerCase().includes(query)),
    );
  }

  private pricePerMillion(price: string): string {
    const numeric = Number(price);
    return Number.isFinite(numeric) && numeric >= 0 ? `$${(numeric * PRICE_TOKEN_UNIT).toFixed(PRICE_DECIMALS)}` : '—';
  }

  /**
   * Classifies one selected model against a successfully loaded catalog. An
   * empty or failed catalog cannot prove a model is gone, so it stays "ok".
   */
  private modelState(models: AIModelOption[], id: string): 'ok' | 'missing' | 'unavailable' {
    if (!this.catalogLoaded() || this.modelCatalogError() || this.aiProvider() === '' || !this.activeProviderHasCatalog()) {
      return 'ok';
    }
    const model = models.find(candidate => candidate.id === id);
    if (model === undefined) {
      return 'missing';
    }
    return model.available === false ? 'unavailable' : 'ok';
  }

  private async loadModelCatalogs(): Promise<void> {
    const token = ++this.catalogRequestToken;
    if (this.aiProvider() === '' || !this.activeProviderHasCatalog()) {
      this.embeddingModels.set([]);
      this.chatModels.set([]);
      this.modelCatalogError.set(false);
      this.catalogLoaded.set(true);
      return;
    }
    const provider = this.aiProvider();
    const plan = this.aiOpencodePlan();
    const baseUrl = this.activeProviderSupportsBaseURL() ? this.aiBaseUrl().trim() : '';
    const options = baseUrl === '' ? { provider, plan } : { provider, plan, baseUrl };
    const [embedding, chat] = await Promise.allSettled([
      this.configService.listAiModels('embedding', options),
      this.configService.listAiModels('chat', options),
    ]);
    // A later provider switch owns the catalog; never apply a stale response.
    if (token !== this.catalogRequestToken) {
      return;
    }
    if (embedding.status === 'fulfilled') {
      this.embeddingModels.set(embedding.value);
    }
    if (chat.status === 'fulfilled') {
      this.chatModels.set(chat.value);
    }
    this.modelCatalogError.set(embedding.status === 'rejected' || chat.status === 'rejected');
    this.catalogLoaded.set(true);
  }

  private async reloadModelCatalogsAsync(): Promise<void> {
    this.modelCatalogError.set(false);
    this.catalogLoaded.set(false);
    await this.loadModelCatalogs();
  }

  reloadModelCatalogs(): void {
    void this.reloadModelCatalogsAsync();
  }

  toggleKeyVisible(): void { this.keyVisible.update((v) => !v); }

  toggleWebSearchKeyVisible(): void { this.webSearchKeyVisible.update((v) => !v); }
}
