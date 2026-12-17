import { Injectable, computed, inject, signal } from '@angular/core';
import { LogService } from './log.service';
import type { ExportRequest as ApiExportRequest } from './api/generated';
import {
  HTTP_BAD_REQUEST,
  HTTP_CONFLICT,
  HTTP_NOT_FOUND,
  HTTP_SERVICE_UNAVAILABLE,
  HTTP_UNPROCESSABLE_ENTITY,
} from './http-status';
import type {
  ExportCatalog,
  ExportCatalogEdge,
  ExportCatalogItem,
  ExportCatalogRoleMember,
  ExportDownload,
  ExportEdgeKind,
  ExportFailure,
  ExportJobError,
  ExportJobProgress,
  ExportJobResult,
  ExportJobStart,
  ExportJobState,
  ExportJobStatus,
  ExportJobWarning,
  ExportSiteRequest,
  ExportSummaryState,
  ExportUnresolvedReference,
} from './model/export.model';

const HTTP_GONE = 410;
const HTTP_PAYLOAD_TOO_LARGE = 413;

/** Initial poll delay; every later poll backs off up to the maximum. */
const POLL_BASE_MS = 500;
const POLL_FACTOR = 1.5;
const POLL_MAX_MS = 3000;
/** Give up after roughly 15 minutes of progress-free polling (the job TTL). */
const MAX_POLL_ATTEMPTS = 300;
const DEFAULT_DOWNLOAD_NAME = 'adr-site.zip';

const EMPTY_CATALOG: ExportCatalog = {
  items: [],
  edges: [],
  unresolved: [],
  aiAvailable: false,
};

/** A failed API call carrying the translation key and server detail. */
class ExportHttpError extends Error {
  constructor(readonly failure: ExportFailure) {
    super(failure.key);
    this.name = 'ExportHttpError';
  }
}

/**
 * Client for the static-site export API.
 *
 * The catalog is loaded once; selection and locks are computed locally by
 * `computeExportSelection`. Starting a job is a `POST` that returns `202`,
 * followed by polling with backoff. Downloads are raw `fetch` calls returning
 * a Blob (the generated client does not model binary bodies), matching
 * `AttachmentService`. A `404` after a restart and a `410` after expiry both
 * become an explicit "start again" state instead of a generic error.
 */
@Injectable({ providedIn: 'root' })
export class ExportService {
  private readonly log = inject(LogService).getInstance('ExportService');

  private readonly catalogSignal = signal<ExportCatalog>(EMPTY_CATALOG);
  private readonly catalogLoadingSignal = signal(false);
  private readonly catalogLoadedSignal = signal(false);
  private readonly catalogErrorSignal = signal<ExportFailure | null>(null);

  private readonly jobSignal = signal<ExportJobStatus | null>(null);
  private readonly jobErrorSignal = signal<ExportFailure | null>(null);
  private readonly expiredSignal = signal(false);
  private readonly startingSignal = signal(false);
  private readonly cancellingSignal = signal(false);
  private readonly downloadingSignal = signal(false);
  private readonly printStartingSignal = signal(false);
  private readonly printErrorSignal = signal<ExportFailure | null>(null);

  private pollTimer: ReturnType<typeof setTimeout> | undefined;
  private pollToken = 0;
  private printToken = 0;

  readonly catalog = this.catalogSignal.asReadonly();
  readonly catalogLoading = this.catalogLoadingSignal.asReadonly();
  readonly catalogLoaded = this.catalogLoadedSignal.asReadonly();
  readonly catalogError = this.catalogErrorSignal.asReadonly();
  readonly job = this.jobSignal.asReadonly();
  readonly jobError = this.jobErrorSignal.asReadonly();
  readonly expired = this.expiredSignal.asReadonly();
  readonly starting = this.startingSignal.asReadonly();
  readonly cancelling = this.cancellingSignal.asReadonly();
  readonly downloading = this.downloadingSignal.asReadonly();
  /** True while the single-ADR print action prepares its transient job. */
  readonly printStarting = this.printStartingSignal.asReadonly();
  /** Failure of the transient print action; never touches the shared job state. */
  readonly printError = this.printErrorSignal.asReadonly();

  readonly jobState = computed<ExportJobState | null>(() => this.job()?.status ?? null);
  readonly jobActive = computed(() => {
    const state = this.jobState();
    return this.startingSignal() || state === 'queued' || state === 'running';
  });
  readonly canDownload = computed(() => this.jobState() === 'succeeded');

