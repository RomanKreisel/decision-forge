/**
 * Wire and view models for the static ADR site exporter.
 *
 * The API contract is defined by the export operations in `pkg/api`:
 * `GET /api/export/catalog`, `POST /api/export/site`,
 * `GET /api/export/jobs/{jobId}`, its `/download` and `/print` variants, and
 * `DELETE` on the job. JSON field names follow the rest of the API (lower camel case). The
 * normalizers in `ExportService` tolerate the optional shapes the catalog may
 * use for summary availability so a catalog field rename cannot silently hide
 * available summaries.
 */

/** Lifecycle status of an ADR, matching the API and the site generator. */
export type ExportAdrStatus = 'proposed' | 'accepted' | 'deprecated' | 'superseded' | 'rejected';

/** Fixed display order used by the generator and the export page. */
export const EXPORT_STATUS_ORDER: readonly ExportAdrStatus[] = [
  'accepted',
  'proposed',
  'superseded',
  'deprecated',
  'rejected',
];

/** AI summary mode, matching `pkg/export.SummaryMode`. */
export type ExportSummaryMode = 'off' | 'auto' | 'require';

/** Export artifact format: a static-site ZIP or one print-ready document. */
export type ExportFormat = 'zip' | 'print';

/** Whether a selected ADR has a current cached summary. */
export type ExportSummaryState = 'current' | 'missing' | 'stale' | 'unavailable';

/** Why one ADR is part of the effective selection. */
export type ExportSelectionReason = 'status' | 'include' | 'reference';

/** One ADR exposed by the catalog endpoint. */
export interface ExportCatalogItem {
  id: string;
  title: string;
  status: ExportAdrStatus;
  /** ISO date (`YYYY-MM-DD`). */
  date: string;
  summaryState: ExportSummaryState;
  /** Published metadata, shown only in the disclosure (never used for filtering). */
  notes?: string;
  decisionMakers?: readonly ExportCatalogRoleMember[];
  consulted?: readonly ExportCatalogRoleMember[];
  informed?: readonly ExportCatalogRoleMember[];
}

export interface ExportCatalogRoleMember {
  name: string;
  email: string;
  stance?: string;
}

/** Kind of a directed reference between two ADRs. */
export type ExportEdgeKind = 'body' | 'supersededBy';

/** One directed reference edge in the corpus graph. */
export interface ExportCatalogEdge {
  from: string;
  to: string;
  kind: ExportEdgeKind;
}

/** A reference whose target is not part of the corpus. */
export interface ExportUnresolvedReference {
  from: string;
  kind: ExportEdgeKind;
  destination: string;
}

/** Response of `GET /api/export/catalog`. */
export interface ExportCatalog {
  items: readonly ExportCatalogItem[];
  edges: readonly ExportCatalogEdge[];
  unresolved: readonly ExportUnresolvedReference[];
  /** True when an AI provider is configured and a summary can be generated. */
  aiAvailable: boolean;
  /** Model used for summaries, when known. */
  summaryModel?: string;
}

/** Status seed selection plus additive include/exclude ids. */
export interface ExportSelectionOptions {
  /** Selected statuses, or `['all']`, or an empty list for no status seeds. */
  statuses: readonly string[];
  include: readonly string[];
  exclude: readonly string[];
}

/** One non-fatal local selection problem. */
export interface ExportSelectionWarning {
  code: 'unresolvedReference' | 'unknownInclude' | 'unknownExclude' | 'blockedExclude';
  adrId?: string;
  destination?: string;
  referrers?: readonly string[];
}

/**
 * Locally computed selection. It mirrors `pkg/export.ResolveSelection`:
 * status seeds, additive includes, exclusions, transitive reference closure,
 * and lock referrers. The server still recomputes this authoritatively.
 */
export interface ExportSelection {
  /** Included ADR ids in display order (status, date desc, title, id). */
  includedIds: readonly string[];
  included: ReadonlySet<string>;
  reasons: Readonly<Record<string, ExportSelectionReason>>;
  /** Included id -> ids of included ADRs that reference it. */
  locked: Readonly<Record<string, readonly string[]>>;
  /**
   * User exclusions that cannot be honoured because an included ADR references
   * the target. The target stays included and locked; dropping the exclusion is
   * the only way to keep the HTML/Markdown free of dangling links.
   */
  blockedExcludes: Readonly<Record<string, readonly string[]>>;
  /** Exclusions that are safe to send to the server. */
  effectiveExclude: readonly string[];
  warnings: readonly ExportSelectionWarning[];
  empty: boolean;
}

/** Request body of `POST /api/export/site`. */
export interface ExportSiteRequest {
  /** Status seeds; defaults to `['accepted']`, `['all']` selects every status. */
  statuses: string[];
  include: string[];
  exclude: string[];
  /** Use exactly the include set and skip the reference closure. */
  exact?: boolean;
  summaries: ExportSummaryMode;
  title?: string;
  language: 'en' | 'de';
  search: boolean;
  /** Artifact format; omitted means `zip`. */
  format?: ExportFormat;
}

/** Response of `POST /api/export/site` (`202 Accepted`). */
export interface ExportJobStart {
  jobId: string;
  statusUrl: string;
}

export type ExportJobState = 'queued' | 'running' | 'succeeded' | 'failed' | 'canceled';

/** Progress reported by the job status endpoint. */
export interface ExportJobProgress {
  stage: string;
  completed: number;
  total: number;
  message?: string;
}

/** A non-fatal warning recorded by the export job. */
export interface ExportJobWarning {
  code: string;
  message: string;
  adrId?: string;
}

/** Stable failure data carried by a failed job (HTTP status stays `200`). */
export interface ExportJobError {
  code: string;
  message: string;
  referrers?: readonly string[];
}

/** Summary of a succeeded job artifact. */
export interface ExportJobResult {
  format?: ExportFormat;
  included: number;
  files: number;
  attachments: number;
  outputBytes: number;
  summaryUsed: boolean;
}

/** Response of `GET /api/export/jobs/{jobId}`. */
export interface ExportJobStatus {
  jobId: string;
  /** Normalized from the API's `state` field. */
  status: ExportJobState;
  progress: ExportJobProgress;
  warnings: readonly ExportJobWarning[];
  downloadUrl?: string;
  printUrl?: string;
  result?: ExportJobResult;
  error?: ExportJobError;
  createdAt?: string;
  updatedAt?: string;
}

/** A failed request, localized by the component through `key`. */
export interface ExportFailure {
  /** Translation key shown to the user. */
  key: string;
  status?: number;
  /** Stable machine code from the server, when it supplied one. */
  code?: string;
  /** Server detail, shown as secondary text. */
  message?: string;
  referrers?: readonly string[];
}

/** Filename and bytes of a downloaded ZIP. */
export interface ExportDownload {
  blob: Blob;
  filename: string;
}

/** A user-visible status available in the catalog, with its ADRs. */
export interface ExportCatalogGroup {
  status: ExportAdrStatus;
  items: readonly ExportCatalogItem[];
}
