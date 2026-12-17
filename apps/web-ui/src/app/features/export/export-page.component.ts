import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  computed,
  effect,
  inject,
  signal,
  viewChild,
  type ElementRef,
} from '@angular/core';
import { DOCUMENT } from '@angular/common';
import { Title } from '@angular/platform-browser';
import { TranslocoPipe, TranslocoService, translateSignal } from '@jsverse/transloco';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule, type MatCheckboxChange } from '@angular/material/checkbox';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatRadioModule } from '@angular/material/radio';
import { ExportService } from '../../core/export.service';
import { computeExportSelection } from '../../core/export-selection';
import { printWhenReady } from '../../core/print-view';
import { PageHeadlineService } from '../../core/page-headline.service';
import {
  EXPORT_STATUS_ORDER,
  type ExportAdrStatus,
  type ExportCatalogItem,
  type ExportFailure,
  type ExportFormat,
  type ExportJobStatus,
  type ExportSiteRequest,
  type ExportSummaryMode,
} from '../../core/model/export.model';

interface ExportGroup {
  status: ExportAdrStatus;
  items: ExportCatalogItem[];
}

const PERCENT = 100;
const JOB_STAGES = [
  'queued',
  'selection',
  'summaries',
  'rendering',
  'packaging',
  'complete',
  'render',
  'zip',
  'finalize',
  'done',
] as const;
const KNOWN_JOB_WARNINGS = ['unresolvedReference', 'missingAttachment', 'summariesOmitted'];

/**
 * Static ADR site export page.
 *
 * The catalog and the local selection helper drive the whole form; the page
 * never calls the plan endpoint (especially not for an empty selection). Only
 * starting a job talks to the exporter, which recomputes the selection
 * authoritatively and reports progress, warnings, and stable failures.
 */
