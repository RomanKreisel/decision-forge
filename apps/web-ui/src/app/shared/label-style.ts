/**
 * Deterministic label palette. The FNV-1a hash and the 12-slot palette are
 * mirrored by `pkg/export/labels.go`; changing either is a visual change that
 * must update both tests and both stylesheets.
 */
export const LABEL_PALETTE_SIZE = 12;
const FNV_OFFSET_BASIS = 2_166_136_261;
const FNV_PRIME = 16_777_619;

/** Stable 0-based palette slot for a label name. */
export function labelSlot(name: string): number {
  const bytes = new TextEncoder().encode(name.trim());
  let hash = FNV_OFFSET_BASIS >>> 0;
  for (const byte of bytes) {
    hash ^= byte;
    hash = Math.imul(hash, FNV_PRIME) >>> 0;
  }
  return hash % LABEL_PALETTE_SIZE;
}

/** The class list for one label chip. */
export function labelClass(name: string): string {
  return `df-label-chip df-label-chip--c${labelSlot(name)}`;
}
