import { describe, expect, it } from 'vitest';
import { parseNotices } from './notices';

const sample = `DecisionForge third-party notices
=================================

DecisionForge is distributed under the MIT license.

## DecisionForge

### DecisionForge
License: MIT
Source: https://example.test/repo

MIT license text.

## Go packages

### example.com/first
License: BSD-3-Clause
Source: https://example.test/first

BSD license text.

### example.com/second
License: MIT

Declared license text.

### Apache License ###

All remaining files are under the Apache license.

## Web UI packages

### @scope/pkg 1.2.3
License: MIT
Source: https://example.test/npm

NPM license text.
`;

describe('parseNotices', () => {
  it('splits the notices document into groups and components', () => {
    const groups = parseNotices(sample);
    expect(groups.map((group) => group.name)).toEqual(['DecisionForge', 'Go packages', 'Web UI packages']);
    expect(groups[0]?.components).toEqual([
      {
        name: 'DecisionForge',
        license: 'MIT',
        source: 'https://example.test/repo',
        text: 'MIT license text.',
      },
    ]);
    expect(groups[1]?.components.map((component) => component.name)).toEqual([
      'example.com/first',
      'example.com/second',
    ]);
    expect(groups[2]?.components).toEqual([
      {
        name: '@scope/pkg 1.2.3',
        license: 'MIT',
        source: 'https://example.test/npm',
        text: 'NPM license text.',
      },
    ]);
  });

  it('keeps an unversioned, source-less component working', () => {
    const second = parseNotices(sample)[1]?.components[1];
    expect(second).toEqual({
      name: 'example.com/second',
      license: 'MIT',
      source: '',
      text: 'Declared license text.\n\n### Apache License ###\n\nAll remaining files are under the Apache license.',
    });
  });

  it('returns no groups for empty or preamble-only text', () => {
    expect(parseNotices('')).toEqual([]);
    expect(parseNotices('Just a notice\n## Title\nno components here')).toEqual([]);
  });
});
