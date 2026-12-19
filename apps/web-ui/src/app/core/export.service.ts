import { Injectable, computed, inject, signal } from '@angular/core';
import {
  cancelExportJob,
  exportSite,
  getExportCatalog,
  getExportJob,
} from './api/generated';
import type {
  ExportCatalogBody,
  ExportCatalogItem as ApiExportCatalogItem,
  ExportCatalogRoleMember as ApiExportCatalogRoleMember,
  ExportJobBody,
  ExportJobResultBody,
  ExportRequest as ApiExportRequest,
} from './api/generated';
import { ApiTransportService } from './api-transport.service';
import {
  apiErrorInfo,
  readApiError,
  type ApiErrorInfo,
} from './api/transport';
import { LogService } from './log.service';
import {
  HTTP_BAD_REQUEST,
  HTTP_CONFLICT,
  HTTP_NOT_FOUND,
  HTTP_SERVICE_UNAVAILABLE,
  HTTP_UNPROCESSABLE_ENTITY,
} from './http-status';
import type {
  ExportAdrStatus,
  ExportCatalog,
  ExportCatalogItem,
  ExportCatalogRoleMember,
  ExportDownload,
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

interface GeneratedResult {
  error?: unknown;
  response?: Response;
}

/**
 * Client for the static-site export API.
 *
 * The catalog is loaded once; selection and locks are computed locally by
 * `computeExportSelection`. Starting a job is a `POST` that returns `202`,
 * followed by polling with backoff. JSON job operations use the generated SDK;
 * downloads and the print-view availability probe use raw fetch through the
 * shared transport because they return binary/streamed bodies. A `404` after a
 * restart and a `410` after expiry both become an explicit "start again" state.
 */
@Injectable({ providedIn: 'root' })
export class ExportService {
  private readonly log = inject(LogService).getInstance('ExportService');
  private readonly transport = inject(ApiTransportService);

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
      const result = await getExportCatalog();
      if (result.error || result.data === undefined) {
        throw new ExportHttpError(failureFromResult(result));
      }
      this.catalogSignal.set(catalogFromApi(result.data));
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
      const result = await exportSite({ body });
      if (result.error || result.data === undefined) {
        throw new ExportHttpError(failureFromResult(result));
      }
      const start: ExportJobStart = {
        jobId: result.data.jobId,
        statusUrl: result.data.statusUrl,
      };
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
      const result = await cancelExportJob({ path: { jobId: job.jobId } });
      const status = result.response?.status ?? 0;
      if (status === HTTP_NOT_FOUND || status === HTTP_GONE) {
        this.expireJob();
        return;
      }
      if (result.error || result.data === undefined) {
        const detail = apiErrorInfo(result.error, status);
        throw new ExportHttpError({
          key: 'export.job.cancelFailed',
          status,
          code: detail.code,
          message: detail.detail ?? detail.message,
        });
      }
      if (result.data.canceled === false) {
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
      const response = await this.transport.fetch(url);
      if (response.status === HTTP_NOT_FOUND || response.status === HTTP_GONE) {
        this.expireJob();
        return undefined;
      }
      if (!response.ok) {
        throw new ExportHttpError(failureFromErrorInfo(
          await readApiError(response),
          'export.job.downloadFailed',
        ));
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
      const response = await this.transport.fetch(url, { headers: { Accept: 'text/html' } });
      if (response.status === HTTP_NOT_FOUND || response.status === HTTP_GONE) {
        this.expireJob();
        return undefined;
      }
      if (!response.ok) {
        throw new ExportHttpError(failureFromErrorInfo(await readApiError(response)));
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
      const started = await exportSite({ body });
      if (started.error || started.data === undefined) {
        throw new ExportHttpError(failureFromResult(started));
      }
      const start = started.data;
      for (let attempt = 0; attempt < MAX_POLL_ATTEMPTS; attempt += 1) {
        if (token !== this.printToken) {
          return undefined;
        }
        if (attempt > 0) {
          await delay(pollingDelay(attempt));
        }
        const polled = await getExportJob({ path: { jobId: start.jobId } });
        if (token !== this.printToken) {
          return undefined;
        }
        const status = polled.response?.status ?? 0;
        if (status === HTTP_NOT_FOUND || status === HTTP_GONE) {
          this.printErrorSignal.set({ key: 'export.errors.expired' });
          return undefined;
        }
        if (polled.error || polled.data === undefined) {
          throw new ExportHttpError(failureFromResult(polled));
        }
        const job = jobStatusFromApi(polled.data, start.jobId);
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
      const result = await getExportJob({ path: { jobId } });
      if (token !== this.pollToken) {
        return;
      }
      const status = result.response?.status ?? 0;
      if (status === HTTP_NOT_FOUND || status === HTTP_GONE) {
        this.expireJob();
        return;
      }
      if (result.error || result.data === undefined) {
        throw new ExportHttpError(failureFromResult(result));
      }
      const job = jobStatusFromApi(result.data, jobId);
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

function catalogFromApi(body: ExportCatalogBody): ExportCatalog {
  const aiAvailable = body.summaries.aiAvailable;
  const items = (body.items ?? [])
    .map(catalogItemFromApi)
    .filter((item): item is ExportCatalogItem => item !== undefined);
  const edges = (body.edges ?? []).map((edge) => ({
    from: edge.from,
    to: edge.to,
    kind: edge.kind === 'supersededBy' ? 'supersededBy' as const : 'body' as const,
  }));
  const unresolved = (body.unresolved ?? []).map((entry) => ({
    from: entry.from,
    kind: entry.kind === 'supersededBy' ? 'supersededBy' as const : 'body' as const,
    destination: entry.destination,
  }));
  return {
    items,
    edges,
    unresolved,
    aiAvailable,
    summaryModel: body.summaries.model,
  };
}

function catalogItemFromApi(item: ApiExportCatalogItem): ExportCatalogItem | undefined {
  const status = adrStatusValue(item.status);
  if (status === undefined) {
    return undefined;
  }
  const summaryState: ExportSummaryState = item.summaryState === 'cached' && item.hasSummary
    ? 'current'
    : 'missing';
  return {
    id: item.id,
    title: item.title === '' ? item.id : item.title,
    status,
    date: item.date,
    summaryState,
    notes: item.notes,
    decisionMakers: roleMemberValues(item['decision-makers']),
    consulted: roleMemberValues(item.consulted),
    informed: roleMemberValues(item.informed),
  };
}

function adrStatusValue(value: string): ExportAdrStatus | undefined {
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

function roleMemberValues(
  value: readonly ApiExportCatalogRoleMember[] | null | undefined,
): readonly ExportCatalogRoleMember[] | undefined {
  if (value === null || value === undefined) {
    return undefined;
  }
  return value.map((member) => ({
    name: member.name,
    email: member.email,
    stance: member.stance,
  }));
}

function jobStatusFromApi(body: ExportJobBody, fallbackId: string): ExportJobStatus {
  const progress: ExportJobProgress = {
    stage: body.progress?.stage ?? 'unknown',
    completed: body.progress?.completed ?? 0,
    total: body.progress?.total ?? 0,
    message: body.progress?.message,
  };
  return {
    jobId: body.jobId === '' ? fallbackId : body.jobId,
    status: body.state,
    progress,
    warnings: (body.warnings ?? []).map(jobWarningFromApi),
    downloadUrl: body.downloadUrl,
    printUrl: body.printUrl,
    result: jobResultFromApi(body.result),
    error: jobErrorFromApi(body.error),
    createdAt: body.createdAt,
    updatedAt: body.updatedAt,
  };
}

function jobResultFromApi(value: ExportJobResultBody | undefined): ExportJobResult | undefined {
  if (value === undefined) {
    return undefined;
  }
  return {
    format: value.format,
    included: value.included,
    files: value.files,
    attachments: value.attachments,
    outputBytes: value.outputBytes,
    summaryUsed: value.summaryUsed ?? false,
  };
}

function jobWarningFromApi(value: NonNullable<ExportJobBody['warnings']>[number]): ExportJobWarning {
  return {
    code: value.code === '' ? 'generic' : value.code,
    message: value.message,
    adrId: value.adrId,
  };
}

function jobErrorFromApi(value: ExportJobBody['error']): ExportJobError | undefined {
  if (value === undefined) {
    return undefined;
  }
  return { code: value.code, message: value.message };
}

function failureFromResult(result: GeneratedResult, fallbackKey?: string): ExportFailure {
  return failureFromErrorInfo(apiErrorInfo(result.error, result.response?.status), fallbackKey);
}

function failureFromErrorInfo(info: ApiErrorInfo, fallbackKey?: string): ExportFailure {
  return {
    key: keyForFailure(info.status ?? 0, info.code) ?? fallbackKey ?? 'export.errors.generic',
    status: info.status,
    code: info.code,
    message: info.detail ?? info.message,
    referrers: info.referrers,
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
