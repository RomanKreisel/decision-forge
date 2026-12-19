import {
  Component,
  ChangeDetectionStrategy,
  DestroyRef,
  effect,
  inject,
  input,
  output,
  viewChild,
  type ElementRef,
} from '@angular/core';
import { DOCUMENT } from '@angular/common';
import { AttachmentResolverService } from '../../core/attachment-resolver.service';
import { parseAdrLinkTarget } from '../../core/adr-reference';
import { renderMarkdown } from '../../shared/markdown/markdown-pipeline';

/**
 * Read-only streaming Markdown renderer for chat messages. Updates are
 * coalesced through requestAnimationFrame so rapid message.delta events do
 * not thrash the DOM; during streaming, unclosed code fences are normalized so
 * the visible text stays stable.
 *
 * ADR references (`adr://<uuid>`) become links to the SPA read route; the
 * parent turn turns clicks into navigation. Styles inherit the bubble colors
 * so light and dark themes both work.
 */
@Component({
  selector: 'df-chat-markdown',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [],
  template: `<div #viewerHost class="chat-markdown-host"></div>`,
  host: { '(click)': 'onHostClick($event)' },
  styles: [
    `
      :host { display: block; min-width: 0; }
      .chat-markdown-host { font: var(--mat-sys-body-medium); color: inherit; overflow-wrap: anywhere; user-select: text; }
      .chat-markdown-host ::ng-deep p { margin: 0 0 var(--df-space-2); }
      .chat-markdown-host ::ng-deep p:last-child { margin-bottom: 0; }
      .chat-markdown-host ::ng-deep pre { margin: var(--df-space-2) 0; padding: var(--df-space-2) var(--df-space-3); border-radius: var(--df-radius-sm); background: color-mix(in srgb, currentColor 8%, transparent); overflow-x: auto; }
      .chat-markdown-host ::ng-deep code { font-family: ui-monospace, monospace; font-size: 0.92em; background: color-mix(in srgb, currentColor 10%, transparent); }
      .chat-markdown-host ::ng-deep pre code { background: transparent; }
      .chat-markdown-host ::ng-deep ul, .chat-markdown-host ::ng-deep ol { margin: var(--df-space-2) 0; padding-left: 1.4em; }
      .chat-markdown-host ::ng-deep h1,
      .chat-markdown-host ::ng-deep h2,
      .chat-markdown-host ::ng-deep h3,
      .chat-markdown-host ::ng-deep h4,
      .chat-markdown-host ::ng-deep h5,
      .chat-markdown-host ::ng-deep h6 { color: inherit; }
      .chat-markdown-host ::ng-deep a { color: inherit; text-decoration: underline; }
      .chat-markdown-host ::ng-deep blockquote { color: inherit; opacity: 0.85; border-left: 3px solid color-mix(in srgb, currentColor 30%, transparent); margin: var(--df-space-2) 0; padding-left: var(--df-space-3); }
      .chat-markdown-host ::ng-deep table { color: inherit; border-collapse: collapse; }
      .chat-markdown-host ::ng-deep th,
      .chat-markdown-host ::ng-deep td { border: 1px solid color-mix(in srgb, currentColor 25%, transparent); padding: 4px 8px; }
      .chat-markdown-host ::ng-deep th { background: color-mix(in srgb, currentColor 12%, transparent); }
      .chat-markdown-host ::ng-deep hr { border: 0; border-top: 1px solid color-mix(in srgb, currentColor 30%, transparent); }
    `,
  ],
})
export class ChatMarkdownComponent {
  /** Markdown source; updated continuously while streaming. */
  readonly markdown = input.required<string>();
  /** True while the turn is still streaming (enables fence normalization). */
  readonly streaming = input(false);
  /** The user activated an `adr://<uuid>` reference inside the content. */
  readonly adrOpen = output<string>();

  private readonly host = viewChild.required<ElementRef<HTMLDivElement>>('viewerHost');
  private readonly destroyRef = inject(DestroyRef);
  private readonly resolver = inject(AttachmentResolverService);
  private readonly attachmentScope = this.resolver.createScope();
  private lastRendered: string | null = null;
  private pendingFrame: number | null = null;
  private pendingMarkdown = '';
  /** Newest markdown held back while the user has an active selection. */
  private deferredMarkdown: string | null = null;

  constructor() {
    effect(() => {
      const markdown = this.markdown();
      const streaming = this.streaming();
      this.queueRender(markdown, streaming);
    });
    const document = inject(DOCUMENT);
    const onSelectionChange = (): void => this.flushDeferred();
    document.addEventListener('selectionchange', onSelectionChange);
    this.destroyRef.onDestroy(() => {
      document.removeEventListener('selectionchange', onSelectionChange);
      if (this.pendingFrame !== null) {
        globalThis.cancelAnimationFrame(this.pendingFrame);
        this.pendingFrame = null;
      }
      this.attachmentScope.release();
    });
  }