  /** Load the catalog once per page visit; the server never calls a model here. */
  async loadCatalog(): Promise<void> {
    if (this.catalogLoadingSignal()) {
      return;
    }
    this.catalogLoadingSignal.set(true);
    this.catalogErrorSignal.set(null);
    try {
      const response = await fetch('/api/export/catalog', {
        headers: { Accept: 'application/json' },
      });
      if (!response.ok) {
        throw new ExportHttpError(await readFailure(response));
      }
      this.catalogSignal.set(normalizeCatalog(await response.json()));
      this.catalogLoadedSignal.set(true);
    } catch (err) {
      this.catalogErrorSignal.set(toFailure(err));
      this.log.warn('loading export catalog failed', err);
    } finally {
      this.catalogLoadingSignal.set(false);
    }
  }

  /** Start a background export job and begin polling its progress. */
  async start(request: ExportSiteRequest): Promise<ExportJobStart | undefined> {
    this.resetJob();
    this.startingSignal.set(true);
    // Compile-time check against the generated OpenAPI type: a renamed wire
    // field must fail the SPA build instead of silently defaulting.
    const body: ApiExportRequest = request;
    try {
      const response = await fetch('/api/export/site', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        body: JSON.stringify(body),
      });
      if (!response.ok) {
        throw new ExportHttpError(await readFailure(response));
      }
      const start = normalizeJobStart(await response.json());
      if (start === undefined) {
        throw new ExportHttpError({ key: 'export.errors.generic' });
      }
      this.jobSignal.set({
        jobId: start.jobId,
        status: 'queued',
        progress: { stage: 'queued', completed: 0, total: 0 },
        warnings: [],
      });
      this.schedulePoll(start.jobId, 0);
      return start;
    } catch (err) {
      this.jobErrorSignal.set(toFailure(err));
      this.log.warn('starting export failed', err);
      return undefined;
    } finally {
      this.startingSignal.set(false);
    }
  }

  /** Cancel the running job; the server cleans up its temp files. */
  async cancel(): Promise<void> {
    const job = this.job();
    if (job === null || (job.status !== 'queued' && job.status !== 'running')) {
      return;
    }
    this.cancellingSignal.set(true);
    try {
      const response = await fetch(jobPath(job.jobId), { method: 'DELETE' });
      if (response.status === HTTP_NOT_FOUND || response.status === HTTP_GONE) {
        this.expireJob();
        return;
      }
      if (!response.ok) {
        throw new ExportHttpError({
          key: 'export.job.cancelFailed',
          status: response.status,
        });
      }
      const canceled = asRecord(await safeJson(response))['canceled'];
      if (canceled === false) {
        // The job reached a terminal state before the cancel landed; the next
        // poll (still scheduled) reports the real state.
        return;
      }
      this.stopPolling();
      this.jobSignal.set({ ...job, status: 'canceled' });
    } catch (err) {
      this.jobErrorSignal.set(toFailure(err));
      this.log.warn('canceling export failed', err);
    } finally {
      this.cancellingSignal.set(false);
    }
  }

  /** Download the finished ZIP; the caller owns the object URL lifetime. */
  async download(): Promise<ExportDownload | undefined> {
    const job = this.job();
    if (job?.status !== 'succeeded') {
      return undefined;
    }
    this.downloadingSignal.set(true);
    try {
      const url = resolveApiUrl(job.downloadUrl, `${jobPath(job.jobId)}/download`);
      const response = await fetch(url);
      if (response.status === HTTP_NOT_FOUND || response.status === HTTP_GONE) {
        this.expireJob();
        return undefined;
      }
      if (!response.ok) {
        throw new ExportHttpError(await readFailure(response, 'export.job.downloadFailed'));
      }
      const blob = await response.blob();
      const filename =
        filenameFromDisposition(response.headers.get('Content-Disposition')) ??
        DEFAULT_DOWNLOAD_NAME;
      return { blob, filename };
    } catch (err) {
      this.jobErrorSignal.set(toFailure(err, 'export.job.downloadFailed'));
      this.log.warn('downloading export failed', err);
      return undefined;
    } finally {
      this.downloadingSignal.set(false);
    }
  }

  /**
   * Resolve the finished job's print view URL, checking expiry first. The
   * caller opens it from the user gesture; the body is not consumed.
   */
  async openPrint(): Promise<string | undefined> {
    const job = this.job();
    if (job?.status !== 'succeeded') {
      return undefined;
    }
    const url = resolveApiUrl(job.printUrl, `${jobPath(job.jobId)}/print`);
    try {
      const response = await fetch(url, { headers: { Accept: 'text/html' } });
      if (response.status === HTTP_NOT_FOUND || response.status === HTTP_GONE) {
        this.expireJob();
        return undefined;
      }
      if (!response.ok) {
        throw new ExportHttpError(await readFailure(response));
      }
      void response.body?.cancel();
      return url;
    } catch (err) {
      this.jobErrorSignal.set(toFailure(err));
      this.log.warn('opening the print view failed', err);
      return undefined;
    }
  }

  /**
   * Start a print-only job for one ADR and wait for its print URL. This
   * transient path intentionally leaves the shared `/export` job signals
   * untouched, so the detail page cannot clobber the export page. `language`
   * is the active UI language.
   *
   * Summaries follow the normal `auto` rule: use a cached summary, generate a
   * missing one when AI is available, or omit summaries with the existing
   * warning. The `exact` selection keeps this bounded to the one viewed ADR.
   */
  async printOne(id: string, language: 'en' | 'de'): Promise<string | undefined> {
    const token = ++this.printToken;
    this.printStartingSignal.set(true);
    this.printErrorSignal.set(null);
    try {
      const request: ExportSiteRequest = {
        statuses: [],
        include: [id],
        exclude: [],
        exact: true,
        summaries: 'auto',
        language,
        search: false,
        format: 'print',
      };
      const body: ApiExportRequest = request;
      const response = await fetch('/api/export/site', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Accept: 'application/json' },
        body: JSON.stringify(body),
      });
      if (!response.ok) {
        throw new ExportHttpError(await readFailure(response));
      }
      const start = normalizeJobStart(await response.json());
      if (start === undefined) {
        throw new ExportHttpError({ key: 'export.errors.generic' });
      }
      for (let attempt = 0; attempt < MAX_POLL_ATTEMPTS; attempt += 1) {
        if (token !== this.printToken) {
          return undefined;
        }
        if (attempt > 0) {
          await delay(pollingDelay(attempt));
        }
        const status = await fetch(jobPath(start.jobId), { headers: { Accept: 'application/json' } });
        if (token !== this.printToken) {
          return undefined;
        }
        if (status.status === HTTP_NOT_FOUND || status.status === HTTP_GONE) {
          this.printErrorSignal.set({ key: 'export.errors.expired' });
          return undefined;
        }
        if (!status.ok) {
          throw new ExportHttpError(await readFailure(status));
        }
        const job = normalizeJobStatus(await status.json(), start.jobId);
        if (job.status === 'succeeded') {
          if (job.printUrl === undefined) {
            throw new ExportHttpError({ key: 'export.errors.generic' });
          }
          return resolveApiUrl(job.printUrl, `${jobPath(start.jobId)}/print`);
        }
        if (job.status === 'failed') {
          this.printErrorSignal.set(
            job.error === undefined
              ? { key: 'export.errors.generic' }
              : { key: keyForCode(job.error.code) ?? 'export.errors.generic', code: job.error.code, message: job.error.message },
          );
          return undefined;
        }
        if (job.status === 'canceled') {
          this.printErrorSignal.set({ key: 'export.errors.generic' });
          return undefined;
        }
      }
      this.printErrorSignal.set({ key: 'export.errors.generic' });
      return undefined;
    } catch (err) {
      if (token === this.printToken) {
        this.printErrorSignal.set(toFailure(err));
        this.log.warn('preparing the print view failed', err);
      }
      return undefined;
    } finally {
      if (token === this.printToken) {
        this.printStartingSignal.set(false);
      }
    }
  }

  /** Stop the transient print poll (used when the detail page is destroyed). */
  cancelPrintOne(): void {
    this.printToken += 1;
    this.printStartingSignal.set(false);
  }

  /** Clear the transient print error without touching the shared job state. */
  clearPrintError(): void {
    this.printErrorSignal.set(null);
  }

  /** Clear job state without canceling (used when starting again or leaving). */
  resetJob(): void {
    this.stopPolling();
    this.jobSignal.set(null);
    this.jobErrorSignal.set(null);
    this.expiredSignal.set(false);
  }

  private schedulePoll(jobId: string, attempt: number): void {
    this.clearPollTimer();
    const token = this.pollToken;
    const delay = attempt === 0 ? 0 : pollingDelay(attempt);
    this.pollTimer = setTimeout(() => {
      void this.pollOnce(jobId, token, attempt);
    }, delay);
  }

  private async pollOnce(jobId: string, token: number, attempt: number): Promise<void> {
    if (token !== this.pollToken) {
      return;
    }
    try {
      const response = await fetch(jobPath(jobId), { headers: { Accept: 'application/json' } });
      if (token !== this.pollToken) {
        return;
      }
      if (response.status === HTTP_NOT_FOUND || response.status === HTTP_GONE) {
        this.expireJob();
        return;
      }
      if (!response.ok) {
        throw new ExportHttpError(await readFailure(response));
      }
      const job = normalizeJobStatus(await response.json(), jobId);
      if (token !== this.pollToken) {
        return;
      }
      this.jobSignal.set(job);
      if (isTerminal(job.status)) {
        return;
      }
      if (attempt + 1 >= MAX_POLL_ATTEMPTS) {
        this.stopPolling();
        this.jobErrorSignal.set({ key: 'export.errors.generic' });
        return;
      }
      this.schedulePoll(jobId, attempt + 1);
    } catch (err) {
      if (token !== this.pollToken) {
        return;
      }
      this.stopPolling();
      this.jobErrorSignal.set(toFailure(err));
      this.log.warn('polling export job failed', err);
    }
  }

  private expireJob(): void {
    this.stopPolling();
    this.jobSignal.set(null);
    this.expiredSignal.set(true);
    this.jobErrorSignal.set(null);
  }

  /** Invalidate in-flight polls and clear the next timer. */
  private stopPolling(): void {
    this.pollToken += 1;
    this.clearPollTimer();
  }

  private clearPollTimer(): void {
    if (this.pollTimer !== undefined) {
      clearTimeout(this.pollTimer);
      this.pollTimer = undefined;
    }
  }
}

