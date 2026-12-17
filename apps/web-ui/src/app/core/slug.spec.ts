import { describe, expect, it } from 'vitest';
import { slugify } from './slug';

describe('slugify', () => {
  it.each([
    ['Test ADR', 'test-adr'],
    ['Use Angular Material as UI Library', 'use-angular-material-as-ui-library'],
    ['Foo  Bar!!!  Baz', 'foo-bar-baz'],
    ['  Leading & trailing  ', 'leading-trailing'],
    ['UPPER lower 123', 'upper-lower-123'],
    ['camelCase', 'camelcase'],
    ['C# vs C++', 'c-vs-c'],
    ['---', ''],
    ['', ''],
    ['ADR 2026: Spring Boot vs. Quarkus', 'adr-2026-spring-boot-vs-quarkus'],
    ['Über die Migration', 'ber-die-migration'],
    ['日本語のタイトル', ''],
    ['François & Zürich', 'fran-ois-z-rich'],
    ['Emoji 🎉 title', 'emoji-title'],
  ])('slugify(%j) === %j', (title, expected) => {
    expect(slugify(title)).toBe(expected);
  });
});
