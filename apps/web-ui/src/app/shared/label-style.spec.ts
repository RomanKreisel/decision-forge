import { describe, expect, it } from 'vitest';
import { labelClass, labelSlot } from './label-style';

describe('labelSlot', () => {
  // Mirrored by pkg/export/labels_test.go.
  it('matches the Go golden vectors', () => {
    expect(labelSlot('Security')).toBe(7);
    expect(labelSlot('Performance')).toBe(9);
    expect(labelSlot('Process')).toBe(2);
    expect(labelSlot('Data')).toBe(1);
    expect(labelSlot('Technology')).toBe(7);
    expect(labelSlot('AI')).toBe(11);
    expect(labelSlot('UX')).toBe(8);
    expect(labelSlot('Integration')).toBe(5);
  });

  it('trims surrounding whitespace', () => {
    expect(labelSlot('  Security  ')).toBe(labelSlot('Security'));
  });

  it('is stable and in range', () => {
    for (const name of ['Security', 'custom label', '', 'Ärger']) {
      const slot = labelSlot(name);
      expect(slot).toBeGreaterThanOrEqual(0);
      expect(slot).toBeLessThan(12);
      expect(labelSlot(name)).toBe(slot);
    }
  });
});

describe('labelClass', () => {
  it('builds the palette class', () => {
    expect(labelClass('Security')).toBe('df-label-chip df-label-chip--c7');
  });
});
