import { describe, expect, it } from 'vitest';
import { findMermaidBlocks, renderMermaidIn, renderMermaidPreview, type MermaidRenderOptions } from './mermaid';

function options(overrides: Partial<MermaidRenderOptions> = {}): MermaidRenderOptions {
  return {
    theme: 'default',
    errorLabel: 'Diagram could not be rendered.',
    diagramLabel: 'Mermaid diagram',
    render: async () => '<svg data-testid="diagram"><text>diagram</text></svg>',
    ...overrides,
  };
}

function host(markdownHTML: string): HTMLElement {
  const root = document.createElement('div');
  root.innerHTML = markdownHTML;
  document.body.appendChild(root);
  return root;
}

describe('findMermaidBlocks', () => {
  it('finds only fenced mermaid code blocks', () => {
    const root = host(
      '<pre><code class="language-mermaid">graph TD; A-->B</code></pre>' +
        '<pre><code class="language-js">const a = 1;</code></pre>',
    );
    const blocks = findMermaidBlocks(root);
    expect(blocks).toHaveLength(1);
    expect(blocks[0]?.source).toBe('graph TD; A-->B');
  });
});

describe('renderMermaidIn', () => {
  it('replaces the fence with a diagram figure', async () => {
    const root = host('<pre><code class="language-mermaid">graph TD; A-->B</code></pre>');
    const calls: Array<[string, string]> = [];
    await renderMermaidIn(
      root,
      options({
        theme: 'dark',
        render: async (source, theme) => {
          calls.push([source, theme]);
          return '<svg data-testid="diagram"></svg>';
        },
      }),
    );

    expect(calls).toEqual([['graph TD; A-->B', 'dark']]);
    expect(root.querySelector('pre')).toBeNull();
    const figure = root.querySelector('figure.df-mermaid');
    expect(figure?.getAttribute('role')).toBe('img');
    expect(figure?.getAttribute('aria-label')).toBe('Mermaid diagram');
    expect(figure?.querySelector('svg')).not.toBeNull();
  });

  it('keeps the source and shows an error when rendering fails', async () => {
    const root = host('<pre><code class="language-mermaid">not a diagram</code></pre>');
    await renderMermaidIn(
      root,
      options({
        render: async () => {
          throw new Error('parse error');
        },
      }),
    );

    expect(root.querySelector('pre.df-mermaid-error')?.textContent).toContain('not a diagram');
    expect(root.querySelector('.df-mermaid-error-message')?.textContent).toBe('Diagram could not be rendered.');
  });
});

describe('renderMermaidPreview', () => {
  it('applies the rendered SVG asynchronously', async () => {
    const applied: Array<string | null> = [];
    renderMermaidPreview('graph TD; A-->B', options(), value => applied.push(value));

    expect(applied).toEqual([]);
    await Promise.resolve();
    await Promise.resolve();

    expect(applied).toHaveLength(1);
    expect(applied[0]).toContain('<svg');
  });

  it('applies an error element for an invalid preview', async () => {
    const applied: Array<string | null> = [];
    renderMermaidPreview(
      'not a diagram',
      options({
        render: async () => {
          throw new Error('parse error');
        },
      }),
      value => applied.push(value),
    );

    await Promise.resolve();
    await Promise.resolve();

    expect(applied).toHaveLength(1);
    expect(applied[0]).toContain('df-mermaid-error');
    expect(applied[0]).toContain('Diagram could not be rendered.');
  });
});
