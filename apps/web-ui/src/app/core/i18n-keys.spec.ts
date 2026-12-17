import { describe, expect, it } from 'vitest';
import enJson from '../../assets/i18n/en.json';
import deJson from '../../assets/i18n/de.json';
import type { AdrStatus } from './model/adr.model';
import { ADR_ROLES } from './model/adr.model';

function flatKeys(value: unknown, prefix = ''): string[] {
  if (value === null || typeof value !== 'object' || Array.isArray(value)) {
    return prefix ? [prefix] : [];
  }
  const keys: string[] = [];
  for (const [key, child] of Object.entries(value as Record<string, unknown>)) {
    const path = prefix ? `${prefix}.${key}` : key;
    keys.push(...flatKeys(child, path));
  }
  return keys;
}

describe('i18n key sets', () => {
  it('keeps the en and de key sets in sync', () => {
    expect(flatKeys(enJson).sort()).toEqual(flatKeys(deJson).sort());
  });

  it('provides a translation for every AdrStatus in both locales', () => {
    const statuses: AdrStatus[] = ['proposed', 'accepted', 'deprecated', 'superseded', 'rejected'];
    for (const status of statuses) {
      expect(flatKeys(enJson)).toContain(`adr.status.${status}`);
      expect(flatKeys(deJson)).toContain(`adr.status.${status}`);
    }
  });

  it('provides a translation for every AdrRole in both locales', () => {
    for (const role of ADR_ROLES) {
      expect(flatKeys(enJson)).toContain(`adr.role.${role}`);
      expect(flatKeys(deJson)).toContain(`adr.role.${role}`);
    }
  });

  it('provides a translation for every stance in both locales', () => {
    for (const stance of ['agree', 'disagree', 'neutral']) {
      expect(flatKeys(enJson)).toContain(`adr.stance.${stance}`);
      expect(flatKeys(deJson)).toContain(`adr.stance.${stance}`);
    }
  });
});
