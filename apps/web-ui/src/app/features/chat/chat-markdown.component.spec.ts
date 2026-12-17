import { normalizeStreamingFences, resolveAdrLinks } from './chat-markdown.component';

describe('resolveAdrLinks', () => {
  const uuid = '1234abcd-1111-4111-8111-111111111111';
  const UUID_UPPER = uuid.toUpperCase();

  it('links a bare reference at the start of a line to the editor route', () => {
    expect(resolveAdrLinks(`adr://${uuid}`)).toBe(`[adr://${uuid}](/adrs/${uuid})`);
  });

  it('links a reference after whitespace and before sentence punctuation', () => {
    expect(resolveAdrLinks(`See adr://${uuid}.`)).toBe(`See [adr://${uuid}](/adrs/${uuid}).`);
  });

  it('rewrites markdown link targets to the editor route, keeping the link text', () => {
    expect(resolveAdrLinks(`[ADR](adr://${uuid})`)).toBe(`[ADR](/adrs/${uuid})`);
  });

  it('links the canonical adr://<uuid>/<slug>.md reference that tools and ADR bodies use', () => {
    expect(resolveAdrLinks(`See adr://${uuid}/ai-as-an-optional-feature.md.`)).toBe(
      `See [adr://${uuid}/ai-as-an-optional-feature.md](/adrs/${uuid}).`,
    );
  });

  it('rewrites canonical markdown link targets, including a link title', () => {
    expect(resolveAdrLinks(`[The decision](adr://${uuid}/some-title.md "tooltip")`)).toBe(`[The decision](/adrs/${uuid})`);
    expect(resolveAdrLinks(`[The decision](adr://${uuid})`)).toBe(`[The decision](/adrs/${uuid})`);
    expect(resolveAdrLinks(`[The decision](adr://${uuid}/some-title.md#context)`)).toBe(`[The decision](/adrs/${uuid})`);
  });

  it('links canonical references inside parentheses and lists', () => {
    expect(resolveAdrLinks(`(adr://${uuid}/a-b.md)`)).toBe(`([adr://${uuid}/a-b.md](/adrs/${uuid}))`);
    expect(resolveAdrLinks(`- adr://${uuid}/a-b.md`)).toBe(`- [adr://${uuid}/a-b.md](/adrs/${uuid})`);
    expect(resolveAdrLinks(`adr://${UUID_UPPER}/a-b.md`)).toBe(`[adr://${UUID_UPPER}/a-b.md](/adrs/${UUID_UPPER})`);
  });

  it('links <adr://…> autolinks', () => {
    expect(resolveAdrLinks(`<adr://${uuid}/some-title.md>`)).toBe(`[adr://${uuid}/some-title.md](/adrs/${uuid})`);
  });

  it('links references wrapped in inline code or emphasis', () => {
    expect(resolveAdrLinks('`' + `adr://${uuid}/a-b.md` + '`')).toBe(`[adr://${uuid}/a-b.md](/adrs/${uuid})`);
    expect(resolveAdrLinks(`**adr://${uuid}/a-b.md**`)).toBe(`**[adr://${uuid}/a-b.md](/adrs/${uuid})**`);
  });

  it('leaves fenced code blocks untouched', () => {
    expect(resolveAdrLinks('```\n' + `adr://${uuid}\n` + '```')).toBe('```\n' + `adr://${uuid}\n` + '```');
  });

  it('rewrites again after a fence closes', () => {
    const markdown = '```\n' + `adr://${uuid}\n` + '```\n' + `adr://${uuid}`;
    expect(resolveAdrLinks(markdown).endsWith(`[adr://${uuid}](/adrs/${uuid})`)).toBe(true);
  });

  it('ignores non-reference text', () => {
    expect(resolveAdrLinks('https://example.com and ordinary words')).toBe('https://example.com and ordinary words');
  });
});

describe('normalizeStreamingFences', () => {
  it('closes an odd fence while streaming', () => {
    expect(normalizeStreamingFences('text\n```js\ncode', true)).toBe('text\n```js\ncode\n```');
  });

  it('leaves balanced fences untouched while streaming', () => {
    expect(normalizeStreamingFences('```js\ncode\n```', true)).toBe('```js\ncode\n```');
  });

  it('does not modify finished content', () => {
    expect(normalizeStreamingFences('```js\ncode', false)).toBe('```js\ncode');
  });
});
