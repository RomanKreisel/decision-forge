import {
  Component,
  ChangeDetectionStrategy,
  DestroyRef,
  ElementRef,
  computed,
  effect,
  forwardRef,
  inject,
  input,
  signal,
  viewChild,
  type AfterViewInit,
  type OnDestroy,
} from '@angular/core';
import { NG_VALUE_ACCESSOR, type ControlValueAccessor } from '@angular/forms';
import { MatDialog } from '@angular/material/dialog';
import { MatSnackBar } from '@angular/material/snack-bar';
import { Router } from '@angular/router';
import { translateSignal, TranslocoPipe } from '@jsverse/transloco';
import { firstValueFrom } from 'rxjs';
import type { EditorView } from '@codemirror/view';
import type { Crepe } from '@milkdown/crepe';
import type { EditorView as ProseEditorView } from '@milkdown/kit/prose/view';
import { LogService } from '../../core/log.service';
import { UiPreferencesService } from '../../core/ui-preferences.service';
import { AttachmentResolverService } from '../../core/attachment-resolver.service';
import { AttachmentService } from '../../core/attachment.service';
import { adrReadPathFromSlug } from '../../core/adr-route';
import type { AdrLinkOption } from '../../features/adrs/adr-link-option.model';
import { AdrLinkPickerComponent } from '../../features/adrs/adr-link-picker/adr-link-picker.component';
import { createAdrLinkClickHandler } from './adr-link-click';
import { renderMarkdown, type MarkdownHeading } from './markdown-pipeline';
import { renderMermaidIn, renderMermaidPreview, type MermaidRenderOptions, type MermaidTheme } from './mermaid';

export type EditorSurface = 'markdown' | 'wysiwyg';

/** One top-level table-of-contents entry with its nested subsections. */
interface TocGroup extends MarkdownHeading {
  children: MarkdownHeading[];
}

const TOC_SECTION_LEVEL = 2;

/** Pixels of tolerance when picking the heading at the top of the preview. */
const SCROLL_ALIGN_THRESHOLD = 4;

function previewHeadings(root: HTMLElement): HTMLElement[] {
  return Array.from(root.querySelectorAll<HTMLElement>('h1,h2,h3,h4,h5,h6'));
}

function nearestHeadingIndex(lines: number[], line: number): number {
  let best = 0;
  let bestDistance = Number.POSITIVE_INFINITY;
  for (let i = 0; i < lines.length; i++) {
    const distance = Math.abs((lines[i] ?? 0) - line);
    if (distance < bestDistance) {
      best = i;
      bestDistance = distance;
    }
  }
  return best;
}

/** Debounce for the source preview while typing (3 s). */
const PREVIEW_DEBOUNCE_MS = 3000;

/**
 * Markdown editing and rendering seam.
 *
 * Editing has two surfaces over the same Markdown string: Crepe (WYSIWYG) and
 * CodeMirror 6 (source with a side-by-side preview). Reading uses a static
 * remark/rehype pipeline, so the read view and chat do not load an editor.
 * `adr://` links remain canonical in the stored Markdown and are routed to the
 * read view on click.
 */
