import DOMPurify from 'dompurify';
import type { Element, Root } from 'hast';
import rehypeStringify from 'rehype-stringify';
import remarkGfm from 'remark-gfm';
import remarkParse from 'remark-parse';
import remarkRehype from 'remark-rehype';
import { unified } from 'unified';
import { visit } from 'unist-util-visit';
import { adrDisplayHref } from './adr-link-click';

export interface MarkdownRenderOptions {
  /** Hide a leading YAML frontmatter block (template previews). */
  stripFrontMatter?: boolean;
}

/** One heading the read view offers in its table of contents. */
export interface MarkdownHeading {
  id: string;
  level: number;
  text: string;
}

/** Levels that make up the table of contents (h2 sections and h3 subsections). */
const TOC_LEVELS = 'h2, h3';

/** Stable, readable heading id: ASCII slug with numeric suffixes for repeats. */
export function headingSlug(text: string): string {
  const slug = text
    .normalize('NFKD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
  return slug === '' ? 'section' : slug;
}

/**
 * Gives h2/h3 headings stable ids so the read view can build a table of
 * contents and in-body fragment links keep working. Author-supplied ids win,
 * and generated ids never collide with each other or with any other id.
 */
function assignHeadingIds(root: ParentNode): void {
  const used = new Set<string>();
  for (const element of root.querySelectorAll<HTMLElement>('[id]')) {
    if (element.id !== '') {
      used.add(element.id);
    }
  }
  for (const heading of root.querySelectorAll<HTMLElement>(TOC_LEVELS)) {
    if (heading.id !== '') {
      continue;
    }
    const base = headingSlug(heading.textContent ?? '');
    let id = base;
    for (let suffix = 2; used.has(id); suffix += 1) {
      id = `${base}-${suffix}`;
    }
    used.add(id);
    heading.id = id;
  }
}

function addHeadingIds(html: string): string {
  if (typeof document === 'undefined') {
    return html;
  }
  const template = document.createElement('template');
  template.innerHTML = html;
  assignHeadingIds(template.content);
  return template.innerHTML;
}

/** Removes a leading YAML frontmatter block from a document. */
export function stripFrontMatter(markdown: string): string {
  return markdown.replace(/^---\r?\n[\s\S]*?\r?\n---[ \t]*(?:\r?\n|$)/, '');
}

const ATTACHMENT_CANONICAL_RE = /^adr:\/\/attachment\/([0-9a-fA-F-]{36})\/([^/\\]+)$/;
const ATTACHMENT_RELATIVE_RE = /^attachments\/([0-9a-fA-F-]{36})\/([^/\\]+)$/;

/** Normalizes a canonical or relative attachment destination to the relative
 * on-disk form, or null when the destination is not an attachment. */
export function normalizeAttachmentPath(destination: string): string | null {
  const trimmed = destination.trim().replace(/[?#].*$/, '');
  const canonical = ATTACHMENT_CANONICAL_RE.exec(trimmed);
  if (canonical !== null) {
    return `attachments/${canonical[1]}/${canonical[2]}`;
  }
  return ATTACHMENT_RELATIVE_RE.test(trimmed) ? trimmed : null;
}

/** Rewrites links to the SPA read route and marks relative attachment images
 * and links so the host can resolve them to object URLs or downloads. The
 * stored Markdown is never changed; this only shapes the rendered HTML.
 */
function rehypeAdrLinks() {
  return (tree: Root): void => {
    visit(tree, 'element', (node: Element) => {
      const properties = node.properties as
        | {
            href?: unknown;
            src?: unknown;
            title?: unknown;
            rel?: unknown;
            'data-adr-link'?: unknown;
            'data-attachment'?: unknown;
          }
        | undefined;
      if (properties === undefined) {
        return;
      }
      if (node.tagName === 'a') {
        const href = properties.href;
        if (typeof href === 'string') {
          const attachment = normalizeAttachmentPath(href);
          if (attachment !== null) {
            properties.href = attachment;
            properties['data-attachment'] = attachment;
            return;
          }
          const display = adrDisplayHref(href);
          properties.href = display;
          if (display.startsWith('/adrs/')) {
            properties['data-adr-link'] = '';
            properties.title ??= display;
          }
        }
      }
      if (node.tagName === 'img') {
        const src = properties.src;
        if (typeof src === 'string') {
          const attachment = normalizeAttachmentPath(src);
          if (attachment !== null) {
            properties.src = attachment;
            properties['data-attachment'] = attachment;
          }
        }
      }
    });
  };
}

/** Elements the restricted answer renderer never emits (images, embeds, forms). */
const ANSWER_FORBIDDEN_ELEMENTS = new Set([
  'img', 'svg', 'iframe', 'object', 'embed', 'video', 'audio', 'form', 'input', 'button', 'script', 'style',
]);

/**
 * Shapes the answer HTML before sanitizing: headings degrade to paragraphs
 * (their text survives), embedded/visual elements are dropped, and links keep
 * only `http(s)` and in-app `/` targets with a safe `rel`.
 */
function rehypeAnswerRestrictions() {
  return (tree: Root): void => {
    visit(tree, 'element', (node: Element, index, parent) => {
      if (typeof index !== 'number' || parent === undefined) {
        return undefined;
      }
      if (ANSWER_FORBIDDEN_ELEMENTS.has(node.tagName)) {
        const children = parent.children;
        children.splice(index, 1);
        return index;
      }
      if (/^h[1-6]$/.test(node.tagName)) {
        node.tagName = 'p';
        return undefined;
      }
      if (node.tagName === 'a') {
        const properties = node.properties as { href?: unknown; rel?: unknown };
        const href = properties.href;
        if (typeof href === 'string' && !isSafeAnswerHref(href)) {
          delete properties.href;
        }
        properties.rel = 'noopener noreferrer';
      }
      return undefined;
    });
  };
}

/** `http(s)` absolute URLs and in-app absolute paths only. */
function isSafeAnswerHref(href: string): boolean {
  const lower = href.trim().toLowerCase();
  if (lower.startsWith('/') && !lower.startsWith('//')) {
    return true;
  }
  return lower.startsWith('https://') || lower.startsWith('http://');
}

const processor = unified()
  .use(remarkParse)
  .use(remarkGfm)
  .use(remarkRehype, { allowDangerousHtml: true })
  .use(rehypeAdrLinks)
  .use(rehypeStringify, { allowDangerousHtml: true });

/** Second pipeline for untrusted search answers: raw HTML is never parsed. */
const answerProcessor = unified()
  .use(remarkParse)
  .use(remarkGfm)
  .use(remarkRehype, { allowDangerousHtml: false })
  .use(rehypeAdrLinks)
  .use(rehypeAnswerRestrictions)
  .use(rehypeStringify);

/** The complete tag allowlist for the restricted search-answer renderer. */
const ANSWER_ALLOWED_TAGS = [
  'p', 'br', 'strong', 'em', 'del', 'code', 'pre', 'ul', 'ol', 'li', 'blockquote',
  'table', 'thead', 'tbody', 'tr', 'th', 'td', 'a',
];
const ANSWER_ALLOWED_ATTR = ['href', 'rel', 'title', 'class'];

/**
 * Renders Markdown to sanitized HTML for the search answer card. This is a
 * deliberately smaller surface than an ADR body: headings lose their heading
 * semantics, images and embedded content are removed, and only `http(s)` or
 * in-app links survive.
 */
export function renderAnswerMarkdown(markdown: string): string {
  const html = answerProcessor.processSync(markdown).toString();
  return DOMPurify.sanitize(html, {
    ALLOWED_TAGS: ANSWER_ALLOWED_TAGS,
    ALLOWED_ATTR: ANSWER_ALLOWED_ATTR,
    ALLOW_DATA_ATTR: false,
    FORBID_TAGS: ['img', 'svg', 'iframe', 'object', 'embed', 'form', 'input', 'button', 'script', 'style'],
    FORBID_ATTR: ['srcdoc', 'style'],
  });
}

/**
 * Renders Markdown to sanitized HTML for the read view, editor preview, and
 * chat. The same remark/rehype pipeline feeds the editor's Markdown handling,
 * so read and edit agree about tables, task lists, code fences, HTML, and
 * `adr://` links.
 */
export function renderMarkdown(markdown: string, options: MarkdownRenderOptions = {}): string {
  const source = options.stripFrontMatter === true ? stripFrontMatter(markdown) : markdown;
  const html = processor.processSync(source).toString();
  const sanitized = DOMPurify.sanitize(html, {
    ADD_ATTR: ['data-attachment', 'data-adr-link'],
    FORBID_TAGS: ['iframe', 'object', 'embed', 'form', 'input', 'button'],
    FORBID_ATTR: ['srcdoc'],
  });
  return addHeadingIds(sanitized);
}
