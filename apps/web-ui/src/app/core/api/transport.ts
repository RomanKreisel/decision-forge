import { HTTP_FORBIDDEN, HTTP_UNAUTHORIZED } from '../http-status';

/** One parsed API error entry, independent of whether it came from fetch or the SDK. */
export interface ApiErrorEntry {
  location?: string;
  message?: string;
}

/** Normalized error information shared by generated and raw API calls. */
export interface ApiErrorInfo {
  status?: number;
  code?: string;
  detail?: string;
  message?: string;
  referrers?: readonly string[];
  errors?: readonly ApiErrorEntry[];
  body?: unknown;
}

function asRecord(value: unknown): Record<string, unknown> | undefined {
  return value !== null && typeof value === 'object' && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : undefined;
}

function stringValue(value: unknown): string | undefined {
  return typeof value === 'string' && value.trim() !== '' ? value : undefined;
}

function stringArray(value: unknown): readonly string[] | undefined {
  if (!Array.isArray(value)) {
    return undefined;
  }
  const values = value.filter((entry): entry is string => typeof entry === 'string');
  return values.length > 0 ? values : undefined;
}

function errorEntries(value: unknown): readonly ApiErrorEntry[] | undefined {
  if (!Array.isArray(value)) {
    return undefined;
  }
  const entries: ApiErrorEntry[] = [];
  for (const entry of value) {
    const record = asRecord(entry);
    const location = stringValue(record?.['location']);
    const message = stringValue(record?.['message']);
    if (location !== undefined || message !== undefined) {
      entries.push({ location, message });
    }
  }
  return entries.length > 0 ? entries : undefined;
}

/** Resolves an API path against the configured runtime origin when present. */
export function resolveApiUrl(baseUrl: string, input: string): string {
  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(input) || input.startsWith('//')) {
    return input;
  }
  const base = baseUrl.replace(/\/+$/, '');
  if (base === '') {
    return input;
  }
  const path = input.startsWith('/') ? input : `/${input}`;
  return `${base}${path}`;
}

function pathnameOf(url: string): string {
  try {
    const origin = typeof globalThis.location !== 'undefined' ? globalThis.location.origin : 'http://localhost';
    return new URL(url, origin).pathname;
  } catch {
    return url;
  }
}

/** True when the URL targets an API endpoint on this server. */
export function isApiUrl(url: string): boolean {
  return pathnameOf(url).startsWith('/api/');
}

const PUBLIC_API_PATHS = [
  '/api/health',
  '/api/openapi.json',
  '/api/auth/bootstrap',
  '/api/auth/session',
];

/**
 * Protected endpoints require a session; a 401/403 from these means the SPA
 * must show the auth-required banner. Public probes and the bootstrap
 * exchange handle their own status.
 */
export function isProtectedApiUrl(url: string): boolean {
  const path = pathnameOf(url);
  if (!path.startsWith('/api/')) {
    return false;
  }
  return !PUBLIC_API_PATHS.some((publicPath) => path === publicPath || path.startsWith(`${publicPath}/`));
}

export function isAuthFailureStatus(status: number): boolean {
  return status === HTTP_UNAUTHORIZED || status === HTTP_FORBIDDEN;
}

export function isAbortError(error: unknown): boolean {
  return typeof error === 'object' && error !== null && (error as { name?: unknown }).name === 'AbortError';
}

/** Parses a server error body (Huma ErrorModel, chat error wrapper, or export code). */
function problemCode(type: string | undefined): string | undefined {
  if (type === undefined || type === 'about:blank') {
    return undefined;
  }
  const prefix = 'urn:decision-forge:problem:';
  return type.startsWith(prefix) ? type.slice(prefix.length) : undefined;
}

export function parseApiErrorBody(body: unknown, status?: number): ApiErrorInfo {
  const record = asRecord(body) ?? {};
  const nested = asRecord(record['error']);
  const errors = errorEntries(record['errors']) ?? errorEntries(nested?.['errors']);
  return {
    status,
    code: stringValue(record['code']) ?? stringValue(nested?.['code']) ?? problemCode(stringValue(record['type'])),
    detail: stringValue(record['detail']) ?? stringValue(nested?.['detail']),
    message: stringValue(record['message']) ?? stringValue(nested?.['message']),
    referrers: stringArray(record['referrers']) ?? stringArray(nested?.['referrers']),
    errors,
    body,
  };
}

/** Normalizes a thrown error or an SDK result error object. */
export function apiErrorInfo(error: unknown, status?: number): ApiErrorInfo {
  if (typeof error === 'string') {
    const message = stringValue(error);
    return { status, message, body: error };
  }
  if (error instanceof Error) {
    const parsed = parseApiErrorBody(error, status);
    if (parsed.detail === undefined && parsed.message === undefined && parsed.code === undefined) {
      if (!error.message.startsWith('errors.')) {
        parsed.message = stringValue(error.message);
      }
    }
    return parsed;
  }
  return parseApiErrorBody(error, status);
}

/** Joins validation errors (`location: message`) or falls back to the detail. */
export function apiValidationDetail(error: unknown, status?: number): string {
  const info = apiErrorInfo(error, status);
  const parts = (info.errors ?? [])
    .map((entry) => [entry.location, entry.message].filter((part) => part !== undefined && part !== '').join(': '))
    .filter((part) => part !== '');
  if (parts.length > 0) {
    return parts.join('; ');
  }
  return info.detail ?? info.message ?? '';
}

/** User-visible server detail, preferring `detail` over generic messages. */
export function apiErrorDetail(error: unknown, status?: number): string {
  const info = apiErrorInfo(error, status);
  if (info.detail !== undefined) {
    return info.detail;
  }
  const errorMessages = (info.errors ?? [])
    .map((entry) => entry.message)
    .filter((message): message is string => message !== undefined);
  if (errorMessages.length > 0) {
    return errorMessages.join('; ');
  }
  return info.message ?? '';
}

/** Parses an unsuccessful raw fetch Response without throwing on non-JSON bodies. */
export async function readApiError(response: Response): Promise<ApiErrorInfo> {
  let body: unknown;
  try {
    const source = typeof response.clone === 'function' ? response.clone() : response;
    if (typeof source.text === 'function') {
      const text = await source.text();
      if (text.trim() !== '') {
        try {
          body = JSON.parse(text);
        } catch {
          body = text;
        }
      }
    } else if (typeof source.json === 'function') {
      body = await source.json();
    }
  } catch {
    body = undefined;
  }
  if (typeof body === 'string') {
    const message = stringValue(body);
    return { status: response.status, message, body };
  }
  return parseApiErrorBody(body, response.status);
}
