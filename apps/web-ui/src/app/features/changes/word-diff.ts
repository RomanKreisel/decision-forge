/** Word-level diff for a single change block. */

export type DiffKind = 'same' | 'add' | 'del';
export type BlockLineKind = 'same' | 'add' | 'del' | 'change';

export interface DiffSegment {
  kind: DiffKind;
  text: string;
}

export interface BlockDiffLine {
  kind: BlockLineKind;
  segments: DiffSegment[];
}

/** Blocks are small; fall back to a line diff beyond this to stay responsive. */
const MAX_TOKENS = 600;
const MAX_CELLS = MAX_TOKENS * MAX_TOKENS;

function tokenize(text: string): string[] {
  return text.match(/\s+|[^\s]+/g) ?? [];
}

function token(tokens: string[], index: number): string {
  return tokens[index] ?? '';
}

function lineFallback(oldText: string, newText: string): BlockDiffLine[] {
  const lines: BlockDiffLine[] = [];
  for (const text of oldText.split('\n')) {
    lines.push({ kind: 'del', segments: text === '' ? [] : [{ kind: 'del', text }] });
  }
  for (const text of newText.split('\n')) {
    lines.push({ kind: 'add', segments: text === '' ? [] : [{ kind: 'add', text }] });
  }
  return lines;
}

/** Longest-common-subsequence tokens, returned as a same/del/add stream. */
function diffTokens(before: string[], after: string[]): DiffSegment[] {
  let prefix = 0;
  while (prefix < before.length && prefix < after.length && token(before, prefix) === token(after, prefix)) {
    prefix++;
  }
  let suffix = 0;
  while (
    suffix < before.length - prefix &&
    suffix < after.length - prefix &&
    token(before, before.length - 1 - suffix) === token(after, after.length - 1 - suffix)
  ) {
    suffix++;
  }
  const out: DiffSegment[] = [];
  for (let i = 0; i < prefix; i++) out.push({ kind: 'same', text: token(before, i) });
  out.push(...lcsMiddle(before.slice(prefix, before.length - suffix), after.slice(prefix, after.length - suffix)));
  for (let i = before.length - suffix; i < before.length; i++) out.push({ kind: 'same', text: token(before, i) });
  return out;
}

function lcsMiddle(a: string[], b: string[]): DiffSegment[] {
  if (a.length === 0) return b.map((text) => ({ kind: 'add', text }));
  if (b.length === 0) return a.map((text) => ({ kind: 'del', text }));
  if (a.length * b.length > MAX_CELLS) {
    return [...a.map((text) => ({ kind: 'del' as const, text })), ...b.map((text) => ({ kind: 'add' as const, text }))];
  }
  const cols = b.length + 1;
  const table = new Uint16Array((a.length + 1) * cols);
  const cell = (row: number, col: number): number => table[row * cols + col] ?? 0;
  for (let i = a.length - 1; i >= 0; i--) {
    for (let j = b.length - 1; j >= 0; j--) {
      table[i * cols + j] =
        token(a, i) === token(b, j)
          ? cell(i + 1, j + 1) + 1
          : Math.max(cell(i + 1, j), cell(i, j + 1));
    }
  }
  const out: DiffSegment[] = [];
  let i = 0;
  let j = 0;
  while (i < a.length && j < b.length) {
    if (token(a, i) === token(b, j)) {
      out.push({ kind: 'same', text: token(a, i) });
      i++;
      j++;
    } else if (cell(i + 1, j) >= cell(i, j + 1)) {
      out.push({ kind: 'del', text: token(a, i) });
      i++;
    } else {
      out.push({ kind: 'add', text: token(b, j) });
      j++;
    }
  }
  while (i < a.length) {
    out.push({ kind: 'del', text: token(a, i) });
    i++;
  }
  while (j < b.length) {
    out.push({ kind: 'add', text: token(b, j) });
    j++;
  }
  return out;
}

function lineKind(segments: DiffSegment[]): BlockLineKind {
  const added = segments.some((segment) => segment.kind === 'add');
  const deleted = segments.some((segment) => segment.kind === 'del');
  if (added && deleted) return 'change';
  if (added) return 'add';
  if (deleted) return 'del';
  return 'same';
}

function foldLines(ops: DiffSegment[]): BlockDiffLine[] {
  const lines: BlockDiffLine[] = [];
  let segments: DiffSegment[] = [];
  const flush = (): void => {
    lines.push({ kind: lineKind(segments), segments });
    segments = [];
  };
  for (const op of ops) {
    const parts = op.text.split('\n');
    parts.forEach((part, index) => {
      if (part !== '') {
        segments.push({ kind: op.kind, text: part });
      }
      if (index < parts.length - 1) {
        flush();
      }
    });
  }
  if (segments.length > 0 || lines.length === 0) {
    flush();
  }
  return lines;
}

/**
 * Renders a block as lines whose segments carry the changed words. Adjacent
 * delete/insert segments on one line are kept inline so the UI can highlight
 * only the words that actually changed.
 */
