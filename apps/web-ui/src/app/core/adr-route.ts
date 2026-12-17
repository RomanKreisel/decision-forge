import { slugify } from './slug';

export function parseAdrId(idSlug: string): string {
  const value = (idSlug || '').trim();
  const idx = value.indexOf('_');
  if (idx === -1) {
    return value;
  }
  return value.substring(0, idx);
}

export function adrIdSlug(id: string, title: string): string {
  const slug = slugify(title || '');
  if (!slug) {
    return id;
  }
  return `${id}_${slug}`;
}

/**
 * Reading route: `/adrs/<uuid>_<slug>`. The slug is cosmetic; the API resolves
 * the ADR by UUID, so a stale slug still opens the right document.
 */
export function adrReadPath(id: string, title: string): string {
  return `/adrs/${adrIdSlug(id, title)}`;
}

export function adrReadPathFromSlug(id: string, slug: string): string {
  const cleanSlug = (slug || '').trim().replace(/\.md$/i, '');
  if (!cleanSlug) {
    return `/adrs/${id}`;
  }
  return `/adrs/${id}_${cleanSlug}`;
}

/** Editing route: `/adrs/<uuid>_<slug>/edit`. */
export function adrEditPath(id: string, title: string): string {
  return `${adrReadPath(id, title)}/edit`;
}

export function adrEditPathFromSlug(id: string, slug: string): string {
  return `${adrReadPathFromSlug(id, slug)}/edit`;
}

export const CREATE_ADR_PATH = '/adrs/new';
