import { describe, expect, it } from 'vitest';
import { parseUnifiedDiff } from './diff-view';

const DIFF = [
  '--- docs/adr/decision_1.md',
  '+++ docs/adr/decision_1.md',
  '@@ -3,4 +3,5 @@',
  ' ## Context',
  '-Old paragraph.',
  '+New paragraph.',
  '+An extra line.',
  ' ## Decision',
].join('\n');

describe('parseUnifiedDiff', () => {
  it('drops file headers and classifies hunk, context, add, and del lines', () => {
    expect(parseUnifiedDiff(DIFF)).toEqual([
      { kind: 'hunk', text: '', oldLine: null, newLine: null },
      { kind: 'context', text: '## Context', oldLine: 3, newLine: 3 },
      { kind: 'del', text: 'Old paragraph.', oldLine: 4, newLine: null },
      { kind: 'add', text: 'New paragraph.', oldLine: null, newLine: 4 },
      { kind: 'add', text: 'An extra line.', oldLine: null, newLine: 5 },
      { kind: 'context', text: '## Decision', oldLine: 5, newLine: 6 },
    ]);
  });

  it('tracks line numbers across multiple hunks', () => {
    const diff = [
      '@@ -1,1 +1,1 @@',
      '-one',
      '+ONE',
      '@@ -10,1 +12,1 @@',
      '-ten',
      '+twelve',
    ].join('\n');
    const lines = parseUnifiedDiff(diff);
    expect(lines.filter((line) => line.kind === 'del').map((line) => line.oldLine)).toEqual([1, 10]);
    expect(lines.filter((line) => line.kind === 'add').map((line) => line.newLine)).toEqual([1, 12]);
  });

  it('keeps a deleted line that happens to start with -- inside a hunk', () => {
    const lines = parseUnifiedDiff(['@@ -1,1 +1,1 @@', '--- old comment', '+++ new comment'].join('\n'));
    expect(lines).toEqual([
      { kind: 'hunk', text: '', oldLine: null, newLine: null },
      { kind: 'del', text: '-- old comment', oldLine: 1, newLine: null },
      { kind: 'add', text: '++ new comment', oldLine: null, newLine: 1 },
    ]);
  });

  it('renders the no-newline marker as meta text', () => {
    const lines = parseUnifiedDiff(['@@ -1,1 +1,1 @@', '-a', '\\ No newline at end of file', '+b'].join('\n'));
    expect(lines.find((line) => line.kind === 'meta')?.text).toBe('No newline at end of file');
  });

  it('handles a hunk header without explicit counts and empty input', () => {
    expect(parseUnifiedDiff('@@ -5 +7 @@\n context')).toEqual([
      { kind: 'hunk', text: '', oldLine: null, newLine: null },
      { kind: 'context', text: 'context', oldLine: 5, newLine: 7 },
    ]);
    expect(parseUnifiedDiff('')).toEqual([]);
  });
});
