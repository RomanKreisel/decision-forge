import { describe, expect, it } from 'vitest';
import { computeExportSelection } from './export-selection';
import type {
  ExportCatalog,
  ExportCatalogEdge,
  ExportCatalogItem,
  ExportSelectionOptions,
} from './model/export.model';

function adr(
  id: string,
  status: ExportCatalogItem['status'] = 'accepted',
  date = '2026-01-01',
  title = id,
): ExportCatalogItem {
  return { id, title, status, date, summaryState: 'missing' };
}

function edge(from: string, to: string, kind: ExportCatalogEdge['kind'] = 'body'): ExportCatalogEdge {
  return { from, to, kind };
}

function catalog(items: ExportCatalogItem[], edges: ExportCatalogEdge[] = []): ExportCatalog {
  return { items, edges, unresolved: [], aiAvailable: false };
}

function options(partial: Partial<ExportSelectionOptions> = {}): ExportSelectionOptions {
  return { statuses: ['accepted'], include: [], exclude: [], ...partial };
}

describe('computeExportSelection', () => {
  it('seeds accepted ADRs by default and leaves other statuses out', () => {
    const result = computeExportSelection(
      catalog([adr('a'), adr('b', 'proposed')]),
      options(),
    );

    expect(result.includedIds).toEqual(['a']);
    expect(result.reasons['a']).toBe('status');
    expect(result.reasons['b']).toBeUndefined();
    expect(result.locked).toEqual({});
    expect(result.empty).toBe(false);
  });

  it('supports all statuses and locks referenced seeds', () => {
    const result = computeExportSelection(
      catalog([adr('a'), adr('b', 'proposed')], [edge('b', 'a')]),
      options({ statuses: ['all'] }),
    );

    expect(result.includedIds).toEqual(['a', 'b']);
    expect(result.locked['a']).toEqual(['b']);
    expect(result.locked['b']).toBeUndefined();
  });

  it('adds explicit includes to the status seeds and follows their closure', () => {
    const result = computeExportSelection(
      catalog([adr('a'), adr('b', 'proposed'), adr('c', 'rejected')], [
        edge('b', 'c'),
      ]),
      options({ include: ['b'] }),
    );

    expect(result.includedIds).toEqual(['a', 'b', 'c']);
    expect(result.reasons['a']).toBe('status');
    expect(result.reasons['b']).toBe('include');
    expect(result.reasons['c']).toBe('reference');
    expect(result.locked['c']).toEqual(['b']);
  });

  it('supports an exact include set when no status seeds are selected', () => {
    const result = computeExportSelection(
      catalog([adr('a'), adr('b', 'proposed')], [edge('b', 'a')]),
      options({ statuses: [], include: ['b'] }),
    );

    expect(result.includedIds).toEqual(['a', 'b']);
    expect(result.reasons['b']).toBe('include');
    expect(result.reasons['a']).toBe('reference');
    expect(result.locked['a']).toEqual(['b']);
  });

  it('pulls a linked non-accepted ADR in transitively', () => {
    const result = computeExportSelection(
      catalog(
        [adr('a'), adr('b', 'proposed'), adr('c', 'rejected')],
        [edge('a', 'b'), edge('b', 'c')],
      ),
      options(),
    );

    expect(result.includedIds).toEqual(['a', 'b', 'c']);
    expect(result.reasons['b']).toBe('reference');
    expect(result.reasons['c']).toBe('reference');
    expect(result.locked['b']).toEqual(['a']);
    expect(result.locked['c']).toEqual(['b']);
  });

  it('handles diamond closures without duplicating ADRs', () => {
    const result = computeExportSelection(
      catalog(
        [adr('a'), adr('b', 'proposed'), adr('c', 'rejected'), adr('d', 'deprecated')],
        [edge('a', 'b'), edge('a', 'c'), edge('b', 'd'), edge('c', 'd')],
      ),
      options(),
    );

    expect(result.includedIds).toEqual(['a', 'b', 'd', 'c']);
    expect(result.locked['d']).toEqual(['b', 'c']);
  });

  it('is cycle-safe and locks both ends of a cycle', () => {
    const result = computeExportSelection(
      catalog([adr('a'), adr('b', 'proposed')], [edge('a', 'b'), edge('b', 'a')]),
      options(),
    );

    expect(result.includedIds).toEqual(['a', 'b']);
    expect(result.locked['a']).toEqual(['b']);
    expect(result.locked['b']).toEqual(['a']);
  });

  it('does not let a self-link lock its own ADR', () => {
    const result = computeExportSelection(
      catalog([adr('a')], [edge('a', 'a')]),
      options(),
    );

    expect(result.includedIds).toEqual(['a']);
    expect(result.locked['a']).toBeUndefined();
  });

  it('treats supersededBy edges like body references', () => {
    const result = computeExportSelection(
      catalog([adr('a'), adr('s', 'superseded')], [edge('a', 's', 'supersededBy')]),
      options(),
    );

    expect(result.includedIds).toEqual(['a', 's']);
    expect(result.locked['s']).toEqual(['a']);
  });

  it('honours an exclusion that no included ADR references', () => {
    const result = computeExportSelection(
      catalog([adr('a'), adr('b', 'proposed'), adr('c', 'rejected')], [edge('a', 'b')]),
      options({ exclude: ['c'] }),
    );

    expect(result.includedIds).toEqual(['a', 'b']);
    expect(result.effectiveExclude).toEqual(['c']);
    expect(result.blockedExcludes).toEqual({});
  });

  it('keeps a referenced target included when it was excluded, and reports the referrers', () => {
    const result = computeExportSelection(
      catalog([adr('a'), adr('b', 'proposed')], [edge('b', 'a')]),
      options({ include: ['b'], exclude: ['a'] }),
    );

    expect(result.includedIds).toEqual(['a', 'b']);
    expect(result.blockedExcludes['a']).toEqual(['b']);
    expect(result.locked['a']).toEqual(['b']);
    expect(result.reasons['a']).toBe('status');
    expect(result.effectiveExclude).toEqual([]);
  });

  it('returns an empty selection for no status seeds and no includes', () => {
    const result = computeExportSelection(catalog([adr('a')]), options({ statuses: [] }));

    expect(result.includedIds).toEqual([]);
    expect(result.empty).toBe(true);
    expect(result.effectiveExclude).toEqual([]);
  });

  it('reports unknown include and exclude ids without throwing', () => {
    const result = computeExportSelection(
      catalog([adr('a')]),
      options({ include: ['missing'], exclude: ['gone'] }),
    );

    expect(result.includedIds).toEqual(['a']);
    expect(result.warnings.map((warning) => warning.code)).toEqual([
      'unknownInclude',
      'unknownExclude',
    ]);
  });

  it('reports unresolved references only for included sources', () => {
    const result = computeExportSelection(
      {
        ...catalog([adr('a'), adr('b', 'proposed')]),
        unresolved: [
          { from: 'a', kind: 'body', destination: 'missing_00000000-0000-4000-8000-000000000000.md' },
          { from: 'b', kind: 'supersededBy', destination: 'gone_00000000-0000-4000-8000-000000000001.md' },
        ],
      },
      options(),
    );

    expect(result.warnings).toEqual([
      {
        code: 'unresolvedReference',
        adrId: 'a',
        destination: 'missing_00000000-0000-4000-8000-000000000000.md',
      },
    ]);
  });

  it('sorts included ADRs by status order, then date descending, title, and id', () => {
    const result = computeExportSelection(
      catalog([
        adr('z', 'accepted', '2026-01-01', 'Zeta'),
        adr('y', 'accepted', '2026-03-01', 'Alpha'),
        adr('x', 'proposed', '2026-05-01', 'Proposal'),
        adr('w', 'accepted', '2026-03-01', 'Beta'),
      ]),
      options({ statuses: ['all'] }),
    );

    expect(result.includedIds).toEqual(['y', 'w', 'z', 'x']);
  });
});