@Component({
  selector: 'df-markdown',
  standalone: true,
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [TranslocoPipe],
  providers: [
    {
      provide: NG_VALUE_ACCESSOR,
      useExisting: forwardRef(() => MarkdownComponent),
      multi: true,
    },
  ],
  template: `
    @if (mode() === 'viewer' && toc().length > 0) {
      <details class="df-toc" data-testid="adr-toc" [open]="!prefs.adrTocCollapsed()" (toggle)="onTocToggle($event)">
        <summary>{{ 'adr.markdown.tableOfContents' | transloco }}</summary>
        <nav [attr.aria-label]="'adr.markdown.tableOfContents' | transloco">
          <ul>
            @for (group of tocGroups(); track group.id) {
              <li>
                <a data-toc [href]="tocHref(group.id)" (click)="navigateToHeading($event, group.id)">{{ group.text }}</a>
                @if (group.children.length > 0) {
                  <ul class="df-toc-children">
                    @for (child of group.children; track child.id) {
                      <li>
                        <a data-toc [href]="tocHref(child.id)" (click)="navigateToHeading($event, child.id)">{{ child.text }}</a>
                      </li>
                    }
                  </ul>
                }
              </li>
            }
          </ul>
        </nav>
      </details>
    }
    <div
      #viewerHost
      class="df-md-viewer"
      data-testid="markdown-viewer"
      tabindex="0"
      [class.is-hidden]="mode() !== 'viewer'"
      (click)="onViewerClick($event)"
      (keydown.enter)="onViewerKeydown($event)"
    ></div>
    <div
      #wysiwygHost
      class="df-md-wysiwyg"
      data-testid="editor-wysiwyg"
      [attr.data-editor-ready]="initializedSurface() === 'wysiwyg' ? 'true' : null"
      [class.is-hidden]="mode() !== 'editor' || surface() !== 'wysiwyg'"
    ></div>
    <div
      class="df-md-source-shell"
      [class.is-hidden]="mode() !== 'editor' || surface() !== 'markdown'"
    >
      @if (!wide()) {
        <div class="df-md-tabs" role="tablist" [attr.aria-label]="'adr.form.markdownTabs' | transloco">
          <button
            type="button"
            role="tab"
            data-testid="editor-tab-write"
            [class.active]="prefs.editorTab() === 'write'"
            [attr.aria-selected]="prefs.editorTab() === 'write'"
            (click)="setTab('write')"
          >
            {{ 'adr.form.tabWrite' | transloco }}
          </button>
          <button
            type="button"
            role="tab"
            data-testid="editor-tab-preview"
            [class.active]="prefs.editorTab() === 'preview'"
            [attr.aria-selected]="prefs.editorTab() === 'preview'"
            (click)="setTab('preview')"
          >
            {{ 'adr.form.tabPreview' | transloco }}
          </button>
        </div>
      }
      <div class="df-md-source-layout" [class.narrow]="!wide()">
        <div
          #sourceHost
          class="df-md-source"
          data-testid="editor-markdown"
          [attr.data-editor-ready]="initializedSurface() === 'markdown' ? 'true' : null"
          [class.is-hidden]="!wide() && prefs.editorTab() === 'preview'"
        ></div>
        <div
          #previewHost
          class="df-md-preview"
          data-testid="editor-preview"
          tabindex="0"
          [class.is-hidden]="!wide() && prefs.editorTab() === 'write'"
          (click)="onViewerClick($event)"
          (keydown.enter)="onViewerKeydown($event)"
          (scroll)="onPreviewScroll()"
        ></div>
      </div>
    </div>
    @if (error()) {
      <div class="markdown-error" role="alert">{{ 'adr.form.markdownLoadFailed' | transloco }}</div>
    }
  `,
  styles: [
    `
      :host { display: block; width: 100%; height: 100%; min-height: 0; }
      .is-hidden { display: none !important; }
      .df-toc {
        margin: 0 0 var(--df-space-4);
        padding: var(--df-space-3) var(--df-space-4);
        border: 1px solid var(--mat-sys-outline-variant);
        border-radius: var(--df-radius-sm);
        background: var(--mat-sys-surface-container-low);
      }
      .df-toc summary { cursor: pointer; font: var(--mat-sys-label-large); color: var(--mat-sys-on-surface-variant); }
      .df-toc summary:hover { color: var(--mat-sys-on-surface); }
      .df-toc nav { margin-top: var(--df-space-2); }
      .df-toc ul { margin: 0; padding-left: var(--df-space-4); }
      .df-toc li { margin: 2px 0; }
      .df-toc-children { margin-top: 2px; }
      .df-toc a { color: var(--mat-sys-primary); text-decoration: none; }
      .df-toc a:hover { text-decoration: underline; }
      .df-md-viewer { height: 100%; overflow: auto; }
      .df-md-wysiwyg { height: 100%; overflow: auto; }
      .df-md-wysiwyg .milkdown { height: 100%; }
      .df-md-source-shell { display: flex; flex-direction: column; height: 100%; min-height: 0; gap: var(--df-space-2); }
      .df-md-tabs { display: flex; gap: 1px; border-bottom: 1px solid var(--mat-sys-outline-variant); }
      .df-md-tabs button {
        border: 0;
        background: transparent;
        color: var(--mat-sys-on-surface-variant);
        font: var(--mat-sys-label-large);
        padding: 6px 12px;
        cursor: pointer;
      }
      .df-md-tabs button.active { color: var(--mat-sys-on-surface); border-bottom: 2px solid var(--mat-sys-primary); }
      .df-md-source-layout { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: var(--df-space-3); flex: 1 1 auto; min-height: 0; }
      .df-md-source-layout.narrow { grid-template-columns: minmax(0, 1fr); }
      .df-md-source, .df-md-preview {
        min-height: 0;
        overflow: auto;
        border: 1px solid var(--mat-sys-outline-variant);
        border-radius: var(--df-radius-sm);
        background: var(--mat-sys-surface);
      }
      .df-md-source .cm-editor { height: 100%; }
      .df-md-preview { padding: var(--df-space-4); }
      .markdown-error { color: var(--mat-sys-error); font-size: 12px; margin-top: 8px; }
    `,
  ],
})
export class MarkdownComponent implements ControlValueAccessor, AfterViewInit, OnDestroy {
  readonly mode = input<'editor' | 'viewer'>('editor');
  readonly markdown = input<string>('');
  readonly height = input<string>('100%');
  readonly adrLinks = input<AdrLinkOption[]>([]);
  /** The ADR UUID that owns uploads from this editor, when editing an ADR. */
  readonly adrId = input<string>('');
  /**
   * Writing surface inside the Markdown editor. Both surfaces edit the same
   * Markdown document; this is a per-user view preference, not a document
   * property.
   */
  readonly surface = input<EditorSurface>('wysiwyg');
  /**
   * Treat a leading YAML frontmatter block as metadata instead of Markdown.
   * The source pane still shows it; the preview hides it.
   */
  readonly frontMatter = input(false);

