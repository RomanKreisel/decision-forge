import type { Mermaid, MermaidConfig } from 'mermaid';

/** The two Mermaid palettes the SPA uses with its light/dark preference. */
export type MermaidTheme = 'default' | 'dark';

export interface MermaidRenderOptions {
  /** Mermaid palette that matches the current app theme. */
  theme: MermaidTheme;
  /** Localized message shown when a diagram cannot be parsed or rendered. */
  errorLabel: string;
  /** Localized accessible name for a rendered diagram. */
  diagramLabel: string;
  /** Test seam; production uses the lazily imported Mermaid bundle. */
  render?: (source: string, theme: MermaidTheme) => Promise<string>;
}

interface MermaidBlock {
  pre: HTMLPreElement;
  source: string;
}

const MERMAID_SELECTOR = 'pre > code.language-mermaid';
// Matches the app typography (theme.scss). Mermaid measures labels with the
// font shorthand, where `inherit` is invalid and silently measures at the
// canvas default, so node boxes came out too small for the rendered text.
const MERMAID_FONT_FAMILY = '"Inter Variable", system-ui, sans-serif';

let mermaidPromise: Promise<{ default: Mermaid }> | null = null;
let configuredTheme: MermaidTheme | null = null;
let renderQueue: Promise<unknown> = Promise.resolve();
let nextRenderID = 0;

/** Finds the Mermaid code fences in rendered Markdown. */
export function findMermaidBlocks(root: ParentNode): MermaidBlock[] {
  return Array.from(root.querySelectorAll<HTMLElement>(MERMAID_SELECTOR))
    .map(code => {
      const pre = code.parentElement;
      if (!(pre instanceof HTMLPreElement)) {
        return null;
      }
      return { pre, source: code.textContent ?? '' };
    })
    .filter((block): block is MermaidBlock => block !== null);
}

/**
 * Renders every Mermaid fence under `host` in place. The original `<pre>` is
 * replaced only after a successful render; a failed diagram keeps its source
 * visible and gains a localized error line.
 */
export async function renderMermaidIn(host: HTMLElement, options: MermaidRenderOptions): Promise<void> {
  const blocks = findMermaidBlocks(host);
  await Promise.all(
    blocks.map(async ({ pre, source }) => {
      try {
        const svg = await renderSource(source, options);
        if (!pre.isConnected) {
          return;
        }
        pre.replaceWith(createDiagramFigure(svg, options.diagramLabel));
      } catch {
        if (!pre.isConnected) {
          return;
        }
        showError(pre, options.errorLabel);
      }
    }),
  );
}

/**
 * Feeds Crepe's code-block preview through `applyPreview`. Crepe sanitizes
 * and injects the value itself; returning `undefined` makes it show its
 * loading state until the asynchronous render finishes.
 */
export function renderMermaidPreview(
  source: string,
  options: MermaidRenderOptions,
  applyPreview: (value: string | null) => void,
): void {
  void renderSource(source, options)
    .then(svg => applyPreview(svg))
    .catch(() => {
      const error = document.createElement('p');
      error.className = 'df-mermaid-error';
      error.setAttribute('role', 'img');
      error.setAttribute('aria-label', options.diagramLabel);
      error.textContent = options.errorLabel;
      applyPreview(error.outerHTML);
    });
}

function createDiagramFigure(svg: string, label: string): HTMLElement {
  const figure = document.createElement('figure');
  figure.className = 'df-mermaid';
  figure.setAttribute('role', 'img');
  figure.setAttribute('aria-label', label);
  figure.innerHTML = svg;
  return figure;
}

function showError(pre: HTMLPreElement, errorLabel: string): void {
  pre.classList.add('df-mermaid-error');
  const message = document.createElement('p');
  message.className = 'df-mermaid-error-message';
  message.textContent = errorLabel;
  pre.insertAdjacentElement('afterend', message);
}

function renderSource(source: string, options: MermaidRenderOptions): Promise<string> {
  if (options.render !== undefined) {
    return options.render(source, options.theme);
  }
  // Mermaid keeps global parser/renderer state. Serialize renders so a theme
  // switch cannot initialize a second palette in the middle of a render.
  const task = renderQueue.then(() => renderWithMermaid(source, options.theme));
  renderQueue = task.catch(() => undefined);
  return task;
}

async function renderWithMermaid(source: string, theme: MermaidTheme): Promise<string> {
  mermaidPromise ??= import('mermaid');
  const mermaid = (await mermaidPromise).default;
  if (configuredTheme !== theme) {
    const config: MermaidConfig = {
      startOnLoad: false,
      securityLevel: 'strict',
      theme,
      suppressErrorRendering: true,
      fontFamily: MERMAID_FONT_FAMILY,
      // Mermaid wraps labels at 120px by default; wider keeps nodes short and readable.
      flowchart: { wrappingWidth: 220 },
    };
    mermaid.initialize(config);
    configuredTheme = theme;
  }
  // Measure with the real font metrics, not a fallback that swaps after render.
  await document.fonts.ready;
  const id = `df-mermaid-${++nextRenderID}`;
  const { svg } = await mermaid.render(id, source);
  return svg;
}
