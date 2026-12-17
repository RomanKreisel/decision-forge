/**
 * Helpers for the Markdown document an ADR author edits: the body that follows
 * the YAML frontmatter, starting with the single H1 line that carries the ADR
 * title. The split mirrors `splitH1` in `pkg/adr/adr.go` so the SPA and the Go
 * server agree on where the title ends and the body begins.
 */
export interface AdrDocumentParts {
  title: string;
  body: string;
}

/** Extracts the H1 title from a Markdown document and returns the body below it. */
export function splitAdrDocument(document: string): AdrDocumentParts {
  const rest = document.replace(/^[\r\n]+/, '');
  if (rest === '') {
    return { title: '', body: '' };
  }

  const newlineIndex = rest.indexOf('\n');
  const line = newlineIndex === -1 ? rest : rest.slice(0, newlineIndex);
  const title = parseH1Line(line);
  if (title === null) {
    return { title: '', body: rest };
  }

  const remainder = newlineIndex === -1 ? '' : rest.slice(newlineIndex + 1);
  return { title, body: remainder.replace(/^[\r\n]+/, '') };
}

/**
 * Builds the Markdown document for an ADR from its title and body, using the
 * same layout the canonical on-disk format uses: `# <title>`, a blank line,
 * then the body.
 */
export function joinAdrDocument(title: string, body: string): string {
  const heading = `# ${title}`;
  return body === '' ? `${heading}\n` : `${heading}\n\n${body}`;
}

/**
 * Removes a leading YAML frontmatter block from a Markdown document. Text
 * without frontmatter is returned unchanged.
 */
export function stripAdrFrontmatter(document: string): string {
  const normalized = document.replace(/\r\n/g, '\n');
  const lines = normalized.split('\n');
  if (lines[0] !== '---') {
    return normalized;
  }
  for (let i = 1; i < lines.length; i++) {
    if (lines[i] === '---') {
      return lines.slice(i + 1).join('\n');
    }
  }
  return normalized;
}

/**
 * Extracts the editable body below the H1 from an ADR template. The template's
 * frontmatter is supplied by the ADR form itself, so only the Markdown body is
 * used to seed a new ADR.
 */
export function templateDocumentBody(template: string): string {
  return splitAdrDocument(stripAdrFrontmatter(template)).body;
}

function parseH1Line(line: string): string | null {
  const normalized = line.replace(/\r$/, '');
  if (!normalized.startsWith('# ')) {
    return null;
  }
  return normalized.slice('# '.length).trim();
}
