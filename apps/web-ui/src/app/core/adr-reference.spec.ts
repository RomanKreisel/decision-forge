import { describe, expect, it } from 'vitest';
import { adrReference, isAdrShapedHref, parseAdrLinkTarget, parseAdrReference } from './adr-reference';

const UUID = '115e5844-3282-4851-b646-b0697c0786c2';

describe('parseAdrLinkTarget', () => {
  it.each([
    [`adr://${UUID}/canonical-title.md`, { uuid: UUID, slug: 'canonical-title' }],
    [`adr://${UUID.toUpperCase()}/canonical-title.md`, { uuid: UUID.toUpperCase(), slug: 'canonical-title' }],
    [`disk-slug_${UUID}.md`, { uuid: UUID, slug: 'disk-slug' }],
    [`./disk-slug_${UUID}.md`, { uuid: UUID, slug: 'disk-slug' }],
    [`${UUID}.md`, { uuid: UUID, slug: '' }],
    [`adr://${UUID}`, { uuid: UUID, slug: '' }],
    [`adr://${UUID.toUpperCase()}`, { uuid: UUID.toUpperCase(), slug: '' }],
    [`disk-slug_${UUID}.md?plain=1`, { uuid: UUID, slug: 'disk-slug' }],
    [`disk-slug_${UUID}.md#section`, { uuid: UUID, slug: 'disk-slug' }],
    [`disk-slug_${UUID}.md `, { uuid: UUID, slug: 'disk-slug' }],
    [`adr%3A%2F%2F${UUID}%2Fencoded.md`, { uuid: UUID, slug: 'encoded' }],
  ])('parses %j', (href, expected) => {
    expect(parseAdrLinkTarget(href)).toEqual(expected);
  });

  it.each([
    'https://example.com/foo.md',
    'http://example.com/foo.md',
    '//example.com/foo.md',
    'mailto:mail@example.com',
    '#heading',
    'notes.md',
    'image.png',
    'adr://not-a-uuid/slug.md',
    `attachments/${UUID}/notes.md`,
    `attachments/${UUID}/notes.md?plain=1`,
    `adr://attachment/${UUID}/notes.md`,
    '',
  ])('rejects %j', (href) => {
    expect(parseAdrLinkTarget(href)).toBeNull();
  });

  it('rejects an adr:// reference without a .md destination', () => {
    expect(parseAdrLinkTarget(`adr://${UUID}/`)).toBeNull();
  });

  it('rejects a bare adr:// value that is not a UUID', () => {
    expect(parseAdrLinkTarget('adr://not-a-uuid')).toBeNull();
    expect(parseAdrLinkTarget(`adr://${UUID}extra`)).toBeNull();
  });
});

describe('isAdrShapedHref', () => {
  it('accepts ADR-shaped links', () => {
    expect(isAdrShapedHref(`adr://${UUID}/slug.md`)).toBe(true);
    expect(isAdrShapedHref(`slug_${UUID}.md`)).toBe(true);
  });

  it('accepts a relative .md link so it can be blocked instead of reloading', () => {
    expect(isAdrShapedHref('missing.md')).toBe(true);
  });

  it('rejects external, anchor, and non-Markdown links', () => {
    expect(isAdrShapedHref('https://example.com/a.md')).toBe(false);
    expect(isAdrShapedHref('#heading')).toBe(false);
    expect(isAdrShapedHref('image.png')).toBe(false);
  });

  it('rejects attachment links even when the filename ends in .md', () => {
    expect(isAdrShapedHref(`attachments/${UUID}/notes.md`)).toBe(false);
    expect(isAdrShapedHref(`adr://attachment/${UUID}/notes.md`)).toBe(false);
  });
});

describe('adrReference', () => {
  it('builds the canonical adr:// reference', () => {
    expect(adrReference(UUID, 'Use Angular Material')).toBe(`adr://${UUID}/use-angular-material.md`);
  });

  it('falls back to adr.md for a title without alphanumerics', () => {
    expect(adrReference(UUID, '!!!')).toBe(`adr://${UUID}/adr.md`);
  });
});

describe('SPA edit-path links', () => {
  it('parses /adrs/<uuid>_<slug>', () => {
    expect(parseAdrLinkTarget(`/adrs/${UUID}_current-title`)).toEqual({ uuid: UUID, slug: 'current-title' });
  });

  it('parses /adrs/<uuid> without a slug', () => {
    expect(parseAdrLinkTarget(`/adrs/${UUID}`)).toEqual({ uuid: UUID, slug: '' });
  });

  it('treats the SPA edit path as ADR-shaped', () => {
    expect(isAdrShapedHref(`/adrs/${UUID}_current-title`)).toBe(true);
  });
});

describe('parseAdrReference', () => {
  it('parses a canonical adr:// reference', () => {
    expect(parseAdrReference(`adr://${UUID}/some-slug.md`)).toEqual({ uuid: UUID, slug: 'some-slug' });
  });

  it('rejects relative filenames and other values', () => {
    expect(parseAdrReference(`some-slug_${UUID}.md`)).toBeNull();
    expect(parseAdrReference('')).toBeNull();
  });
});
