/**
 * Parses a unified diff into presentational rows.
 *
 * The backend stores each file's gotextdiff output verbatim; rendering that
 * text in a `<pre>` looks like a developer tool. The card instead shows the
 * file header itself and colours additions/deletions, so this parser splits
 * the text into typed lines with old/new line numbers from the hunk headers.
 * File headers (`---`/`+++`) are dropped (the card shows the path from the
 * API); the ambiguity with a deleted line whose content starts with `-- ` is
 * resolved by only treating them as headers before the first hunk.
 */
export type DiffLineKind = 'add' | 'del' | 'context' | 'hunk' | 'meta';

export interface DiffLine {
  kind: DiffLineKind;
  text: string;
  /** Old-file line number, null for additions. */
  oldLine: number | null;
  /** New-file line number, null for deletions. */
  newLine: number | null;
}

const HUNK_RE = /^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/;

export function parseUnifiedDiff(diff: string): DiffLine[] {
  if (diff === '') {
    return [];
  }
  const lines: DiffLine[] = [];
  let oldLine = 0;
  let newLine = 0;
  let inHunk = false;

  for (const raw of diff.split(/\r?\n/)) {
    if (!inHunk && (raw.startsWith('--- ') || raw.startsWith('+++ '))) {
      continue;
    }
    const hunk = HUNK_RE.exec(raw);
    if (hunk !== null) {
      oldLine = Number(hunk[1]);
      newLine = Number(hunk[2]);
      inHunk = true;
      lines.push({ kind: 'hunk', text: '', oldLine: null, newLine: null });
      continue;
    }
    if (raw.startsWith('\\')) {
      lines.push({ kind: 'meta', text: raw.replace(/^\\\s?/, ''), oldLine: null, newLine: null });
      continue;
    }
    if (raw.startsWith('+')) {
      lines.push({ kind: 'add', text: raw.slice(1), oldLine: null, newLine });
      newLine += 1;
      continue;
    }
    if (raw.startsWith('-')) {
      lines.push({ kind: 'del', text: raw.slice(1), oldLine, newLine: null });
      oldLine += 1;
      continue;
    }
    if (raw === '') {
      continue;
    }
    lines.push({
      kind: 'context',
      text: raw.startsWith(' ') ? raw.slice(1) : raw,
      oldLine,
      newLine,
    });
    oldLine += 1;
    newLine += 1;
  }
  return lines;
}
