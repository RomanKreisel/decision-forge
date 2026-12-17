import { describe, expect, it } from 'vitest';
import { renderAnswerMarkdown, renderMarkdown, stripFrontMatter } from './markdown-pipeline';

const UUID = '1234abcd-1111-4111-8111-111111111111';

describe('renderMarkdown', () => {
  it('renders GFM tables and task lists', () => {
    const html = renderMarkdown('| A | B |\n|---|---|\n| 1 | 2 |\n\n- [x] done');
    expect(html).toContain('<table>');
    expect(html).toContain('done');
  });

  it('renders fenced code blocks', () => {
    expect(renderMarkdown('```js\nconst a = 1;\n```')).toContain('<code class="language-js">');
  });

  it('rewrites adr:// links to the read route', () => {
    const html = renderMarkdown(`[The decision](adr://${UUID}/some-title.md)`);
    expect(html).toContain(`href="/adrs/${UUID}_some-title"`);
  });

  it('marks relative attachment images for later resolution', () => {
    const path = `attachments/${UUID}/diagram.png`;
    const html = renderMarkdown(`![diagram](${path})`);
    expect(html).toContain(`data-attachment="${path}"`);
    expect(html).toContain(`src="${path}"`);
  });

  it('normalizes canonical attachment links for later resolution', () => {
    const path = `attachments/${UUID}/notes.txt`;
    const html = renderMarkdown(`[notes](adr://attachment/${UUID}/notes.txt)`);
    expect(html).toContain(`data-attachment="${path}"`);
    expect(html).toContain(`href="${path}"`);
  });

  it('drops HTML comments from rendered output', () => {
    const html = renderMarkdown('<!-- Preserve this guidance -->\n\nBody.');
    expect(html).not.toContain('Preserve this guidance');
    expect(html).toContain('Body.');
  });

  it('removes scripts and event handlers', () => {
    const html = renderMarkdown('<script>alert(1)</script>\n\n<img src="x" onerror="alert(1)">');
    expect(html).not.toContain('<script');
    expect(html).not.toContain('onerror=');
  });

  it('gives h2/h3 headings stable, unique ids for the table of contents', () => {
    const html = renderMarkdown('## Context\n\n### Deep Dive\n\n## Context\n\n#### Not in the TOC');
    expect(html).toContain('<h2 id="context">');
    expect(html).toContain('<h3 id="deep-dive">');
    expect(html).toContain('<h2 id="context-2">');
    expect(html).toContain('<h4>Not in the TOC</h4>');
  });

  it('keeps author-supplied heading ids and avoids collisions', () => {
    const html = renderMarkdown('<h2 id="custom">Mine</h2>\n\n## Custom');
    expect(html).toContain('<h2 id="custom">Mine</h2>');
    expect(html).toContain('<h2 id="custom-2">Custom</h2>');
  });

  it('slugifies non-ASCII headings without empty ids', () => {
    const html = renderMarkdown('## Gründe für die Entscheidung');
    expect(html).toContain('<h2 id="grunde-fur-die-entscheidung">');
  });
});

describe('stripFrontMatter', () => {
  it('removes a leading YAML block only', () => {
    expect(stripFrontMatter('---\nid: test\n---\n\n# Title')).toBe('\n# Title');
    expect(stripFrontMatter('# Title\n\n---\n\nBody')).toBe('# Title\n\n---\n\nBody');
  });
});

describe('renderAnswerMarkdown', () => {
  it('turns a heading into plain text', () => {
    const html = renderAnswerMarkdown('# A heading');
    expect(html).not.toContain('<h1');
    expect(html).toContain('<p>A heading</p>');
  });

  it('removes scripts, images, and javascript links', () => {
    const html = renderAnswerMarkdown('<script>alert(1)</script>\n\n<img src="x" onerror="alert(1)">\n\n[danger](javascript:alert(1))');
    expect(html).not.toContain('<script');
    expect(html).not.toContain('<img');
    expect(html).not.toContain('onerror');
    expect(html).not.toContain('javascript:');
    expect(html).toContain('danger');
  });

  it('keeps tables, fenced code, lists, and emphasis', () => {
    const html = renderAnswerMarkdown('| A | B |\n|---|---|\n| 1 | 2 |\n\n```js\nconst a = 1;\n```\n\n- one\n- two\n\n**bold** and *italic* and ~~gone~~');
    expect(html).toContain('<table>');
    expect(html).toContain('<code class="language-js">');
    expect(html).toContain('<ul>');
    expect(html).toContain('<strong>bold</strong>');
    expect(html).toContain('<em>italic</em>');
    expect(html).toContain('<del>gone</del>');
  });

  it('adds rel=noopener noreferrer to external links but keeps the target', () => {
    const html = renderAnswerMarkdown('[docs](https://example.com/a)');
    expect(html).toContain('href="https://example.com/a"');
    expect(html).toContain('rel="noopener noreferrer"');
  });

  it('keeps in-app links and rewrites adr:// references', () => {
    const html = renderAnswerMarkdown(`[changes](/changes) and [the decision](adr://${UUID}/some-title.md)`);
    expect(html).toContain('href="/changes"');
    expect(html).toContain(`href="/adrs/${UUID}_some-title"`);
    expect(html).toContain('rel="noopener noreferrer"');
  });

  it('removes controls that are not in the allowlist', () => {
    const html = renderAnswerMarkdown('<iframe src="https://example.com"></iframe><svg><text>x</text></svg><input value="x">');
    expect(html).not.toContain('<iframe');
    expect(html).not.toContain('<svg');
    expect(html).not.toContain('<input');
    expect(html).not.toContain('example.com');
  });
});