@Component({
  selector: 'df-export-page',
  standalone: true,
  imports: [
    TranslocoPipe,
    MatButtonModule,
    MatCheckboxModule,
    MatFormFieldModule,
    MatIconModule,
    MatInputModule,
    MatProgressBarModule,
    MatProgressSpinnerModule,
    MatRadioModule,
  ],
  templateUrl: './export-page.component.html',
  styleUrl: './export-page.component.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ExportPageComponent {
  readonly exportService = inject(ExportService);
  private readonly pageHeadline = inject(PageHeadlineService);
  private readonly titleService = inject(Title);
  private readonly transloco = inject(TranslocoService);
  private readonly document = inject(DOCUMENT);
  private readonly destroyRef = inject(DestroyRef);
  private cancelPrint?: () => void;

  private readonly tTitle = translateSignal('export.title');
  private readonly tPageTitle = translateSignal('export.pageTitle');
  private readonly jobPanel = viewChild<ElementRef<HTMLElement>>('jobPanel');

  readonly statusOrder = EXPORT_STATUS_ORDER;
  readonly catalog = this.exportService.catalog;
  readonly job = this.exportService.job;
  readonly jobActive = this.exportService.jobActive;
  readonly starting = this.exportService.starting;
  readonly cancelling = this.exportService.cancelling;
  readonly downloading = this.exportService.downloading;

  readonly filter = signal('');
  readonly statuses = signal<readonly string[]>(['accepted']);
  readonly allStatuses = signal(false);
  readonly include = signal<readonly string[]>([]);
  readonly exclude = signal<readonly string[]>([]);
  readonly acknowledged = signal(false);
  readonly summaryMode = signal<ExportSummaryMode>('auto');
  readonly searchEnabled = signal(true);
  readonly siteTitle = signal('');
  readonly language = signal<'en' | 'de'>('en');
  readonly format = signal<ExportFormat>('zip');

  readonly isPrint = computed(() => this.format() === 'print');
  readonly printSucceeded = computed(
    () => this.isPrint() && this.job()?.status === 'succeeded',
  );

  readonly selection = computed(() =>
    computeExportSelection(this.catalog(), {
      statuses: this.allStatuses() ? ['all'] : this.statuses(),
      include: this.include(),
      exclude: this.exclude(),
    }),
  );

  readonly selectedCount = computed(() => this.selection().includedIds.length);
  readonly referenceCount = computed(
    () =>
      this.selection().includedIds.filter((id) => this.selection().reasons[id] === 'reference')
        .length,
  );
  readonly startDisabled = computed(
    () => !this.acknowledged() || this.selection().empty || this.jobActive(),
  );
  readonly canCancel = computed(() => {
    const state = this.job()?.status;
    return (state === 'queued' || state === 'running') && !this.cancelling();
  });
  readonly progressPercent = computed(() => {
    const progress = this.job()?.progress;
    if (progress === undefined || progress.total <= 0) {
      return 0;
    }
    return Math.min(PERCENT, Math.round((progress.completed / progress.total) * PERCENT));
  });
  readonly blockedExcludes = computed(() =>
    Object.entries(this.selection().blockedExcludes).map(([id, referrers]) => ({
      id,
      title: this.itemTitle(id),
      referrers: referrers.map((referrer) => this.itemTitle(referrer)).join(', '),
    })),
  );
  readonly localWarnings = computed(() => this.selection().warnings);

  private readonly itemById = computed(
    () => new Map(this.catalog().items.map((item) => [item.id, item])),
  );

  readonly groups = computed<ExportGroup[]>(() => {
    const query = this.filter().trim().toLocaleLowerCase();
    const matching = this.catalog().items.filter((item) => {
      if (query === '') {
        return true;
      }
      return (
        item.title.toLocaleLowerCase().includes(query) ||
        item.id.toLocaleLowerCase().includes(query) ||
        item.status.includes(query)
      );
    });
    return this.statusOrder
      .map((status) => ({
        status,
        items: matching
          .filter((item) => item.status === status)
          .sort((a, b) => compareCatalogItems(a, b)),
      }))
      .filter((group) => group.items.length > 0);
  });

  constructor() {
    effect(() => this.pageHeadline.setHeadline(this.tTitle()));
    effect(() => this.titleService.setTitle(this.tPageTitle()));
    this.language.set(this.transloco.getActiveLang() === 'de' ? 'de' : 'en');
    this.destroyRef.onDestroy(() => this.cancelPrint?.());
    void this.exportService.loadCatalog();
  }

  isStatusSeed(item: ExportCatalogItem): boolean {
    return this.allStatuses() || this.statuses().includes(item.status);
  }

  statusChecked(status: ExportAdrStatus): boolean {
    return this.allStatuses() || this.statuses().includes(status);
  }

  toggleAllStatuses(event: MatCheckboxChange): void {
    this.allStatuses.set(event.checked);
    this.statuses.set(event.checked ? [...EXPORT_STATUS_ORDER] : []);
  }

  toggleStatus(status: ExportAdrStatus, event: MatCheckboxChange): void {
    const next = new Set(this.statuses());
    if (event.checked) {
      next.add(status);
    } else {
      next.delete(status);
    }
    this.statuses.set([...next]);
    this.allStatuses.set(next.size === EXPORT_STATUS_ORDER.length);
  }

  isIncluded(id: string): boolean {
    return this.selection().included.has(id);
  }

  lockReferrers(id: string): readonly string[] {
    return this.selection().locked[id] ?? [];
  }

  isLocked(id: string): boolean {
    return this.lockReferrers(id).length > 0;
  }

  roleCount(item: ExportCatalogItem): number {
    return (item.decisionMakers?.length ?? 0) + (item.consulted?.length ?? 0) + (item.informed?.length ?? 0);
  }

  rowDisabled(id: string): boolean {
    return this.jobActive() || this.isLocked(id);
  }

  lockNoteId(id: string): string {
    return this.isLocked(id) ? `export-lock-${id}` : '';
  }

  lockFirstTitle(id: string): string {
    return this.itemTitle(this.lockReferrers(id)[0] ?? '');
  }

  lockMoreCount(id: string): number {
    return Math.max(0, this.lockReferrers(id).length - 1);
  }

  toggleAdr(item: ExportCatalogItem, event: MatCheckboxChange): void {
    if (this.isLocked(item.id)) {
      return;
    }
    if (event.checked) {
      this.exclude.update((ids) => ids.filter((id) => id !== item.id));
      if (!this.isStatusSeed(item)) {
        this.include.update((ids) => (ids.includes(item.id) ? ids : [...ids, item.id]));
      }
      return;
    }
    this.include.update((ids) => ids.filter((id) => id !== item.id));
    if (this.isStatusSeed(item)) {
      this.exclude.update((ids) => (ids.includes(item.id) ? ids : [...ids, item.id]));
    }
  }

  selectAll(): void {
    this.statuses.set([...EXPORT_STATUS_ORDER]);
    this.allStatuses.set(true);
    this.include.set([]);
    this.exclude.set([]);
  }

  clearSelection(): void {
    this.statuses.set([]);
    this.allStatuses.set(false);
    this.include.set([]);
    this.exclude.set([]);
  }

  onFilterInput(event: Event): void {
    this.filter.set(inputValue(event));
  }

  onTitleInput(event: Event): void {
    this.siteTitle.set(inputValue(event));
  }

  setSummaryMode(value: unknown): void {
    if (value === 'off' || value === 'auto' || value === 'require') {
      this.summaryMode.set(value);
    }
  }

  setSiteLanguage(value: unknown): void {
    if (value === 'en' || value === 'de') {
      this.language.set(value);
    }
  }

  setFormat(value: unknown): void {
    if (value === 'zip' || value === 'print') {
      this.format.set(value);
    }
  }

  itemTitle(id: string): string {
    return this.itemById().get(id)?.title ?? id;
  }

  summaryKey(item: ExportCatalogItem): string {
    switch (item.summaryState) {
      case 'current':
        return 'export.selection.summaryAvailable';
      case 'missing':
      case 'stale':
      case 'unavailable':
        return 'export.selection.summaryUnavailable';
      default:
        return 'export.selection.summaryMissing';
    }
  }

  reasonKey(reason: string | undefined): string {
    return reason === undefined ? '' : `export.selection.reasons.${reason}`;
  }

  jobStageKey(): string {
    const stage = this.job()?.progress.stage;
    return stage !== undefined && (JOB_STAGES as readonly string[]).includes(stage)
      ? `export.job.stage.${stage}`
      : 'export.job.stage.unknown';
  }

  jobStatusKey(status: ExportJobStatus['status']): string {
    return `export.job.status.${status}`;
  }

  jobErrorKey(): string {
    const error = this.job()?.error;
    switch (error?.code) {
      case undefined:
      case 'summaries_required':
        return 'export.errors.summariesRequired';
      case 'selection_locked':
        return 'export.errors.selection';
      case 'zip_too_large':
        return 'export.errors.tooLarge';
      case 'print_too_large':
        return 'export.errors.printTooLarge';
      case 'no_adrs':
      case 'no_selection':
        return 'export.errors.noSelection';
      default:
        return 'export.errors.generic';
    }
  }

  warningKey(code: string): string {
    return KNOWN_JOB_WARNINGS.includes(code) ? `export.warnings.${code}` : 'export.warnings.generic';
  }

  failureKey(failure: ExportFailure): string {
    return failure.key;
  }

  async startExport(): Promise<void> {
    if (this.startDisabled()) {
      return;
    }
    const request: ExportSiteRequest = {
      statuses: this.allStatuses() ? ['all'] : [...this.statuses()],
      include: [...this.include()],
      exclude: [...this.selection().effectiveExclude],
      summaries: this.summaryMode(),
      title: this.siteTitle().trim() || undefined,
      language: this.language(),
      search: this.isPrint() ? false : this.searchEnabled(),
      format: this.format(),
    };
    const started = await this.exportService.start(request);
    if (started !== undefined) {
      setTimeout(() => this.jobPanel()?.nativeElement.focus(), 0);
    }
  }

  async cancelExport(): Promise<void> {
    await this.exportService.cancel();
  }

  async downloadExport(): Promise<void> {
    const result = await this.exportService.download();
    if (result === undefined || typeof URL.createObjectURL !== 'function') {
      return;
    }
    const url = URL.createObjectURL(result.blob);
    try {
      const anchor = this.document.createElement('a');
      anchor.href = url;
      anchor.download = result.filename;
      anchor.rel = 'noopener';
      anchor.click();
    } finally {
      URL.revokeObjectURL(url);
    }
  }

  /** Open the print view from the user gesture and best-effort print it. */
  async openPrintView(): Promise<void> {
    const view = typeof window === 'undefined' ? null : window.open('', '_blank');
    if (view) {
      view.opener = null;
      this.showPreparingTab(view);
    }
    const url = await this.exportService.openPrint();
    if (url === undefined) {
      view?.close();
      return;
    }
    if (view === null) {
      if (typeof window !== 'undefined') {
        const opened = window.open(url, '_blank');
        if (opened) {
          opened.opener = null;
          this.cancelPrint = printWhenReady(opened);
        }
      }
      return;
    }
    this.cancelPrint = printWhenReady(view);
    view.location.href = url;
  }

  /** Replace the blank popup with a short status message while it loads. */
  private showPreparingTab(tab: Window): void {
    try {
      const doc = tab.document;
      if (!doc?.body) {
        return;
      }
      doc.title = 'DecisionForge';
      const message = doc.createElement('p');
      message.textContent = this.transloco.translate('export.print.preparing');
      message.style.cssText = 'font: 16px/1.5 system-ui, sans-serif; padding: 2rem; color: #333;';
      doc.body.replaceChildren(message);
    } catch {
      // Blocked or cross-origin: the tab still navigates when the request ends.
    }
  }

  resetJob(): void {
    this.exportService.resetJob();
  }
}

function inputValue(event: Event): string {
  const target = event.target;
  return target instanceof HTMLInputElement ? target.value : '';
}

function compareCatalogItems(a: ExportCatalogItem, b: ExportCatalogItem): number {
  if (a.date !== b.date) {
    return b.date.localeCompare(a.date);
  }
  const titleOrder = a.title.toLocaleLowerCase().localeCompare(b.title.toLocaleLowerCase());
  return titleOrder !== 0 ? titleOrder : a.id.localeCompare(b.id);
}
