import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { computed, signal, type WritableSignal } from '@angular/core';
import { TestBed, type ComponentFixture } from '@angular/core/testing';
import { Title } from '@angular/platform-browser';
import { provideNoopAnimations } from '@angular/platform-browser/animations';
import { ExportPageComponent } from './export-page.component';
import { ExportService } from '../../core/export.service';
import { translocoProviders } from '../../core/transloco.config';
import type {
  ExportCatalog,
  ExportDownload,
  ExportFailure,
  ExportJobStatus,
  ExportSiteRequest,
} from '../../core/model/export.model';

const CATALOG: ExportCatalog = {
  items: [
    {
      id: 'a1',
      title: 'Alpha accepted',
      status: 'accepted',
      date: '2026-01-01',
      summaryState: 'current',
    },
    {
      id: 'b1',
      title: 'Beta proposed',
      status: 'proposed',
      date: '2026-02-01',
      summaryState: 'missing',
      notes: 'Do not publish the partner token.',
      decisionMakers: [{ name: 'Ada', email: 'ada@example.com' }],
    },
  ],
  edges: [{ from: 'b1', to: 'a1', kind: 'body' }],
  unresolved: [],
  aiAvailable: true,
  summaryModel: 'test-model',
};

interface Harness {
  fixture: ComponentFixture<ExportPageComponent>;
  catalog: WritableSignal<ExportCatalog>;
  job: WritableSignal<ExportJobStatus | null>;
  catalogError: WritableSignal<ExportFailure | null>;
  jobError: WritableSignal<ExportFailure | null>;
  expired: WritableSignal<boolean>;
  starting: WritableSignal<boolean>;
  loadCatalog: ReturnType<typeof vi.fn>;
  start: ReturnType<typeof vi.fn>;
  cancel: ReturnType<typeof vi.fn>;
  download: ReturnType<typeof vi.fn>;
  openPrint: ReturnType<typeof vi.fn>;
  resetJob: ReturnType<typeof vi.fn>;
}

function jobStatus(partial: Partial<ExportJobStatus> = {}): ExportJobStatus {
  return {
    jobId: 'job-1',
    status: 'running',
    progress: { stage: 'render', completed: 1, total: 2 },
    warnings: [],
    ...partial,
  };
}

function createHarness(items: ExportCatalog['items'] = CATALOG.items): Harness {
  TestBed.resetTestingModule();
  const catalog = signal<ExportCatalog>({ ...CATALOG, items });
  const job = signal<ExportJobStatus | null>(null);
  const catalogError = signal<ExportFailure | null>(null);
  const jobError = signal<ExportFailure | null>(null);
  const expired = signal(false);
  const starting = signal(false);
  const cancelling = signal(false);
  const downloading = signal(false);
  const jobActive = computed(
    () =>
      starting() ||
      job()?.status === 'queued' ||
      job()?.status === 'running',
  );
  const canDownload = computed(() => job()?.status === 'succeeded');
  const loadCatalog = vi.fn(() => Promise.resolve());
  const start = vi.fn((_request: ExportSiteRequest) =>
    Promise.resolve({ jobId: 'job-1', statusUrl: '/api/export/jobs/job-1' }),
  );
  const cancel = vi.fn(() => Promise.resolve());
  const download = vi.fn((): Promise<ExportDownload | undefined> => Promise.resolve(undefined));
  const openPrint = vi.fn((): Promise<string | undefined> => Promise.resolve('/api/export/jobs/job-1/print'));
  const resetJob = vi.fn();

  TestBed.configureTestingModule({
    providers: [
      ...translocoProviders,
      provideNoopAnimations(),
      { provide: Title, useValue: { setTitle: vi.fn() } },
      {
        provide: ExportService,
        useValue: {
          catalog,
          catalogLoading: signal(false),
          catalogLoaded: computed(() => true),
          catalogError,
          job,
          jobError,
          expired,
          starting,
          cancelling,
          downloading,
          jobActive,
          canDownload,
          loadCatalog,
          start,
          cancel,
          download,
          openPrint,
          resetJob,
        },
      },
    ],
  });

  const fixture = TestBed.createComponent(ExportPageComponent);
  fixture.detectChanges();
  return {
    fixture,
    catalog,
    job,
    catalogError,
    jobError,
    expired,
    starting,
    loadCatalog,
    start,
    cancel,
    download,
    openPrint,
    resetJob,
  };
}

function checkbox(fixture: ComponentFixture<ExportPageComponent>, testId: string): HTMLInputElement {
  const host = fixture.nativeElement.querySelector(`[data-testid="${testId}"]`) as HTMLElement | null;
  const input = host?.querySelector('input[type="checkbox"]');
  if (!(input instanceof HTMLInputElement)) {
    throw new Error(`checkbox ${testId} not found`);
  }
  return input;
}

