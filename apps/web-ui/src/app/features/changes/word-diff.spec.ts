import { describe, expect, it } from 'vitest';
import { blockDiff, fullFileDiff, trailingNewlineChange } from './word-diff';

describe('blockDiff', () => {
  it('keeps unchanged words and highlights only the changed word', () => {
    const lines = blockDiff('We use SQLite for storage.\n', 'We use DuckDB for storage.\n');
    expect(lines).toHaveLength(1);
    expect(lines[0]?.kind).toBe('change');
    const segments = lines[0]?.segments ?? [];
    expect(segments.filter((segment) => segment.kind === 'same').map((segment) => segment.text).join('')).toContain('We use ');
    expect(segments.some((segment) => segment.kind === 'del' && segment.text === 'SQLite')).toBe(true);
    expect(segments.some((segment) => segment.kind === 'add' && segment.text === 'DuckDB')).toBe(true);
  });

  it('renders pure deletions and additions as their own lines', () => {
    const lines = blockDiff('A\nB\n', 'A\nC\nB\n');
    expect(lines.map((line) => line.kind)).toEqual(['same', 'add', 'same']);
    expect(lines[1]?.segments[0]).toEqual({ kind: 'add', text: 'C' });
  });

  it('returns one unchanged line for identical text', () => {
    expect(blockDiff('same\n', 'same\n')).toEqual([{ kind: 'same', segments: [{ kind: 'same', text: 'same\n' }] }]);
  });
});

describe('fullFileDiff', () => {
  it('keeps the whole file and highlights a changed word on a paired line', () => {
    const rows = fullFileDiff('Header\nWe use SQLite.\nFooter\n', 'Header\nWe use DuckDB.\nFooter\n');
    expect(rows.map((row) => row.kind)).toEqual(['same', 'change', 'same']);
    const changed = rows[1]?.segments ?? [];
    expect(changed.some((segment) => segment.kind === 'del' && segment.text.includes('SQLite'))).toBe(true);
    expect(changed.some((segment) => segment.kind === 'add' && segment.text.includes('DuckDB'))).toBe(true);
    expect(rows[1]?.oldLine).toBe(2);
    expect(rows[1]?.newLine).toBe(2);
  });

  it('keeps pure additions and deletions as separate red/green rows', () => {
    const rows = fullFileDiff('A\nB\n', 'A\nC\nB\nD\n');
    expect(rows.map((row) => row.kind)).toEqual(['same', 'add', 'same', 'add']);
    expect(rows[1]?.segments[0]?.text).toBe('C');
    expect(rows[3]?.segments[0]?.text).toBe('D');
  });
});

describe('trailingNewlineChange', () => {
  it('reports an added or removed final newline', () => {
    expect(trailingNewlineChange('line', 'line\n')).toBe('added');
    expect(trailingNewlineChange('line\n', 'line')).toBe('removed');
    expect(trailingNewlineChange('line\r\n', 'line')).toBe('removed');
  });

  it('ignores real text changes and unchanged content', () => {
    expect(trailingNewlineChange('old\n', 'new')).toBeNull();
    expect(trailingNewlineChange('same\n', 'same\n')).toBeNull();
  });
});
