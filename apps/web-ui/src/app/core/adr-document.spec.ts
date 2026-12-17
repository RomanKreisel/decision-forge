import { describe, expect, it } from 'vitest';
import { joinAdrDocument, splitAdrDocument, stripAdrFrontmatter, templateDocumentBody } from './adr-document';

describe('splitAdrDocument', () => {
  it('splits the H1 title from the body', () => {
    expect(splitAdrDocument('# Alpha Decision\n\n## Context\n\nBody.')).toEqual({
      title: 'Alpha Decision',
      body: '## Context\n\nBody.',
    });
  });

  it('skips leading blank lines before the H1', () => {
    expect(splitAdrDocument('\n\r\n# Alpha Decision\n\nBody.')).toEqual({
      title: 'Alpha Decision',
      body: 'Body.',
    });
  });

  it('trims surrounding whitespace from the title', () => {
    expect(splitAdrDocument('#   Alpha Decision  \nBody.')).toEqual({
      title: 'Alpha Decision',
      body: 'Body.',
    });
  });

  it('handles an H1-only document', () => {
    expect(splitAdrDocument('# Alpha Decision')).toEqual({ title: 'Alpha Decision', body: '' });
  });

  it('handles an empty title', () => {
    expect(splitAdrDocument('# \n\nBody.')).toEqual({ title: '', body: 'Body.' });
  });

  it('returns the raw text as the body when no H1 begins the document', () => {
    expect(splitAdrDocument('## Context\n\nBody.')).toEqual({ title: '', body: '## Context\n\nBody.' });
  });

  it('does not treat a heading without a space as an H1', () => {
    expect(splitAdrDocument('#Alpha\n\nBody.')).toEqual({ title: '', body: '#Alpha\n\nBody.' });
  });

  it('returns empty parts for an empty document', () => {
    expect(splitAdrDocument('')).toEqual({ title: '', body: '' });
  });
});

describe('stripAdrFrontmatter', () => {
  it('removes a leading frontmatter block', () => {
    expect(stripAdrFrontmatter('---\nid: abc\n---\n\n# Title\n\nBody.')).toBe('\n# Title\n\nBody.');
  });

  it('handles CRLF frontmatter', () => {
    expect(stripAdrFrontmatter('---\r\nid: abc\r\n---\r\n\r\nBody.')).toBe('\nBody.');
  });

  it('returns text without frontmatter unchanged', () => {
    expect(stripAdrFrontmatter('# Title\n\nBody.')).toBe('# Title\n\nBody.');
  });

  it('returns an unterminated frontmatter document unchanged', () => {
    expect(stripAdrFrontmatter('---\nid: abc\n')).toBe('---\nid: abc\n');
  });
});

describe('templateDocumentBody', () => {
  it('returns the body below the H1 and the frontmatter', () => {
    const template = '---\nid: "<uuid-v4>"\n---\n\n# <concise statement of what was decided>\n\n## Context\n\nText.\n';
    expect(templateDocumentBody(template)).toBe('## Context\n\nText.\n');
  });

  it('returns the document body when the template has no H1', () => {
    expect(templateDocumentBody('---\nid: abc\n---\n\n## Context\n\nText.')).toBe('## Context\n\nText.');
  });
});

describe('joinAdrDocument', () => {
  it('places the H1 above a blank line and the body', () => {
    expect(joinAdrDocument('Alpha Decision', '## Context\n\nBody.')).toBe('# Alpha Decision\n\n## Context\n\nBody.');
  });

  it('writes only the heading when the body is empty', () => {
    expect(joinAdrDocument('Alpha Decision', '')).toBe('# Alpha Decision\n');
  });

  it('round-trips a document through split and join', () => {
    const document = '# Alpha Decision\n\n## Context\n\nBody.';
    const parts = splitAdrDocument(document);
    expect(joinAdrDocument(parts.title, parts.body)).toBe(document);
  });
});