export function blockDiff(oldText: string, newText: string): BlockDiffLine[] {
  if (oldText === newText) {
    return [{ kind: 'same', segments: [{ kind: 'same', text: oldText }] }];
  }
  const before = tokenize(oldText);
  const after = tokenize(newText);
  if (before.length > MAX_TOKENS || after.length > MAX_TOKENS) {
    return lineFallback(oldText, newText);
  }
  return foldLines(diffTokens(before, after));
}

export interface FileDiffLine extends BlockDiffLine {
  oldLine?: number;
  newLine?: number;
}

export type NewlineChange = 'added' | 'removed';

/**
 * Detects a block whose only difference is the final line ending. A line-based
 * diff cannot show that edit, so the review surface renders it as an explicit
 * "final newline added/removed" marker instead of an invisible empty line.
 */
export function trailingNewlineChange(oldText: string, newText: string): NewlineChange | null {
  if (oldText === newText) {
    return null;
  }
  const oldHasNewline = /\r?\n$/.test(oldText);
  const newHasNewline = /\r?\n$/.test(newText);
  if (oldHasNewline === newHasNewline) {
    return null;
  }
  const withoutFinalNewline = (text: string): string => text.replace(/\r?\n$/, '');
  if (withoutFinalNewline(oldText) !== withoutFinalNewline(newText)) {
    return null;
  }
  return newHasNewline ? 'added' : 'removed';
}

interface LineOp {
  kind: 'same' | 'del' | 'add';
  text: string;
  oldLine?: number;
  newLine?: number;
}

/** Line-level LCS over the whole file, with word highlights on paired lines. */
export function fullFileDiff(oldText: string, newText: string): FileDiffLine[] {
  const oldLines = splitLines(oldText);
  const newLines = splitLines(newText);
  const cols = newLines.length + 1;
  const table = new Uint16Array((oldLines.length + 1) * cols);
  const cell = (row: number, col: number): number => table[row * cols + col] ?? 0;
  for (let i = oldLines.length - 1; i >= 0; i--) {
    for (let j = newLines.length - 1; j >= 0; j--) {
      table[i * cols + j] =
        oldLines[i] === newLines[j]
          ? cell(i + 1, j + 1) + 1
          : Math.max(cell(i + 1, j), cell(i, j + 1));
    }
  }

  const ops: LineOp[] = [];
  let i = 0;
  let j = 0;
  while (i < oldLines.length && j < newLines.length) {
    if (oldLines[i] === newLines[j]) {
      ops.push({ kind: 'same', text: oldLines[i] ?? '', oldLine: i + 1, newLine: j + 1 });
      i++;
      j++;
    } else if (cell(i + 1, j) >= cell(i, j + 1)) {
      ops.push({ kind: 'del', text: oldLines[i] ?? '', oldLine: i + 1 });
      i++;
    } else {
      ops.push({ kind: 'add', text: newLines[j] ?? '', newLine: j + 1 });
      j++;
    }
  }
  while (i < oldLines.length) {
    ops.push({ kind: 'del', text: oldLines[i] ?? '', oldLine: i + 1 });
    i++;
  }
  while (j < newLines.length) {
    ops.push({ kind: 'add', text: newLines[j] ?? '', newLine: j + 1 });
    j++;
  }

  const rows: FileDiffLine[] = [];
  let index = 0;
  while (index < ops.length) {
    const op = ops[index];
    if (op === undefined) {
      break;
    }
    if (op.kind === 'same') {
      rows.push({ kind: 'same', segments: [{ kind: 'same', text: op.text }], oldLine: op.oldLine, newLine: op.newLine });
      index++;
      continue;
    }
    const deleted: LineOp[] = [];
    const added: LineOp[] = [];
    while (index < ops.length && ops[index]?.kind !== 'same') {
      const change = ops[index];
      if (change?.kind === 'del') {
        deleted.push(change);
      } else if (change?.kind === 'add') {
        added.push(change);
      }
      index++;
    }
    const pairs = Math.max(deleted.length, added.length);
    for (let pair = 0; pair < pairs; pair++) {
      const before = deleted[pair];
      const after = added[pair];
      if (before !== undefined && after !== undefined) {
        rows.push({
          kind: 'change',
          segments: blockDiff(before.text, after.text).flatMap((line) => line.segments),
          oldLine: before.oldLine,
          newLine: after.newLine,
        });
      } else if (before !== undefined) {
        rows.push({ kind: 'del', segments: [{ kind: 'del', text: before.text }], oldLine: before.oldLine });
      } else if (after !== undefined) {
        rows.push({ kind: 'add', segments: [{ kind: 'add', text: after.text }], newLine: after.newLine });
      }
    }
  }
  return rows;
}

function splitLines(text: string): string[] {
  const lines = text.split('\n');
  if (lines.length > 0 && lines[lines.length - 1] === '') {
    lines.pop();
  }
  return lines;
}