  /**
   * Intercepts clicks on rendered ADR links so they open the ADR via the
   * parent instead of a full page reload. Regular external links keep their
   * default behavior.
   */
  protected onHostClick(event: MouseEvent): void {
    const anchor = (event.target as HTMLElement | null)?.closest('a');
    if (!anchor) {
      return;
    }
    const attachmentPath = anchor.getAttribute('data-attachment');
    if (attachmentPath !== null) {
      event.preventDefault();
      void this.resolver.download(attachmentPath);
      return;
    }
    let href = anchor.getAttribute('href') ?? '';
    if (/^[a-z][a-z0-9+.-]*:/i.test(href) || href.startsWith('//')) {
      const url = new URL(href, globalThis.location.origin);
      if (url.origin !== globalThis.location.origin) {
        return;
      }
      href = url.pathname + url.search + url.hash;
    }
    const target = parseAdrLinkTarget(href);
    if (target === null) {
      return;
    }
    event.preventDefault();
    this.adrOpen.emit(target.uuid);
  }

  private queueRender(markdown: string, streaming: boolean): void {
    this.pendingMarkdown = normalizeStreamingFences(resolveAdrLinks(markdown), streaming);
    if (this.pendingFrame !== null || this.pendingMarkdown === this.lastRendered) {
      return;
    }
    this.pendingFrame = globalThis.requestAnimationFrame(() => {
      this.pendingFrame = null;
      void this.render(this.pendingMarkdown);
    });
  }

  /**
   * True while the user is selecting text inside this viewer. Re-rendering
   * replaces the content nodes and would wipe the selection, so streaming
   * updates are deferred until the selection is gone.
   */
  private hasActiveSelection(): boolean {
    const selection = globalThis.getSelection?.();
    if (!selection || selection.isCollapsed || selection.rangeCount === 0) {
      return false;
    }
    const host = this.host().nativeElement;
    return host.contains(selection.anchorNode) || host.contains(selection.focusNode);
  }

  private render(markdown: string): void {    if (markdown === this.lastRendered) {
      return;
    }
    if (this.lastRendered !== null && this.hasActiveSelection()) {
      this.deferredMarkdown = markdown;
      return;
    }
    const host = this.host().nativeElement;
    host.innerHTML = renderMarkdown(markdown);
    void this.attachmentScope.hydrate(host);
    this.lastRendered = markdown;
  }

  /** Applies the newest markdown that arrived while a selection was active. */
  private flushDeferred(): void {
    const markdown = this.deferredMarkdown;
    if (markdown === null || this.hasActiveSelection()) {
      return;
    }
    this.deferredMarkdown = null;
    void this.render(markdown);
  }
}

/**
 * During streaming a code fence may be open; appending a closing fence keeps
 * the rendered output stable until the closing fence arrives in the stream.
 */
export function normalizeStreamingFences(markdown: string, streaming: boolean): string {
  if (!streaming) {
    return markdown;
  }
  const fenceMatches = markdown.match(/^([ \t]*)(`{3,}|~{3,})/gm);
  const openFences = (fenceMatches ?? []).length;
  // eslint-disable-next-line @typescript-eslint/no-magic-numbers -- fences come in pairs; an odd count means one is open
  if (openFences % 2 === 1) {
    return markdown + '\n```';
  }
  return markdown;
}

/**
 * UUID shape shared by the reference patterns below (the canonical reference
 * is `adr://<uuid>/<kebab-slug>.md`; bare `adr://<uuid>` is also accepted).
 */
const ADR_UUID_SRC = '[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}';
const ADR_REF_SRC = `adr://(${ADR_UUID_SRC})(?:/[a-z0-9]+(?:-[a-z0-9]+)*\\.md)?`;

/**
 * Maps `adr://<uuid>` and canonical `adr://<uuid>/<slug>.md` references to
 * clickable read links for chat rendering. The static pipeline sanitizes and
 * rewrites links, so this only turns bare references into Markdown links.
 * Fenced code blocks are skipped so example references are not linked.
 */
export function resolveAdrLinks(markdown: string): string {
  let inFence = false;
  return markdown
    .split('\n')
    .map(line => {
      if (/^\s*(`{3,}|~{3,})/.test(line)) {
        inFence = !inFence;
        return line;
      }
      if (inFence) {
        return line;
      }
      return line
        .replace(
          new RegExp(`<(${ADR_REF_SRC})>`, 'gi'),
          (_match, text: string, uuid: string) => `[${text}](/adrs/${uuid})`,
        )
        .replace(
          new RegExp(`\`\\s*(${ADR_REF_SRC})\\s*\``, 'gi'),
          (_match, text: string, uuid: string) => `[${text}](/adrs/${uuid})`,
        )
        .replace(
          new RegExp(`\\]\\(\\s*${ADR_REF_SRC}(?:#[^\\s)]*)?(?:\\s+"[^"]*")?\\s*\\)`, 'gi'),
          (_match, uuid: string) => `](/adrs/${uuid})`,
        )
        .replace(
          new RegExp(`(^|[\\s(*])(${ADR_REF_SRC})(?=$|[\\s.,;:!?)\\]*])`, 'gi'),
          (_match, prefix: string, text: string, uuid: string) => `${prefix}[${text}](/adrs/${uuid})`,
        );
    })
    .join('\n');
}