  readonly error = signal(false);
  readonly wide = signal(true);
  /** Headings of the rendered viewer document, in document order. */
  readonly toc = signal<readonly MarkdownHeading[]>([]);
  /** The table of contents as H2 sections with nested H3 subsections. */
  readonly tocGroups = computed<readonly TocGroup[]>(() => {
    const groups: TocGroup[] = [];
    for (const heading of this.toc()) {
      const last = groups[groups.length - 1];
      if (heading.level > TOC_SECTION_LEVEL && last?.level === TOC_SECTION_LEVEL) {
        last.children.push(heading);
      } else {
        groups.push({ ...heading, children: [] });
      }
    }
    return groups;
  });

  readonly prefs = inject(UiPreferencesService);
  private readonly log = inject(LogService).getInstance('MarkdownComponent');
  private readonly dialog = inject(MatDialog);
  private readonly router = inject(Router);
  private readonly snackBar = inject(MatSnackBar);
  private readonly attachments = inject(AttachmentService);
  private readonly resolver = inject(AttachmentResolverService);
  private readonly attachmentScope = this.resolver.createScope();
  private readonly destroyRef = inject(DestroyRef);
  private readonly hostRef = inject(ElementRef) as ElementRef<HTMLElement>;
  private readonly viewerHost = viewChild<ElementRef<HTMLDivElement>>('viewerHost');
  private readonly wysiwygHost = viewChild<ElementRef<HTMLDivElement>>('wysiwygHost');
  private readonly sourceHost = viewChild<ElementRef<HTMLDivElement>>('sourceHost');
  private readonly previewHost = viewChild<ElementRef<HTMLDivElement>>('previewHost');

  private readonly tLinkTargetNotFound = translateSignal('adr.link.targetNotFound');
  private readonly tAttachmentUploadFailed = translateSignal('adr.form.attachmentUploadFailed');
  private readonly tMermaidError = translateSignal('adr.markdown.mermaidError');
  private readonly tMermaidDiagram = translateSignal('adr.markdown.mermaidDiagram');
  private readonly tMermaidLoading = translateSignal('adr.markdown.mermaidLoading');
  private readonly tEditorLabel = translateSignal('adr.markdown.editorLabel');
  private readonly tEditorPlaceholder = translateSignal('adr.form.editorPlaceholder');
  private readonly tAddRow = translateSignal('adr.form.addRow');
  private readonly tAddColumn = translateSignal('adr.form.addColumn');
  private readonly darkScheme =
    typeof window === 'undefined' ? null : window.matchMedia?.('(prefers-color-scheme: dark)') ?? null;
  private readonly wideScheme =
    typeof window === 'undefined' ? null : window.matchMedia?.('(min-width: 1200px)') ?? null;
  private readonly onWideChange = (): void => this.wide.set(this.wideScheme?.matches ?? true);

  private crepe: Crepe | null = null;
  private codeView: EditorView | null = null;
  private editorViewKey: unknown = null;
  private linkClickHandler: ((event: MouseEvent) => void) | null = null;
  private isAlive = true;
  private viewReady = false;
  private rebuildToken = 0;
  private current = '';
  private lastEmitted = '';
  private userInteracted = false;
  private applyingValue = false;
  private previewTimer: ReturnType<typeof setTimeout> | null = null;
  private reconfigureEditable: ((disabled: boolean) => void) | null = null;
  private sourceHostElement: HTMLElement | null = null;
  private readonly markInteraction = (): void => {
    this.userInteracted = true;
  };
  private readonly onSourcePaste = (event: ClipboardEvent): void => {
    const files = Array.from(event.clipboardData?.files ?? []);
    if (files.length > 0) {
      event.preventDefault();
      void this.insertUploadedFiles(files);
    }
  };
  private readonly onSourceDrop = (event: DragEvent): void => {
    const files = Array.from(event.dataTransfer?.files ?? []);
    if (files.length > 0) {
      event.preventDefault();
      void this.insertUploadedFiles(files);
    }
  };
  private onChange: ((value: string) => void) | undefined;
  private onTouched: (() => void) | undefined;
  private disabled = false;
  /** Surface whose editor is fully initialized; rebuilds clear it first. */
  readonly initializedSurface = signal<EditorSurface | null>(null);