function radio(fixture: ComponentFixture<ExportPageComponent>, testId: string): HTMLInputElement {
  const host = fixture.nativeElement.querySelector(`[data-testid="${testId}"]`) as HTMLElement | null;
  const input = host?.querySelector('input[type="radio"]');
  if (!(input instanceof HTMLInputElement)) {
    throw new Error(`radio ${testId} not found`);
  }
  return input;
}

function button(fixture: ComponentFixture<ExportPageComponent>, testId: string): HTMLButtonElement {
  const element = fixture.nativeElement.querySelector(`[data-testid="${testId}"]`) as HTMLElement | null;
  if (!(element instanceof HTMLButtonElement)) {
    throw new Error(`button ${testId} not found`);
  }
  return element;
}

function text(fixture: ComponentFixture<ExportPageComponent>, testId: string): string {
  const element = fixture.nativeElement.querySelector(`[data-testid="${testId}"]`) as HTMLElement | null;
  return element?.textContent ?? '';
}

describe('ExportPageComponent', () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    TestBed.resetTestingModule();
  });

  it('starts with the accepted-only selection and never calls a plan endpoint', () => {
    const fetchSpy = vi.fn();
    vi.stubGlobal('fetch', fetchSpy);
    const harness = createHarness();

    expect(harness.loadCatalog).toHaveBeenCalledOnce();
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(harness.start).not.toHaveBeenCalled();
    expect(text(harness.fixture, 'export-selection-count')).toContain('1 of 2');
    expect(checkbox(harness.fixture, 'export-adr-a1').checked).toBe(true);
    expect(checkbox(harness.fixture, 'export-adr-b1').checked).toBe(false);
    expect(button(harness.fixture, 'export-start').disabled).toBe(true);
    vi.unstubAllGlobals();
  });

  it('shows the publishing warning and requires acknowledgment before starting', async () => {
    const harness = createHarness();

    expect(text(harness.fixture, 'export-warning')).toContain('Before you publish');
    expect(text(harness.fixture, 'export-metadata-disclosure')).toContain('notes');
    expect(text(harness.fixture, 'export-notes-b1')).toContain('Contains notes');

    button(harness.fixture, 'export-start').click();
    await Promise.resolve();
    expect(harness.start).not.toHaveBeenCalled();

    checkbox(harness.fixture, 'export-ack').click();
    harness.fixture.detectChanges();
    expect(button(harness.fixture, 'export-start').disabled).toBe(false);

    button(harness.fixture, 'export-start').click();
    await vi.waitFor(() => expect(harness.start).toHaveBeenCalledOnce());
    const request = harness.start.mock.calls[0]?.[0] as ExportSiteRequest;
    expect(request).toEqual({
      statuses: ['accepted'],
      include: [],
      exclude: [],
      summaries: 'auto',
      title: undefined,
      language: 'en',
      search: true,
      format: 'zip',
    });
  });

  it('switches to print, hides search, and prepares a print-only request', async () => {
    const harness = createHarness();
    checkbox(harness.fixture, 'export-ack').click();
    radio(harness.fixture, 'export-format-print').click();
    harness.fixture.detectChanges();

    expect(harness.fixture.nativeElement.querySelector('[data-testid="export-search"]')).toBeNull();
    expect(text(harness.fixture, 'export-format-hint')).toContain('Print prepares');
    expect(button(harness.fixture, 'export-start').textContent).toContain('Prepare print view');

    button(harness.fixture, 'export-start').click();
    await vi.waitFor(() => expect(harness.start).toHaveBeenCalledOnce());
    const request = harness.start.mock.calls[0]?.[0] as ExportSiteRequest;
    expect(request.format).toBe('print');
    expect(request.search).toBe(false);
  });

  it('shows Open print view instead of Download ZIP for a print job', () => {
    const harness = createHarness();
    radio(harness.fixture, 'export-format-print').click();
    harness.job.set(jobStatus({ status: 'succeeded', progress: { stage: 'done', completed: 2, total: 2 }, printUrl: '/api/export/jobs/job-1/print' }));
    harness.fixture.detectChanges();

    expect(harness.fixture.nativeElement.querySelector('[data-testid="export-open-print"]')).not.toBeNull();
    expect(harness.fixture.nativeElement.querySelector('[data-testid="export-download"]')).toBeNull();
    expect(harness.fixture.nativeElement.querySelector('[data-testid="export-restyle-hint"]')).toBeNull();
    expect(text(harness.fixture, 'export-job-succeeded')).toContain('print view is ready');
  });

  it('opens the prepared print view in a new tab', async () => {
    const harness = createHarness();
    radio(harness.fixture, 'export-format-print').click();
    harness.job.set(jobStatus({ status: 'succeeded', progress: { stage: 'done', completed: 2, total: 2 }, printUrl: '/api/export/jobs/job-1/print' }));
    harness.fixture.detectChanges();

    const tab = {
      opener: {},
      location: { href: '' },
      addEventListener: vi.fn(),
      close: vi.fn(),
      focus: vi.fn(),
      print: vi.fn(),
    };
    const openSpy = vi.spyOn(window, 'open').mockReturnValue(tab as unknown as Window);

    button(harness.fixture, 'export-open-print').click();
    await vi.waitFor(() => expect(harness.openPrint).toHaveBeenCalledOnce());
    await vi.waitFor(() => expect(tab.location.href).toBe('/api/export/jobs/job-1/print'));
    expect(tab.opener).toBeNull();
    openSpy.mockRestore();
  });

  it('adds a proposed ADR and locks its accepted target with a referrer reason', async () => {
    const harness = createHarness();

    checkbox(harness.fixture, 'export-adr-b1').click();
    harness.fixture.detectChanges();

    expect(checkbox(harness.fixture, 'export-adr-b1').checked).toBe(true);
    expect(checkbox(harness.fixture, 'export-adr-a1').checked).toBe(true);
    expect(checkbox(harness.fixture, 'export-adr-a1').disabled).toBe(true);
    expect(text(harness.fixture, 'export-selection-count')).toContain('2 of 2');
    expect(text(harness.fixture, 'export-lock-a1')).toContain('Beta proposed');
    expect(text(harness.fixture, 'export-reason-b1')).toContain('Selected explicitly');
    expect(checkbox(harness.fixture, 'export-adr-a1').getAttribute('aria-describedby')).toBe(
      'export-lock-a1',
    );

    checkbox(harness.fixture, 'export-adr-b1').click();
    harness.fixture.detectChanges();

    expect(checkbox(harness.fixture, 'export-adr-a1').disabled).toBe(false);
    expect(checkbox(harness.fixture, 'export-adr-a1').checked).toBe(true);
    expect(text(harness.fixture, 'export-selection-count')).toContain('1 of 2');
  });

  it('re-includes and locks an excluded target when a new selection references it', () => {
    const harness = createHarness();

    checkbox(harness.fixture, 'export-adr-a1').click();
    harness.fixture.detectChanges();
    expect(text(harness.fixture, 'export-selection-count')).toContain('0 of 2');

    checkbox(harness.fixture, 'export-adr-b1').click();
    harness.fixture.detectChanges();

    expect(text(harness.fixture, 'export-selection-count')).toContain('2 of 2');
    expect(checkbox(harness.fixture, 'export-adr-a1').checked).toBe(true);
    expect(checkbox(harness.fixture, 'export-adr-a1').disabled).toBe(true);
    expect(text(harness.fixture, 'export-blocked-excludes')).toContain('stays included');
  });

  it('adds a linked non-accepted ADR by reference and locks it', () => {
    const harness = createHarness();
    harness.catalog.update((catalog) => ({
      ...catalog,
      edges: [{ from: 'a1', to: 'b1', kind: 'body' }],
    }));
    harness.fixture.detectChanges();

    expect(text(harness.fixture, 'export-selection-count')).toContain('2 of 2');
    expect(checkbox(harness.fixture, 'export-adr-b1').checked).toBe(true);
    expect(checkbox(harness.fixture, 'export-adr-b1').disabled).toBe(true);
    expect(text(harness.fixture, 'export-reference-count')).toContain('1');
    expect(text(harness.fixture, 'export-reason-b1')).toContain('Included by reference');
    expect(text(harness.fixture, 'export-lock-b1')).toContain('Alpha accepted');
    expect(harness.start).not.toHaveBeenCalled();
  });

  it('clears the selection to zero and disables Start without calling the service', () => {
    const harness = createHarness();
    checkbox(harness.fixture, 'export-ack').click();
    harness.fixture.detectChanges();

    button(harness.fixture, 'export-clear').click();
    harness.fixture.detectChanges();

    expect(text(harness.fixture, 'export-selection-count')).toContain('0 of 2');
    expect(harness.fixture.nativeElement.querySelector('[data-testid="export-empty-selection"]')).not.toBeNull();
    expect(button(harness.fixture, 'export-start').disabled).toBe(true);
    expect(harness.start).not.toHaveBeenCalled();
  });

  it('selects all statuses with the bulk action', () => {
    const harness = createHarness();

    button(harness.fixture, 'export-select-all').click();
    harness.fixture.detectChanges();

    expect(text(harness.fixture, 'export-selection-count')).toContain('2 of 2');
    expect(checkbox(harness.fixture, 'export-adr-b1').checked).toBe(true);
    expect(checkbox(harness.fixture, 'export-status-all').checked).toBe(true);
    expect(checkbox(harness.fixture, 'export-adr-a1').disabled).toBe(true);
  });

  it('sends summary mode, language, search, and title options', async () => {
    const harness = createHarness();
    checkbox(harness.fixture, 'export-ack').click();
    radio(harness.fixture, 'export-summary-require').click();
    radio(harness.fixture, 'export-language-de').click();
    checkbox(harness.fixture, 'export-search').click();
    harness.fixture.detectChanges();

    const input = harness.fixture.nativeElement.querySelector(
      '[data-testid="export-site-title"]',
    ) as HTMLInputElement;
    input.value = 'Team decisions';
    input.dispatchEvent(new Event('input'));
    harness.fixture.detectChanges();

    button(harness.fixture, 'export-start').click();
    await vi.waitFor(() => expect(harness.start).toHaveBeenCalledOnce());

    const request = harness.start.mock.calls[0]?.[0] as ExportSiteRequest;
    expect(request.summaries).toBe('require');
    expect(request.language).toBe('de');
    expect(request.search).toBe(false);
    expect(request.title).toBe('Team decisions');
  });

  it('shows job progress, cancel, and download actions', async () => {
    const harness = createHarness();
    harness.job.set(jobStatus());
    harness.fixture.detectChanges();

    expect(text(harness.fixture, 'export-job-status')).toContain('Running');
    expect(text(harness.fixture, 'export-job-status')).toContain('Rendering pages');
    expect(harness.fixture.nativeElement.querySelector('[data-testid="export-progress"]')).not.toBeNull();
    expect(harness.fixture.nativeElement.querySelector('[data-testid="export-cancel"]')).not.toBeNull();

    button(harness.fixture, 'export-cancel').click();
    await vi.waitFor(() => expect(harness.cancel).toHaveBeenCalledOnce());

    const createObjectURL = vi.fn(() => 'blob:test');
    const revokeObjectURL = vi.fn();
    Object.defineProperty(URL, 'createObjectURL', {
      value: createObjectURL,
      configurable: true,
      writable: true,
    });
    Object.defineProperty(URL, 'revokeObjectURL', {
      value: revokeObjectURL,
      configurable: true,
      writable: true,
    });
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined);
    harness.download.mockResolvedValue({ blob: new Blob(['PK']), filename: 'adr-site.zip' });

    harness.job.set(jobStatus({ status: 'succeeded', progress: { stage: 'done', completed: 2, total: 2 } }));
    harness.fixture.detectChanges();
    button(harness.fixture, 'export-download').click();
    await vi.waitFor(() => expect(harness.download).toHaveBeenCalledOnce());

    expect(createObjectURL).toHaveBeenCalledOnce();
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:test');
    expect(click).toHaveBeenCalledOnce();
  });

  it('renders failed job data with a localized explanation', () => {
    const harness = createHarness();
    harness.job.set(
      jobStatus({
        status: 'failed',
        error: { code: 'summaries_required', message: 'no provider' },
      }),
    );
    harness.fixture.detectChanges();

    expect(text(harness.fixture, 'export-job-failed')).toContain(
      'Required summaries are unavailable for this selection.',
    );
    expect(text(harness.fixture, 'export-job-failed')).toContain('summaries_required');
  });

  it('shows the restart state after expiry and resets the job', () => {
    const harness = createHarness();
    harness.expired.set(true);
    harness.fixture.detectChanges();

    expect(text(harness.fixture, 'export-expired')).toContain('expired');
    button(harness.fixture, 'export-restart').click();
    expect(harness.resetJob).toHaveBeenCalledOnce();
  });

  it('shows a catalog error with retry', () => {
    const harness = createHarness();
    harness.catalogError.set({ key: 'export.errors.unavailable', status: 503, message: 'down' });
    harness.fixture.detectChanges();

    expect(text(harness.fixture, 'export-catalog-error')).toContain('temporarily unavailable');
    button(harness.fixture, 'export-retry').click();
    expect(harness.loadCatalog).toHaveBeenCalledTimes(2);
  });

  it('renders the empty corpus state without a selection form', () => {
    const harness = createHarness([]);

    expect(text(harness.fixture, 'export-empty')).toContain('No ADRs to export');
    expect(harness.fixture.nativeElement.querySelector('[data-testid="export-warning"]')).toBeNull();
    expect(harness.fixture.nativeElement.querySelector('[data-testid="export-start"]')).toBeNull();
    expect(harness.start).not.toHaveBeenCalled();
  });

  it('shows an AI-unavailable explanation when no provider is configured', () => {
    const harness = createHarness();
    harness.catalog.update((catalog) => ({ ...catalog, aiAvailable: false }));
    harness.fixture.detectChanges();

    expect(text(harness.fixture, 'export-ai-unavailable')).toContain('No AI provider');
  });
});
