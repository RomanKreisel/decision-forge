import { describe, expect, it } from 'vitest';
import {
  adrEditPath,
  adrEditPathFromSlug,
  adrIdSlug,
  adrReadPath,
  adrReadPathFromSlug,
  CREATE_ADR_PATH,
  parseAdrId,
} from './adr-route';

const UUID = '115e5844-3282-4851-b646-b0697c0786c2';

describe('parseAdrId', () => {
  it.each([
    [`${UUID}_some-slug`, UUID],
    [UUID, UUID],
    [`${UUID}_`, UUID],
    ['', ''],
    ['no-slug-here', 'no-slug-here'],
  ])('parseAdrId(%j) === %j', (input, expected) => {
    expect(parseAdrId(input)).toBe(expected);
  });
});

describe('adrIdSlug', () => {
  it('appends the kebab title slug', () => {
    expect(adrIdSlug(UUID, 'Use Angular Material')).toBe(`${UUID}_use-angular-material`);
  });

  it('returns the bare UUID for an empty title', () => {
    expect(adrIdSlug(UUID, '')).toBe(UUID);
    expect(adrIdSlug(UUID, '!!!')).toBe(UUID);
  });
});

describe('adrReadPath', () => {
  it('builds the canonical read path', () => {
    expect(adrReadPath(UUID, 'Use Angular Material')).toBe(`/adrs/${UUID}_use-angular-material`);
  });
});

describe('adrReadPathFromSlug', () => {
  it('preserves the given slug verbatim', () => {
    expect(adrReadPathFromSlug(UUID, 'stale-slug')).toBe(`/adrs/${UUID}_stale-slug`);
  });

  it('strips a trailing .md', () => {
    expect(adrReadPathFromSlug(UUID, 'stale-slug.md')).toBe(`/adrs/${UUID}_stale-slug`);
  });

  it('returns the bare UUID path for an empty slug', () => {
    expect(adrReadPathFromSlug(UUID, '')).toBe(`/adrs/${UUID}`);
  });
});

describe('adrEditPath', () => {
  it('appends /edit to the canonical read path', () => {
    expect(adrEditPath(UUID, 'Use Angular Material')).toBe(`/adrs/${UUID}_use-angular-material/edit`);
  });

  it('supports a stale slug and a bare UUID', () => {
    expect(adrEditPathFromSlug(UUID, 'stale-slug')).toBe(`/adrs/${UUID}_stale-slug/edit`);
    expect(adrEditPathFromSlug(UUID, '')).toBe(`/adrs/${UUID}/edit`);
  });
});

describe('route constants', () => {
  it('points create at the canonical new-ADR route', () => {
    expect(CREATE_ADR_PATH).toBe('/adrs/new');
  });
});