  constructor() {
    this.wide.set(this.wideScheme?.matches ?? true);
    this.wideScheme?.addEventListener('change', this.onWideChange);

    effect(() => {
      // Read the inputs so mode/surface changes schedule a rebuild.
      this.mode();
      this.surface();
      if (this.viewReady) {
        void this.rebuild();
      }
    });

    effect(() => {
      const markdown = this.markdown();
      if (this.mode() === 'viewer') {
        this.current = markdown;
        this.renderViewer();
      }
    });

    effect(() => {
      this.prefs.theme();
      this.applyTheme();
      if (this.viewReady) {
        if (this.mode() === 'viewer') {
          this.renderViewer();
        } else if (this.surface() === 'markdown' && this.previewHost() !== undefined) {
          this.renderPreview(this.current);
        }
      }
    });

    effect(() => {
      // Language changes update the editor's accessible labels in place.
      this.tEditorLabel();
      this.tEditorPlaceholder();
      this.tAddRow();
      this.tAddColumn();
      const wysiwyg = this.wysiwygHost()?.nativeElement;
      if (wysiwyg !== undefined && this.crepe !== null) {
        this.applyCrepeA11y(wysiwyg);
      }
      const source = this.sourceHost()?.nativeElement.querySelector<HTMLElement>('.cm-content');
      source?.setAttribute('aria-label', this.tEditorLabel());
    });

    this.destroyRef.onDestroy(() => {
      this.wideScheme?.removeEventListener('change', this.onWideChange);
      this.darkScheme?.removeEventListener('change', this.applyTheme);
      if (this.previewTimer !== null) {
        clearTimeout(this.previewTimer);
      }
      this.destroyEditors();
      this.attachmentScope.release();
    });
  }

  ngAfterViewInit(): void {
    this.viewReady = true;
    this.darkScheme?.addEventListener('change', this.applyTheme);
    const host = this.hostRef.nativeElement;
    this.linkClickHandler = createAdrLinkClickHandler({
      navigate: target => {
        void this.router.navigateByUrl(adrReadPathFromSlug(target.uuid, target.slug));
      },
      notify: () => {
        this.snackBar.open(this.tLinkTargetNotFound(), undefined, { duration: 4000 });
      },
    });
    host.addEventListener('click', this.linkClickHandler, { capture: true });
    host.addEventListener('pointerdown', this.markInteraction, { capture: true });
    host.addEventListener('keydown', this.markInteraction, { capture: true });
    void this.rebuild();
  }

  ngOnDestroy(): void {
    this.isAlive = false;
    const host = this.hostRef.nativeElement;
    if (this.linkClickHandler !== null) {
      host.removeEventListener('click', this.linkClickHandler, { capture: true });
      this.linkClickHandler = null;
    }
    host.removeEventListener('pointerdown', this.markInteraction, { capture: true });
    host.removeEventListener('keydown', this.markInteraction, { capture: true });
    this.destroyEditors();
    this.attachmentScope.release();
  }

  /** Opens the ADR link picker and inserts the chosen link in the active surface. */
  async insertAdrLink(): Promise<void> {
    const dialogRef = this.dialog.open(AdrLinkPickerComponent, {
      width: '520px',
      data: this.adrLinks(),
    });
    const result = (await firstValueFrom(dialogRef.afterClosed())) as AdrLinkOption | undefined;
    if (result === undefined) {
      return;
    }
    const markdown = `[${result.title}](${result.linkPath})`;
    this.userInteracted = true;
    if (this.crepe !== null && this.editorViewKey !== null) {
      const key = this.editorViewKey;
      const view = this.crepe.editor.action(ctx =>
        (ctx as { get(key: unknown): ProseEditorView }).get(key),
      );
      view.dispatch(view.state.tr.insertText(markdown, view.state.selection.from, view.state.selection.to));
      this.emitChange(this.crepe.getMarkdown());
      return;
    }
    if (this.codeView !== null) {
      const { from, to } = this.codeView.state.selection.main;
      this.codeView.dispatch({ changes: { from, to, insert: markdown } });
      this.codeView.focus();
      this.emitChange(this.codeView.state.doc.toString());
    }
  }

  /**
   * Opens Crepe's block slash menu at the cursor. The menu is the same one the
   * `/` trigger shows; its context is registered under the internal
   * `menuAPICtx` key by the block-edit feature.
   */
  openSlashMenu(): void {
    if (this.crepe === null || this.editorViewKey === null) {
      return;
    }
    const viewKey = this.editorViewKey;
    try {
      this.crepe.editor.action(ctx => {
        const view = (ctx as { get(key: unknown): ProseEditorView }).get(viewKey);
        const api = (ctx as { get(key: unknown): { show: (pos: number) => void } }).get('menuAPICtx');
        view.focus();
        api.show(view.state.selection.from);
      });
    } catch (err) {
      this.log.error('Could not open the slash menu', err);
    }
  }

  setTab(tab: 'write' | 'preview'): void {
    this.prefs.setEditorTab(tab);
  }

  writeValue(value: string | null): void {
    const next = value ?? '';
    this.current = next;
    this.lastEmitted = next;
    this.userInteracted = false;
    if (this.mode() === 'viewer') {
      this.renderViewer();
      return;
    }
    if (this.crepe !== null) {
      void this.replaceInCrepe(next);
    }
    if (this.codeView !== null) {
      this.replaceInCodeMirror(next);
    }
  }

  registerOnChange(fn: (value: string) => void): void {
    this.onChange = fn;
  }

  registerOnTouched(fn: () => void): void {
    this.onTouched = fn;
  }

  setDisabledState(isDisabled: boolean): void {
    this.disabled = isDisabled;
    this.crepe?.setReadonly(isDisabled);
    this.reconfigureEditable?.(isDisabled);
  }