function jobPath(jobId: string): string {
  return `/api/export/jobs/${encodeURIComponent(jobId)}`;
}

/** Only follow a server-provided path inside the export API. */
function resolveApiUrl(candidate: string | undefined, fallback: string): string {
  return candidate?.startsWith('/api/export/') ? candidate : fallback;
}

function pollingDelay(attempt: number): number {
  return Math.min(POLL_MAX_MS, Math.round(POLL_BASE_MS * POLL_FACTOR ** attempt));
}

function isTerminal(status: ExportJobState): boolean {
  return status === 'succeeded' || status === 'failed' || status === 'canceled';
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function normalizeJobStart(raw: unknown): ExportJobStart | undefined {
  const record = asRecord(raw);
  const jobId = stringValue(record['jobId']);
  if (jobId === undefined) {
    return undefined;
  }
  return {
    jobId,
    statusUrl: stringValue(record['statusUrl']) ?? jobPath(jobId),
  };
}

function normalizeJobStatus(raw: unknown, fallbackId: string): ExportJobStatus {
  const record = asRecord(raw);
  const status = jobStateValue(record['state'] ?? record['status']);
  const error = jobErrorValue(record['error']);
  return {
    jobId: stringValue(record['jobId']) ?? fallbackId,
    status,
    progress: jobProgressValue(record['progress']),
    warnings: jobWarningsValue(record['warnings']),
    downloadUrl: stringValue(record['downloadUrl']),
    printUrl: stringValue(record['printUrl']),
    result: jobResultValue(record['result']),
    error,
    createdAt: stringValue(record['createdAt']),
    updatedAt: stringValue(record['updatedAt']),
  };
}

function jobResultValue(value: unknown): ExportJobResult | undefined {
  const record = asRecord(value);
  const format = record['format'];
  if (Object.keys(record).length === 0) {
    return undefined;
  }
  return {
    format: format === 'print' ? 'print' : format === 'zip' ? 'zip' : undefined,
    included: numberValue(record['included']) ?? 0,
    files: numberValue(record['files']) ?? 0,
    attachments: numberValue(record['attachments']) ?? 0,
    outputBytes: numberValue(record['outputBytes']) ?? 0,
    summaryUsed: booleanValue(record['summaryUsed']) ?? false,
  };
}

function jobStateValue(value: unknown): ExportJobState {
  switch (value) {
    case 'queued':
    case 'running':
    case 'succeeded':
    case 'failed':
    case 'canceled':
      return value;
    default:
      return 'running';
  }
}

function jobProgressValue(value: unknown): ExportJobProgress {
  const record = asRecord(value);
  return {
    stage: stringValue(record['stage']) ?? 'unknown',
    completed: numberValue(record['completed']) ?? 0,
    total: numberValue(record['total']) ?? 0,
    message: stringValue(record['message']),
  };
}

function jobWarningsValue(value: unknown): readonly ExportJobWarning[] {
  if (!Array.isArray(value)) {
    return [];
  }
  const warnings: ExportJobWarning[] = [];
  for (const entry of value) {
    const record = asRecord(entry);
    const message = stringValue(record['message']);
    if (message === undefined) {
      continue;
    }
    warnings.push({
      code: stringValue(record['code']) ?? 'generic',
      message,
      adrId: stringValue(record['adrId']) ?? stringValue(record['adrID']),
    });
  }
  return warnings;
}

function jobErrorValue(value: unknown): ExportJobError | undefined {
  const record = asRecord(value);
  const code = stringValue(record['code']);
  if (code === undefined) {
    return undefined;
  }
  return {
    code,
    message: stringValue(record['message']) ?? '',
    referrers: stringArray(record['referrers']),
  };
}

function normalizeCatalog(raw: unknown): ExportCatalog {
  const record = asRecord(raw);
  const aiAvailable =
    booleanValue(record['aiAvailable']) ??
    booleanValue(asRecord(record['summaries'])['aiAvailable']) ??
    booleanValue(record['summaryAiAvailable']) ??
    booleanValue(record['aiEnabled']) ??
    false;
  const items = arrayValue(record['items'] ?? record['adrs'])
    .map((entry) => catalogItemValue(entry, aiAvailable))
    .filter((item): item is ExportCatalogItem => item !== undefined);
  const edges = arrayValue(record['edges'] ?? record['references'])
    .map(catalogEdgeValue)
    .filter((edge): edge is ExportCatalogEdge => edge !== undefined);
  const unresolved = arrayValue(record['unresolved'] ?? record['unresolvedReferences'])
    .map(unresolvedValue)
    .filter((entry): entry is ExportUnresolvedReference => entry !== undefined);
  return {
    items,
    edges,
    unresolved,
    aiAvailable,
    summaryModel:
      stringValue(record['summaryModel']) ??
      stringValue(asRecord(record['summaries'])['model']) ??
      stringValue(record['model']),
  };
}

function catalogItemValue(raw: unknown, aiAvailable: boolean): ExportCatalogItem | undefined {
  const record = asRecord(raw);
  const id = stringValue(record['id']);
  const status = adrStatusValue(record['status']);
  if (id === undefined || status === undefined) {
    return undefined;
  }
  return {
    id,
    title: stringValue(record['title']) ?? id,
    status,
    date: stringValue(record['date']) ?? '',
    summaryState: summaryStateValue(record, aiAvailable),
    notes: stringValue(record['notes']),
    decisionMakers: roleMemberValues(record['decision-makers']),
    consulted: roleMemberValues(record['consulted']),
    informed: roleMemberValues(record['informed']),
  };
}

function adrStatusValue(value: unknown): ExportCatalogItem['status'] | undefined {
  switch (value) {
    case 'proposed':
    case 'accepted':
    case 'deprecated':
    case 'superseded':
    case 'rejected':
      return value;
    default:
      return undefined;
  }
}

function summaryStateValue(
  record: Readonly<Record<string, unknown>>,
  aiAvailable: boolean,
): ExportSummaryState {
  const state = record['summaryState'];
  switch (state) {
    case 'cached':
    case 'current':
      return 'current';
    case 'missing':
    case 'stale':
    case 'unavailable':
    case 'off':
      return state === 'off' ? 'unavailable' : state;
    default:
      break;
  }
  const available =
    booleanValue(record['summaryAvailable']) ??
    booleanValue(record['hasSummary']) ??
    booleanValue(asRecord(record['summary'])['available']);
  if (available === true) {
    return 'current';
  }
  if (available === false) {
    return 'missing';
  }
  return aiAvailable ? 'missing' : 'unavailable';
}

function roleMemberValues(value: unknown): readonly ExportCatalogRoleMember[] | undefined {
  if (!Array.isArray(value)) {
    return undefined;
  }
  return value.map((entry) => {
    const record = asRecord(entry);
    return {
      name: stringValue(record['name']) ?? '',
      email: stringValue(record['email']) ?? '',
      stance: stringValue(record['stance']),
    };
  });
}

function catalogEdgeValue(raw: unknown): ExportCatalogEdge | undefined {
  const record = asRecord(raw);
  const from = stringValue(record['from']);
  const to = stringValue(record['to']);
  if (from === undefined || to === undefined) {
    return undefined;
  }
  return { from, to, kind: edgeKindValue(record['kind']) };
}

function unresolvedValue(raw: unknown): ExportUnresolvedReference | undefined {
  const record = asRecord(raw);
  const from = stringValue(record['from']);
  const destination = stringValue(record['destination']);
  if (from === undefined || destination === undefined) {
    return undefined;
  }
  return { from, kind: edgeKindValue(record['kind']), destination };
}

function edgeKindValue(value: unknown): ExportEdgeKind {
  return value === 'supersededBy' ? 'supersededBy' : 'body';
}

async function readFailure(
  response: Response,
  fallbackKey?: string,
): Promise<ExportFailure> {
  const record = asRecord(await safeJson(response));
  const nested = asRecord(record['error']);
  const code = stringValue(record['code']) ?? stringValue(nested['code']);
  const message =
    stringValue(record['detail']) ??
    stringValue(record['message']) ??
    stringValue(nested['message']) ??
    firstErrorDetail(record['errors']);
  const referrers = stringArray(record?.['referrers']) ?? stringArray(nested?.['referrers']);
  return {
    key: keyForFailure(response.status, code) ?? fallbackKey ?? 'export.errors.generic',
    status: response.status,
    code,
    message,
    referrers,
  };
}

function keyForCode(code: string | undefined): string | undefined {
  switch (code) {
    case undefined:
      return undefined;
    case 'selection_locked':
      return 'export.errors.selection';
    case 'summaries_required':
      return 'export.errors.summariesRequired';
    case 'zip_too_large':
      return 'export.errors.tooLarge';
    case 'print_too_large':
      return 'export.errors.printTooLarge';
    case 'no_adrs':
    case 'no_selection':
      return 'export.errors.noSelection';
    case 'export_busy':
    case 'concurrency_limit':
      return 'export.errors.busy';
    default:
      return undefined;
  }
}

function keyForFailure(status: number, code: string | undefined): string | undefined {
  const byCode = keyForCode(code);
  if (byCode !== undefined) {
    return byCode;
  }
  switch (status) {
    case HTTP_BAD_REQUEST:
      return 'export.errors.invalid';
    case HTTP_NOT_FOUND:
      return 'export.errors.notFound';
    case HTTP_GONE:
      return 'export.errors.expired';
    case HTTP_CONFLICT:
      return 'export.errors.busy';
    case HTTP_PAYLOAD_TOO_LARGE:
      return 'export.errors.tooLarge';
    case HTTP_UNPROCESSABLE_ENTITY:
      return 'export.errors.selection';
    case HTTP_SERVICE_UNAVAILABLE:
      return 'export.errors.unavailable';
    default:
      return undefined;
  }
}

function toFailure(err: unknown, fallbackKey?: string): ExportFailure {
  if (err instanceof ExportHttpError) {
    return err.failure;
  }
  const code = err instanceof Error ? err.message : undefined;
  if (code?.startsWith('export.')) {
    return { key: code };
  }
  return { key: fallbackKey ?? 'export.errors.generic' };
}

async function safeJson(response: Response): Promise<unknown> {
  try {
    return await response.json();
  } catch {
    return undefined;
  }
}

function firstErrorDetail(value: unknown): string | undefined {
  const first = arrayValue(value)[0];
  return stringValue(asRecord(first)['message']);
}

function filenameFromDisposition(header: string | null): string | undefined {
  if (header === null) {
    return undefined;
  }
  const extended = /filename\*=UTF-8''([^;]+)/i.exec(header);
  const extendedName = extended?.[1];
  if (extendedName !== undefined) {
    try {
      return decodeURIComponent(extendedName.trim());
    } catch {
      return extendedName.trim();
    }
  }
  const plain = /filename="?([^";]+)"?/i.exec(header);
  return plain?.[1]?.trim();
}

function asRecord(value: unknown): Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : {};
}

function arrayValue(value: unknown): readonly unknown[] {
  return Array.isArray(value) ? value : [];
}

function stringValue(value: unknown): string | undefined {
  return typeof value === 'string' && value !== '' ? value : undefined;
}

function stringArray(value: unknown): readonly string[] | undefined {
  if (!Array.isArray(value)) {
    return undefined;
  }
  const strings = value.filter((entry): entry is string => typeof entry === 'string');
  return strings.length > 0 ? strings : undefined;
}

function numberValue(value: unknown): number | undefined {
  return typeof value === 'number' && Number.isFinite(value) ? value : undefined;
}

function booleanValue(value: unknown): boolean | undefined {
  return typeof value === 'boolean' ? value : undefined;
}
