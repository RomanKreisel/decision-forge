import { describe, expect, it } from 'vitest';
import {
  ADR_STATUS_PALETTE,
  statusStyle,
  statusDotStyle,
  statusClass,
} from './adr-status';
import type { AdrStatus } from '../core/model/adr.model';

function hexToRgb(hex: string): [number, number, number] {
  const m = /^#([0-9a-f]{6})$/i.exec(hex);
  if (!m || !m[1]) throw new Error(`bad hex: ${hex}`);
  const n = parseInt(m[1], 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function luminance([r, g, b]: [number, number, number]): number {
  const f = (c: number) => {
    const s = c / 255;
    return s <= 0.03928 ? s / 12.92 : Math.pow((s + 0.055) / 1.055, 2.4);
  };
  return 0.2126 * f(r) + 0.7152 * f(g) + 0.0722 * f(b);
}

function contrast(a: string, b: string): number {
  const l1 = luminance(hexToRgb(a));
  const l2 = luminance(hexToRgb(b));
  const hi = Math.max(l1, l2);
  const lo = Math.min(l1, l2);
  return (hi + 0.05) / (lo + 0.05);
}

describe('adr-status palette', () => {
  const statuses: AdrStatus[] = ['proposed', 'accepted', 'deprecated', 'superseded', 'rejected'];

  it('has WCAG AA contrast for every status in light and dark', () => {
    for (const s of statuses) {
      const p = ADR_STATUS_PALETTE[s];
      expect(contrast(p.fg, p.bg), `${s} light`).toBeGreaterThanOrEqual(4.5);
      expect(contrast(p.fgDark, p.bgDark), `${s} dark`).toBeGreaterThanOrEqual(4.5);
    }
  });

  it('exposes helpers for class and light-dark styles', () => {
    for (const s of statuses) {
      expect(statusClass(s)).toContain(`df-status--${s}`);
      expect(statusStyle(s)).toContain('light-dark(');
      expect(statusDotStyle(s)).toContain('--df-dot');
    }
  });
});