  private async rebuild(): Promise<void> {
    const token = ++this.rebuildToken;
    this.initializedSurface.set(null);
    this.destroyEditors();
    this.error.set(false);
    if (!this.isAlive || token !== this.rebuildToken) {
      return;
    }
    if (this.mode() === 'viewer') {
      this.renderViewer();
      return;
    }
    if (this.surface() === 'wysiwyg') {
      await this.initCrepe(token);
    } else {
      await this.initCodeMirror(token);
    }
  }

  private destroyEditors(): void {
    if (this.previewTimer !== null) {
      clearTimeout(this.previewTimer);
      this.previewTimer = null;
    }
    if (this.crepe !== null) {
      void this.crepe.destroy();
      this.crepe = null;
    }
    this.codeView?.scrollDOM.removeEventListener('scroll', this.onSourceScroll);
    this.codeView?.destroy();
    this.codeView = null;
    this.reconfigureEditable = null;
    this.editorViewKey = null;
    if (this.sourceHostElement !== null) {
      this.sourceHostElement.removeEventListener('paste', this.onSourcePaste);
      this.sourceHostElement.removeEventListener('drop', this.onSourceDrop);
      this.sourceHostElement = null;
    }
    this.wysiwygHost()?.nativeElement.replaceChildren();
    this.sourceHost()?.nativeElement.replaceChildren();
    this.previewHost()?.nativeElement.replaceChildren();
  }

  private syncingScroll = false;

  private readonly onSourceScroll = (): void => {
    this.runScrollSync(() => this.alignPreviewToSource());
  };

  /** Keeps the preview and the Markdown source aligned to the same heading. */
  protected onPreviewScroll(): void {
    this.runScrollSync(() => this.alignSourceToPreview());
  }

  private runScrollSync(align: () => void): void {
    if (this.syncingScroll) {
      return;
    }
    this.syncingScroll = true;
    try {
      align();
    } finally {
      globalThis.requestAnimationFrame(() => {
        this.syncingScroll = false;
      });
    }
  }

  /** Scrolls the preview so the section heading nearest the source top is visible. */
  private alignPreviewToSource(): void {
    const view = this.codeView;
    const preview = this.previewHost()?.nativeElement;
    if (view === null || preview === undefined) {
      return;
    }
    const sourceLines = this.sourceHeadingLines();
    const headings = previewHeadings(preview);
    if (sourceLines.length === 0 || sourceLines.length !== headings.length) {
      this.syncProportional(view.scrollDOM, preview);
      return;
    }
    const block = view.lineBlockAtHeight(view.scrollDOM.scrollTop);
    const topLine = view.state.doc.lineAt(block.from).number;
    const heading = headings[nearestHeadingIndex(sourceLines, topLine)];
    if (heading === undefined) {
      return;
    }
    const top = heading.getBoundingClientRect().top - preview.getBoundingClientRect().top - preview.clientTop + preview.scrollTop;
    preview.scrollTop = Math.max(0, top);
  }

  /** Scrolls the source to the heading at the top of the preview. */
  private alignSourceToPreview(): void {
    const view = this.codeView;
    const preview = this.previewHost()?.nativeElement;
    if (view === null || preview === undefined) {
      return;
    }
    const sourceLines = this.sourceHeadingLines();
    const headings = previewHeadings(preview);
    if (sourceLines.length === 0 || sourceLines.length !== headings.length) {
      this.syncProportional(preview, view.scrollDOM);
      return;
    }
    const previewTop = preview.getBoundingClientRect().top + preview.clientTop + SCROLL_ALIGN_THRESHOLD;
    let index = 0;
    for (let i = 0; i < headings.length; i++) {
      const heading = headings[i];
      if (heading !== undefined && heading.getBoundingClientRect().top <= previewTop) {
        index = i;
      } else {
        break;
      }
    }
    const lineNumber = Math.min(sourceLines[index] ?? 1, view.state.doc.lines);
    const line = view.state.doc.line(lineNumber);
    view.scrollDOM.scrollTop = view.lineBlockAt(line.from).top;
  }

