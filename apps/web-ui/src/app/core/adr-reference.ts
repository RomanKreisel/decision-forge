import { slugify } from './slug';

export interface AdrLinkTarget {
  uuid: string;
  slug: string;
}

const UUID_RE = /[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}/;
/** Anchored form for values that must be exactly one UUID. */
const UUID_ONLY_RE = /^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$/;
/** Length of a canonical 8-4-4-4-12 UUID string. */
const UUID_LENGTH = 36;

// ADR_PATH_RE matches the SPA destinations /adrs/<uuid>_<slug> and
// /adrs/<uuid>_<slug>/edit.
const ADR_PATH_RE = /^\/adrs\/([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})(?:_([^/?#]+?))?(?:\/edit)?\/?$/;
// Attachment destinations embed an ADR UUID as their owner; they are files,
// never ADR navigation targets, even when the filename ends in `.md`.
const ATTACHMENT_PATH_RE = /^(?:adr:\/\/attachment\/|attachments\/)([0-9a-fA-F-]{36})\/([^/\\]+)$/;

function isAttachmentPath(value: string): boolean {
  return ATTACHMENT_PATH_RE.test(value);
}

export interface AttachmentPathParts {
  owner: string;
  name: string;
  relative: string;
}

/** Parses a canonical or relative attachment destination to its parts. */
export function parseAttachmentPath(destination: string): AttachmentPathParts | null {
  const value = destination.trim().replace(/[?#].*$/, '');
  const match = ATTACHMENT_PATH_RE.exec(value);
  if (!match) {
    return null;
  }
  const owner = match[1] ?? '';
  const name = match[2] ?? '';
  return { owner, name, relative: `attachments/${owner}/${name}` };
}

function stripQueryAndFragment(href: string): string {
  let value = href;
  const hashIdx = value.indexOf('#');
  if (hashIdx >= 0) {
    value = value.substring(0, hashIdx);
  }
  const qIdx = value.indexOf('?');
  if (qIdx >= 0) {
    value = value.substring(0, qIdx);
  }
  return value;
}

function decodeIfNeeded(value: string): string {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

function normalizePath(href: string): string {
  let value = stripQueryAndFragment(href).trim();
  value = decodeIfNeeded(value);
  if (value.startsWith('./')) {
    value = value.substring('./'.length);
  }
  return value;
}

export function isAdrShapedHref(href: string): boolean {
  const value = normalizePath(href);
  if (!value) {
    return false;
  }
  if (/^https?:\/\//i.test(value) || value.startsWith('//') || value.startsWith('mailto:')) {
    return false;
  }
  if (value.startsWith('#')) {
    return false;
  }
  if (isAttachmentPath(value)) {
    return false;
  }
  if (ADR_PATH_RE.test(value)) {
    return true;
  }
  if (!value.toLowerCase().endsWith('.md')) {
    return false;
  }
  // Every remaining .md destination is treated as ADR-shaped: the browser
  // fallback would reload the SPA shell and lose the user's context, so the
  // click handler blocks it with a snackbar instead (see D4).
  return true;
}

export function parseAdrLinkTarget(href: string): AdrLinkTarget | null {
  const value = normalizePath(href);
  if (!value) {
    return null;
  }
  if (/^https?:\/\//i.test(value) || value.startsWith('//') || value.startsWith('mailto:')) {
    return null;
  }
  if (value.startsWith('#')) {
    return null;
  }
  if (isAttachmentPath(value)) {
    return null;
  }
  const adrMatch = ADR_PATH_RE.exec(value);
  if (adrMatch) {
    return { uuid: adrMatch[1] ?? '', slug: adrMatch[2] ?? '' };
  }

  if (value.toLowerCase().startsWith('adr://')) {
    const withoutScheme = value.substring('adr://'.length);
    const slashIdx = withoutScheme.indexOf('/');
    if (slashIdx === -1) {
      // Bare `adr://<uuid>` (some surfaces cite it without the canonical
      // /<slug>.md suffix) still identifies the ADR.
      const bare = withoutScheme.trim();
      if (!UUID_ONLY_RE.test(bare)) {
        return null;
      }
      return { uuid: bare, slug: '' };
    }
    const uuidPart = withoutScheme.substring(0, slashIdx);
    const rest = withoutScheme.substring(slashIdx + 1);
    if (uuidPart.length !== UUID_LENGTH || !UUID_RE.test(uuidPart)) {
      return null;
    }
    const slug = rest.replace(/\.md$/i, '');
    if (slug === '') {
      return null;
    }
    return { uuid: uuidPart, slug };
  }

  if (!value.toLowerCase().endsWith('.md')) {
    return null;
  }

  const uuidMatch = UUID_RE.exec(value);
  if (!uuidMatch?.[0]) {
    return null;
  }
  const uuid = uuidMatch[0];
  const uuidIdx = value.toLowerCase().indexOf(uuid.toLowerCase());
  if (uuidIdx === -1) {
    return null;
  }
  const before = value.substring(0, uuidIdx);
  const after = value.substring(uuidIdx + uuid.length);
  if (before.endsWith('_')) {
    const slug = before.substring(0, before.length - 1);
    return { uuid, slug };
  }
  if (after.startsWith('.md') || after.startsWith('_.md') || /^[_.]md$/i.exec(after)) {
    if (after.startsWith('_.md') || after.startsWith('_')) {
      const slug = after.replace(/^_+/, '').replace(/\.md$/i, '');
      return { uuid, slug };
    }
    return { uuid, slug: '' };
  }
  // try to extract slug before underscore + uuid
  const underscoreIdx = value.lastIndexOf('_');
  if (underscoreIdx >= 0 && underscoreIdx < uuidIdx) {
    const slug = value.substring(0, underscoreIdx);
    return { uuid, slug };
  }
  return { uuid, slug: '' };
}

export function adrReference(id: string, title: string): string {
  return `adr://${id}/${slugify(title || '') || 'adr'}.md`;
}

/** Parses a canonical `adr://` reference, or returns null for any other value. */
export function parseAdrReference(value: string): AdrLinkTarget | null {
  const trimmed = (value ?? '').trim();
  if (!trimmed.toLowerCase().startsWith('adr://')) {
    return null;
  }
  return parseAdrLinkTarget(trimmed);
}
