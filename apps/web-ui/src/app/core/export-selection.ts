import {
  EXPORT_STATUS_ORDER,
  type ExportAdrStatus,
  type ExportCatalog,
  type ExportCatalogEdge,
  type ExportCatalogItem,
  type ExportSelection,
  type ExportSelectionOptions,
  type ExportSelectionReason,
  type ExportSelectionWarning,
} from './model/export.model';

/**
 * Compute the effective export selection locally.
 *
 * This mirrors `pkg/export.ResolveSelection` (Go) so the page can show closure
 * and locks immediately instead of re-planning on every checkbox. The rules:
 *
 * - status seeds (default `accepted`, `all` means every status),
 * - explicit includes are additive and override a status reason,
 * - excludes remove seeds, but a reference from any included ADR wins: the
 *   target stays included and locked, because an export must never contain a
 *   dangling internal link,
 * - every outgoing reference target is added transitively (cycle-safe),
 * - a lock is every included ADR that references an included ADR (self-links
 *   do not lock).
 *
 * The server recomputes the selection when the job starts and remains
 * authoritative; this function intentionally returns an empty selection rather
 * than throwing so an empty seed set can render an empty state without calling
 * the plan endpoint.
 */
export function computeExportSelection(
  catalog: ExportCatalog,
  options: ExportSelectionOptions,
): ExportSelection {
  const itemsById = new Map(catalog.items.map((item) => [item.id, item]));
  const warnings: ExportSelectionWarning[] = [];

  const statuses = normalizeStatuses(options.statuses);
  const seeds = new Map<string, ExportSelectionReason>();
  for (const item of catalog.items) {
    if (statuses.all || statuses.set.has(item.status)) {
      seeds.set(item.id, 'status');
    }
  }

  const include = uniqueIds(options.include);
  for (const id of include) {
    if (!itemsById.has(id)) {
      warnings.push({ code: 'unknownInclude', adrId: id });
      continue;
    }
    seeds.set(id, 'include');
  }

  const excluded = new Set<string>();
  for (const id of uniqueIds(options.exclude)) {
    if (!itemsById.has(id)) {
      warnings.push({ code: 'unknownExclude', adrId: id });
      continue;
    }
    excluded.add(id);
    seeds.delete(id);
  }

  const outgoing = groupEdges(catalog.edges, 'from');
  const included = new Set(seeds.keys());
  const reasons = new Map(seeds);
  const queue = [...seeds.keys()].sort();
  const blockedExcludeReferrers = new Map<string, Set<string>>();

  while (queue.length > 0) {
    const from = queue.shift();
    if (from === undefined) {
      break;
    }
    for (const edge of outgoing.get(from) ?? []) {
      if (edge.from === edge.to || !itemsById.has(edge.to)) {
        continue;
      }
      if (excluded.has(edge.to)) {
        const referrers = blockedExcludeReferrers.get(edge.to) ?? new Set<string>();
        referrers.add(from);
        blockedExcludeReferrers.set(edge.to, referrers);
        // The reference closure wins over an exclusion; recording the referrer
        // lets the page explain why the row stays checked and locked. The
        // reason is the one the target would have had without the exclusion,
        // because the effective request no longer excludes it.
        if (!included.has(edge.to)) {
          const target = itemsById.get(edge.to);
          const reason: ExportSelectionReason =
            target !== undefined && (statuses.all || statuses.set.has(target.status))
              ? 'status'
              : include.includes(edge.to)
                ? 'include'
                : 'reference';
          included.add(edge.to);
          reasons.set(edge.to, reason);
          queue.push(edge.to);
        }
        continue;
      }
      if (included.has(edge.to)) {
        continue;
      }
      included.add(edge.to);
      reasons.set(edge.to, 'reference');
      queue.push(edge.to);
    }
  }

  const incoming = groupEdges(catalog.edges, 'to');
  const locked = new Map<string, Set<string>>();
  for (const id of included) {
    for (const edge of incoming.get(id) ?? []) {
      if (edge.from === id || !included.has(edge.from)) {
        continue;
      }
      const referrers = locked.get(id) ?? new Set<string>();
      referrers.add(edge.from);
      locked.set(id, referrers);
    }
  }

  for (const unresolved of catalog.unresolved) {
    if (!included.has(unresolved.from)) {
      continue;
    }
    warnings.push({
      code: 'unresolvedReference',
      adrId: unresolved.from,
      destination: unresolved.destination,
    });
  }

  const blockedExcludes: Record<string, readonly string[]> = {};
  for (const [id, referrers] of blockedExcludeReferrers) {
    blockedExcludes[id] = [...referrers].sort();
  }

  const sortedIds = [...included].sort((a, b) => compareItems(a, b, itemsById));
  const lockedRecord: Record<string, readonly string[]> = {};
  for (const [id, referrers] of locked) {
    lockedRecord[id] = [...referrers].sort();
  }
  const reasonRecord: Record<string, ExportSelectionReason> = {};
  for (const id of sortedIds) {
    const reason = reasons.get(id);
    if (reason !== undefined) {
      reasonRecord[id] = reason;
    }
  }

  return {
    includedIds: sortedIds,
    included,
    reasons: reasonRecord,
    locked: lockedRecord,
    blockedExcludes,
    effectiveExclude: [...excluded].filter((id) => !(id in blockedExcludes)).sort(),
    warnings,
    empty: sortedIds.length === 0,
  };
}

function normalizeStatuses(statuses: readonly string[]): { all: boolean; set: Set<string> } {
  const set = new Set<string>();
  let all = false;
  for (const raw of statuses) {
    const status = raw.trim();
    if (status === 'all') {
      all = true;
      continue;
    }
    if (status === '' || status === 'none') {
      continue;
    }
    set.add(status);
  }
  return { all, set };
}

function uniqueIds(ids: readonly string[]): string[] {
  return [...new Set(ids.map((id) => id.trim()).filter((id) => id !== ''))];
}

function groupEdges(
  edges: readonly ExportCatalogEdge[],
  side: 'from' | 'to',
): Map<string, ExportCatalogEdge[]> {
  const grouped = new Map<string, ExportCatalogEdge[]>();
  for (const edge of edges) {
    const key = edge[side];
    const list = grouped.get(key) ?? [];
    list.push(edge);
    grouped.set(key, list);
  }
  return grouped;
}

function compareItems(
  aId: string,
  bId: string,
  itemsById: ReadonlyMap<string, ExportCatalogItem>,
): number {
  const a = itemsById.get(aId);
  const b = itemsById.get(bId);
  if (a === undefined || b === undefined) {
    return aId.localeCompare(bId);
  }
  const statusOrder = statusRank(a.status) - statusRank(b.status);
  if (statusOrder !== 0) {
    return statusOrder;
  }
  if (a.date !== b.date) {
    return b.date.localeCompare(a.date);
  }
  const titleOrder = a.title.toLocaleLowerCase().localeCompare(b.title.toLocaleLowerCase());
  if (titleOrder !== 0) {
    return titleOrder;
  }
  return aId.localeCompare(bId);
}

function statusRank(status: ExportAdrStatus): number {
  const index = EXPORT_STATUS_ORDER.indexOf(status);
  return index < 0 ? EXPORT_STATUS_ORDER.length : index;
}