  /** 1-based line numbers of the ATX headings in the current Markdown source. */
  private sourceHeadingLines(): number[] {
    const lines = this.current.split('\n');
    const headings: number[] = [];
    let fence = '';
    for (let i = 0; i < lines.length; i++) {
      const line = (lines[i] ?? '').trimStart();
      if (fence !== '') {
        if (line.startsWith(fence)) {
          fence = '';
        }
        continue;
      }
      const opening = /^(```|~~~)/.exec(line);
      if (opening !== null) {
        fence = opening[1] ?? '';
        continue;
      }
      if (/^#{1,6}\s+\S/.test(line)) {
        headings.push(i + 1);
      }
    }
    return headings;
  }

  private syncProportional(from: HTMLElement, to: HTMLElement): void {
    const fromMax = from.scrollHeight - from.clientHeight;
    const toMax = to.scrollHeight - to.clientHeight;
    if (fromMax <= 0 || toMax <= 0) {
      return;
    }
    const ratio = Math.min(1, Math.max(0, from.scrollTop / fromMax));
    to.scrollTop = ratio * toMax;
  }

  private async initCrepe(token: number): Promise<void> {
    const host = this.wysiwygHost()?.nativeElement;
    if (host === undefined) {
      return;
    }
    try {
      const { Crepe, CrepeFeature } = await import('@milkdown/crepe');
      const { codeBlockConfig } = await import('@milkdown/kit/component/code-block');
      const { listenerCtx } = await import('@milkdown/kit/plugin/listener');
      const { editorViewCtx } = await import('@milkdown/kit/core');
      const { $prose } = await import('@milkdown/kit/utils');
      const { Plugin, PluginKey } = await import('@milkdown/kit/prose/state');
      const { Decoration, DecorationSet } = await import('@milkdown/kit/prose/view');
      if (!this.isAlive || token !== this.rebuildToken) {
        return;
      }
      this.editorViewKey = editorViewCtx;
      const crepe = new Crepe({
        root: host,
        defaultValue: this.current,
        // Milkdown's custom list-item view wraps each <li> in a <div>, which
        // breaks list semantics for assistive technology; the preset view
        // renders valid native <ul><li> markup instead.
        features: { [CrepeFeature.ListItem]: false },
        featureConfigs: {
          [CrepeFeature.Placeholder]: { text: this.tEditorPlaceholder() },
          [CrepeFeature.ImageBlock]: {
            onUpload: file => this.uploadAndResolve(file),
            inlineOnUpload: file => this.uploadAndResolve(file),
            blockOnUpload: file => this.uploadAndResolve(file),
            proxyDomURL: url => this.resolveAttachment(url),
          },
        },
      });
      // Decoration-managed heading attributes stay in sync with ProseMirror
      // without mutating its content DOM from outside (which would make the
      // editor fight the observer). The page's sr-only H1 is the outline root,
      // so document headings sit one level below it; an empty heading is only
      // the placeholder and is hidden until the user types a title.
      const headingA11y = $prose(
        () =>
          new Plugin({
            key: new PluginKey('DF_HEADING_A11Y'),
            props: {
              decorations: (state) => {
                const decorations: ReturnType<typeof Decoration.node>[] = [];
                state.doc.descendants((node, pos) => {
                  if (node.type.name !== 'heading') {
                    return true;
                  }
                  const rawLevel = (node.attrs as Record<string, unknown>)['level'];
                  const level = typeof rawLevel === 'number' ? rawLevel : 1;
                  // Only the document title (Markdown H1) sits below the
                  // page's sr-only H1; section headings keep their native H2+
                  // levels so the outline never skips a level.
                  if (level !== 1) {
                    return true;
                  }
                  const attrs: Record<string, string> = { role: 'heading', 'aria-level': '2' };
                  if (node.content.size === 0) {
                    attrs['aria-hidden'] = 'true';
                  }
                  decorations.push(Decoration.node(pos, pos + node.nodeSize, attrs));
                  return true;
                });
                return DecorationSet.create(state.doc, decorations);
              },
            },
          }),
      );
      crepe.editor.use(headingA11y);
      crepe.editor.config(ctx => {
        ctx.get(listenerCtx).markdownUpdated((_ctx, markdown) => this.emitChange(markdown));
        ctx.update(codeBlockConfig.key, previous => ({
          ...previous,
          previewLoading: this.tMermaidLoading(),
          renderPreview: (language, content, applyPreview) => {
            if (language.toLowerCase() !== 'mermaid' || content.trim() === '') {
              return previous.renderPreview(language, content, applyPreview);
            }
            renderMermaidPreview(content, this.mermaidOptions(), applyPreview);
            return undefined;
          },
        }));
      });
      await crepe.create();
      if (!this.isAlive || token !== this.rebuildToken) {
        void crepe.destroy();
        return;
      }
      this.crepe = crepe;
      crepe.setReadonly(this.disabled);
      // The initial render normalizes the document; that is not an edit.
      this.lastEmitted = crepe.getMarkdown();
      this.applyCrepeA11y(host);
      this.initializedSurface.set('wysiwyg');
    } catch (err) {
      this.log.error('Failed to initialize Crepe', err);
      this.error.set(true);
    }
  }

  private async initCodeMirror(token: number): Promise<void> {
    const host = this.sourceHost()?.nativeElement;
    if (host === undefined) {
      return;
    }
    try {
      const [{ EditorState, Compartment }, { EditorView }, { basicSetup }, { markdown, markdownLanguage }, { languages }] =
        await Promise.all([
          import('@codemirror/state'),
          import('@codemirror/view'),
          import('codemirror'),
          import('@codemirror/lang-markdown'),
          import('@codemirror/language-data'),
        ]);
      if (!this.isAlive || token !== this.rebuildToken) {
        return;
      }
      const editable = new Compartment();
      this.reconfigureEditable = disabled => {
        this.codeView?.dispatch({ effects: editable.reconfigure(EditorView.editable.of(!disabled)) });
      };
      const theme = EditorView.theme({
        '&': {
          height: '100%',
          backgroundColor: 'var(--mat-sys-surface)',
          color: 'var(--mat-sys-on-surface)',
        },
        '.cm-content': { caretColor: 'var(--mat-sys-primary)' },
        '.cm-gutters': {
          backgroundColor: 'var(--mat-sys-surface-container-low)',
          color: 'var(--mat-sys-on-surface-variant)',
          border: 'none',
        },
        '.cm-activeLine': { backgroundColor: 'var(--mat-sys-surface-container)' },
        '.cm-activeLineGutter': { backgroundColor: 'var(--mat-sys-surface-container)' },
        '&.cm-focused': { outline: 'none' },
      });
      const state = EditorState.create({
        doc: this.current,
        extensions: [
          basicSetup,
          markdown({ base: markdownLanguage, codeLanguages: languages }),
          EditorView.lineWrapping,
          theme,
          editable.of(EditorView.editable.of(!this.disabled)),
          EditorView.updateListener.of(update => {
            if (update.docChanged && !this.applyingValue) {
              const value = update.state.doc.toString();
              this.current = value;
              this.schedulePreview();
              this.emitChange(value);
            }
          }),
        ],
      });
      const view = new EditorView({ state, parent: host });
      if (!this.isAlive || token !== this.rebuildToken) {
        view.destroy();
        return;
      }
      this.codeView = view;
      (host as HTMLElement & { __cmView?: EditorView }).__cmView = view;
      const cmContent = host.querySelector<HTMLElement>('.cm-content');
      cmContent?.setAttribute('aria-label', this.tEditorLabel());
      cmContent?.setAttribute('aria-multiline', 'true');
      // CodeMirror intentionally leaves its scroll and content nodes out of
      // the tab order; make the editor reachable for keyboard and switch users.
      cmContent?.setAttribute('tabindex', '0');
      this.sourceHostElement = host;
      view.scrollDOM.addEventListener('scroll', this.onSourceScroll, { passive: true });
      host.addEventListener('paste', this.onSourcePaste);
      host.addEventListener('drop', this.onSourceDrop);
      this.schedulePreview();
      this.initializedSurface.set('markdown');
    } catch (err) {
      this.log.error('Failed to initialize CodeMirror', err);
      this.error.set(true);
    }
  }

  private replaceInCodeMirror(value: string): void {
    const view = this.codeView;
    if (view === null || view.state.doc.toString() === value) {
      return;
    }
    this.applyingValue = true;
    view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value } });
    this.applyingValue = false;
  }

  private async replaceInCrepe(value: string): Promise<void> {
    const crepe = this.crepe;
    if (crepe === null || crepe.getMarkdown() === value) {
      return;
    }
    const { replaceAll } = await import('@milkdown/kit/utils');
    crepe.editor.action(replaceAll(value));
    this.lastEmitted = value;
  }

  private emitChange(markdown: string): void {
    if (!this.userInteracted) {
      this.lastEmitted = markdown;
      return;
    }
    if (markdown === this.lastEmitted) {
      return;
    }
    this.lastEmitted = markdown;
    this.current = markdown;
    this.onTouched?.();
    this.onChange?.(markdown);
  }

  private schedulePreview(): void {
    if (this.previewTimer !== null) {
      clearTimeout(this.previewTimer);
    }
    this.previewTimer = setTimeout(() => {
      this.previewTimer = null;
      this.renderPreview(this.current);
    }, PREVIEW_DEBOUNCE_MS);
  }

  private renderPreview(markdown: string): void {
    const host = this.previewHost()?.nativeElement;
    if (host === undefined) {
      return;
    }
    host.innerHTML = renderMarkdown(markdown, { stripFrontMatter: this.frontMatter() });
    this.demoteEditorHeadings(host);
    void this.attachmentScope.hydrate(host);
    void renderMermaidIn(host, this.mermaidOptions());
  }

  /**
   * The page contributes the single H1 while editing; document headings in
   * the WYSIWYG surface and preview sit one level below it in the outline.
   */
  private demoteEditorHeadings(root: HTMLElement): void {
    for (const heading of root.querySelectorAll<HTMLElement>('h1')) {
      if (heading.getAttribute('role') !== 'heading') {
        heading.setAttribute('role', 'heading');
      }
      if (heading.getAttribute('aria-level') !== '2') {
        heading.setAttribute('aria-level', '2');
      }
    }
  }

  private applyCrepeA11y(host: HTMLElement): void {
    const editor = host.querySelector<HTMLElement>('.ProseMirror');
    if (editor !== null) {
      if (editor.getAttribute('aria-label') !== this.tEditorLabel()) {
        editor.setAttribute('aria-label', this.tEditorLabel());
      }
      if (editor.getAttribute('aria-multiline') !== 'true') {
        editor.setAttribute('aria-multiline', 'true');
      }
    }
    for (const handle of host.querySelectorAll<HTMLElement>('.handle.line-handle')) {
      const button = handle.querySelector<HTMLButtonElement>('button.add-button');
      if (button === null) {
        continue;
      }
      const label =
        handle.getAttribute('data-role') === 'x-line-drag-handle' ? this.tAddRow() : this.tAddColumn();
      if (button.getAttribute('aria-label') !== label) {
        button.setAttribute('aria-label', label);
      }
    }
  }

  private renderViewer(): void {
    const host = this.viewerHost()?.nativeElement;
    if (host === undefined) {
      return;
    }
    host.innerHTML = renderMarkdown(this.markdown(), { stripFrontMatter: this.frontMatter() });
    this.toc.set(this.collectToc(host));
    void this.attachmentScope.hydrate(host);
    void renderMermaidIn(host, this.mermaidOptions());
  }

  private collectToc(host: HTMLElement): MarkdownHeading[] {
    const entries: MarkdownHeading[] = [];
    for (const heading of host.querySelectorAll<HTMLElement>('h2[id], h3[id]')) {
      const text = heading.textContent?.trim() ?? '';
      if (heading.id !== '' && text !== '') {
        entries.push({ id: heading.id, level: Number(heading.tagName[1]), text });
      }
    }
    return entries;
  }

  /**
   * Persists the disclosure state so the next ADR view opens the TOC the same
   * way. The `toggle` event also fires for programmatic `[open]` changes, which
   * writes back the same value and is harmless.
   */
  onTocToggle(event: Event): void {
    const details = event.target as HTMLDetailsElement;
    this.prefs.setAdrTocCollapsed(!details.open);
  }

  /**
   * Absolute in-app URL for one TOC entry. A bare `#fragment` would resolve
   * against the document `<base href="/">` and drop the current ADR route.
   */
  tocHref(id: string): string {
    return `${location.pathname}${location.search}#${encodeURIComponent(id)}`;
  }

  /**
   * Scrolls to a TOC target without letting the document `<base href="/">`
   * turn `#fragment` into a navigation to the site root.
   */
  navigateToHeading(event: MouseEvent, id: string): void {
    if (event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) {
      return;
    }
    const root = this.viewerHost()?.nativeElement;
    const target = root?.querySelector<HTMLElement>(`#${CSS.escape(id)}`) ?? null;
    if (target === null) {
      return;
    }
    event.preventDefault();
    target.scrollIntoView({ block: 'start' });
    history.replaceState(null, '', this.tocHref(id));
  }

  private mermaidOptions(): MermaidRenderOptions {
    return {
      theme: this.mermaidTheme(),
      errorLabel: this.tMermaidError(),
      diagramLabel: this.tMermaidDiagram(),
    };
  }

  private mermaidTheme(): MermaidTheme {
    return this.isDark() ? 'dark' : 'default';
  }

  private async insertUploadedFiles(files: File[]): Promise<void> {
    for (const file of files) {
      try {
        const path = await this.uploadAndResolve(file);
        const alt = file.name.replace(/\.[^.]+$/, '');
        const markdown = `![${alt}](${path})`;
        this.userInteracted = true;
        if (this.codeView !== null) {
          const { from, to } = this.codeView.state.selection.main;
          this.codeView.dispatch({ changes: { from, to, insert: markdown } });
          this.codeView.focus();
          this.emitChange(this.codeView.state.doc.toString());
        }
      } catch (err) {
        this.log.error('Attachment upload failed', err);
        this.snackBar.open(this.tAttachmentUploadFailed(), undefined, { duration: 5000 });
      }
    }
  }

  private async uploadAndResolve(file: File): Promise<string> {
    const adrId = this.adrId();
    if (adrId === '') {
      throw new Error('attachment upload requires an ADR');
    }
    const uploaded = await this.attachments.upload(adrId, file);
    return uploaded.path;
  }

  private async resolveAttachment(url: string): Promise<string> {
    if (!url.startsWith('attachments/') && !url.startsWith('adr://attachment/')) {
      return url;
    }
    return this.attachmentScope.ensure(url);
  }

  /** Downloads a non-image attachment link instead of navigating to it. */
  onViewerClick(event: MouseEvent): void {
    if (event.defaultPrevented || event.button !== 0 || event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) {
      return;
    }
    const anchor = (event.target as HTMLElement | null)?.closest('a[data-attachment]');
    const path = anchor?.getAttribute('data-attachment') ?? '';
    if (anchor === null || path === '') {
      return;
    }
    event.preventDefault();
    void this.resolver.download(path);
  }

  /** Keyboard activation for an attachment link inside the viewer/preview. */
  onViewerKeydown(event: Event): void {
    const anchor = (event.target as HTMLElement | null)?.closest('a[data-attachment]');
    const path = anchor?.getAttribute('data-attachment') ?? '';
    if (anchor === null || path === '') {
      return;
    }
    event.preventDefault();
    void this.resolver.download(path);
  }

  private isDark(): boolean {
    return this.prefs.theme() === 'dark' || (this.prefs.theme() === 'system' && this.darkScheme?.matches === true);
  }

  private readonly applyTheme = (): void => {
    this.hostRef.nativeElement.classList.toggle('df-theme-dark', this.isDark());
  };
}
