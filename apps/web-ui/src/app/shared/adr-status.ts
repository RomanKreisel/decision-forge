import type { AdrStatus } from '../core/model/adr.model';

export type { AdrStatus } from '../core/model/adr.model';

export interface StatusPaletteEntry {
  fg: string;
  bg: string;
  fgDark: string;
  bgDark: string;
}

// WCAG AA text contrast (>= 4.5:1) against the paired background in both schemes.
// Kept as the only intentional color literals in app component code (plan A2/A4).
const PROPOSED_STATUS: StatusPaletteEntry = { fg: '#0b57d0', bg: '#d3e3fd', fgDark: '#a8c7fa', bgDark: '#0842a0' };
const ACCEPTED_STATUS: StatusPaletteEntry = { fg: '#146c2e', bg: '#c4eed0', fgDark: '#6dd58c', bgDark: '#0f5223' };
const DEPRECATED_STATUS: StatusPaletteEntry = { fg: '#8a4b00', bg: '#ffddb7', fgDark: '#ffb86f', bgDark: '#663800' };
const SUPERSEDED_STATUS: StatusPaletteEntry = { fg: '#6f2da8', bg: '#eedcff', fgDark: '#d9bafd', bgDark: '#56207f' };
const REJECTED_STATUS: StatusPaletteEntry = { fg: '#b3261e', bg: '#f9dedc', fgDark: '#ffb4ab', bgDark: '#8c1d18' };

export const ADR_STATUS_PALETTE: Record<AdrStatus, StatusPaletteEntry> = {
  proposed: PROPOSED_STATUS,
  accepted: ACCEPTED_STATUS,
  deprecated: DEPRECATED_STATUS,
  superseded: SUPERSEDED_STATUS,
  rejected: REJECTED_STATUS,
};

/**
 * Statuses selected by default on every ADR browse/search surface. Every
 * status is visible until the user narrows the list, so superseded and
 * rejected history never disappears silently.
 */
export const DEFAULT_ADR_STATUSES: readonly AdrStatus[] = [
  'proposed',
  'accepted',
  'deprecated',
  'superseded',
  'rejected',
];

/** True when the selection is exactly the default set (order-independent). */
export function isDefaultStatusSelection(statuses: readonly AdrStatus[]): boolean {
  return (
    statuses.length === DEFAULT_ADR_STATUSES.length &&
    DEFAULT_ADR_STATUSES.every((status) => statuses.includes(status))
  );
}


function cssLightDark(fg: string, bg: string, fgDark: string, bgDark: string): string {
  return `--df-pill-fg: light-dark(${fg}, ${fgDark}); --df-pill-bg: light-dark(${bg}, ${bgDark});`;
}

export function statusStyle(status: AdrStatus): string {
  const p = ADR_STATUS_PALETTE[status] ?? PROPOSED_STATUS;
  return cssLightDark(p.fg, p.bg, p.fgDark, p.bgDark);
}

export function statusDotStyle(status: AdrStatus): string {
  const p = ADR_STATUS_PALETTE[status] ?? PROPOSED_STATUS;
  return `--df-dot: light-dark(${p.fg}, ${p.fgDark});`;
}

export function statusClass(status: AdrStatus): string {
  return `df-status df-status--${status}`;
}

/** @deprecated Use statusStyle/statusClass; kept only for migration safety. */
export function getStatusColor(status: AdrStatus): string {
  return ADR_STATUS_PALETTE[status]?.fg ?? '#475467';
}
