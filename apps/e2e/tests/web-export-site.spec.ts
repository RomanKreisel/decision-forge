import { existsSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync, mkdirSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { expect, test } from '@playwright/test';
import { dfcliOk } from '../helpers/dfcli';

const PNG_BASE64 =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=';

test.use({ javaScriptEnabled: false });

test.describe('exported static site', () => {
  test('renders without JavaScript and exposes machine-readable files', async ({ page }) => {
    const root = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-site-'));
    const dir = path.join(root, 'project');
    mkdirSync(dir, { recursive: true });
    try {
      dfcliOk(['init'], { cwd: dir });
      dfcliOk(['adr', 'create', '--title', 'No JS Decision', '--template', 'Default ADR template', '--no-edit', '--no-lint'], { cwd: dir });
      const out = path.join(root, 'site');
      dfcliOk(['export', 'site', '--out', out, '--status', 'all', '--summaries', 'off'], { cwd: dir });

      await page.goto(pathToFileURL(path.join(out, 'index.html')).href);
      await expect(page.getByRole('heading', { level: 1, name: 'Architecture Decisions' })).toBeVisible();
      await expect(page.getByRole('heading', { name: 'proposed' })).toBeVisible();
      await expect(page.getByRole('link', { name: 'No JS Decision' })).toBeVisible();
      await expect(page.locator('.df-search')).toBeHidden();
      await expect(page.locator('.df-search-fallback')).toBeVisible();
      await page.getByRole('link', { name: 'No JS Decision' }).click();
      await expect(page.getByTestId('adr-permalink')).toContainText('adr/');
      await expect(page.locator('.df-copy')).toBeHidden();
      const description = await page.locator('meta[name="description"]').getAttribute('content');
      expect(description).toBeTruthy();
      expect(description).not.toMatch(/^(Context|Decision)\b/);

      // The on-page TOC is a native disclosure: collapsed by default and
      // expandable without JavaScript.
      const toc = page.getByTestId('adr-toc');
      await expect(toc).toBeVisible();
      await expect(toc).not.toHaveAttribute('open', '');
      const firstTocLink = toc.locator('a').first();
      await expect(firstTocLink).toBeHidden();
      await toc.locator('summary').click();
      await expect(toc).toHaveAttribute('open', '');
      await expect(firstTocLink).toBeVisible();

      expect(existsSync(path.join(out, 'index.json'))).toBe(true);
      expect(existsSync(path.join(out, 'llms.txt'))).toBe(true);
      expect(readFileSync(path.join(out, 'llms.txt'), 'utf8')).toContain('No JS Decision');
      expect(readFileSync(path.join(out, 'index.json'), 'utf8')).toContain('"schemaVersion": 1');
    } finally {
      rmSync(root, { recursive: true, force: true });
    }
  });

  test('print media hides navigation, permalink, ToC, and machine-readable footer', async ({ page }) => {
    const root = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-site-print-'));
    const dir = path.join(root, 'project');
    mkdirSync(dir, { recursive: true });
    try {
      dfcliOk(['init'], { cwd: dir });
      dfcliOk(['adr', 'create', '--title', 'Print Media Decision', '--template', 'Default ADR template', '--no-edit', '--no-lint'], { cwd: dir });
      const out = path.join(root, 'site');
      dfcliOk(['export', 'site', '--out', out, '--status', 'all', '--summaries', 'off'], { cwd: dir });

      const adrFile = readdirSync(path.join(out, 'adr')).find(name => name.endsWith('.html'));
      expect(adrFile).toBeTruthy();
      await page.goto(pathToFileURL(path.join(out, 'adr', adrFile ?? '')).href);
      await page.emulateMedia({ media: 'print' });

      await expect(page.locator('.df-site-header')).toBeHidden();
      await expect(page.locator('.df-breadcrumb')).toBeHidden();
      await expect(page.locator('.df-permalink')).toBeHidden();
      await expect(page.locator('.df-toc')).toBeHidden();
      await expect(page.locator('.df-source-link')).toBeHidden();
      await expect(page.locator('.df-footer-machine')).toBeHidden();
      await expect(page.locator('.df-site-footer')).toBeVisible();
      await expect(page.locator('.df-site-footer')).toContainText('DecisionForge');
      await expect(page.locator('.df-adr-body')).toBeVisible();
    } finally {
      rmSync(root, { recursive: true, force: true });
    }
  });

  test('pre-renders Mermaid diagrams to SVG', async ({ page }) => {
    const root = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-site-mermaid-'));
    const dir = path.join(root, 'project');
    mkdirSync(dir, { recursive: true });
    const id = '44444444-4444-4444-8444-444444444444';
    try {
      dfcliOk(['init'], { cwd: dir });
      const adrDir = path.join(dir, 'docs', 'adr');
      mkdirSync(adrDir, { recursive: true });
      writeFileSync(
        path.join(adrDir, `mermaid-decision_${id}.md`),
        `---
id: ${id}
status: accepted
supersededBy: ""
date: 2026-11-29
participants:
  - name: Ada Lovelace
    email: ada@example.com
    stance: agree
notes: ""
---

# Mermaid Decision

## Decision

\`\`\`mermaid
flowchart LR
  A[Author writes Markdown] --> B[Renderer draws the diagram]
\`\`\`
`,
      );
      const out = path.join(root, 'site');
      dfcliOk(['export', 'site', '--out', out, '--status', 'all', '--summaries', 'off'], { cwd: dir });

      const html = readFileSync(path.join(out, 'adr', `${id}.html`), 'utf8');
      expect(html).toContain('<figure class="df-mermaid">');
      expect(html).toContain('<svg');

      await page.goto(pathToFileURL(path.join(out, 'adr', `${id}.html`)).href);
      await expect(page.locator('.df-mermaid svg')).toBeVisible();
      await expect(page.locator('.df-mermaid')).toContainText('Author writes Markdown');

      const scaling = await page.locator('.df-mermaid').evaluate(figure => {
        const style = getComputedStyle(figure);
        return {
          contentWidth: figure.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight),
          svgWidth: figure.querySelector('svg')?.getBoundingClientRect().width ?? 0,
        };
      });
      expect(scaling.svgWidth).toBeGreaterThan(0);
      expect(Math.abs(scaling.svgWidth - scaling.contentWidth)).toBeLessThan(2);

      // The body uses the same full content width as the header and ToC.
      const widths = await page.evaluate(() => {
        const width = (selector: string): number =>
          document.querySelector(selector)?.getBoundingClientRect().width ?? 0;
        return {
          body: width('.df-adr-body'),
          header: width('.df-adr-header'),
          toc: width('.df-toc'),
        };
      });
      expect(widths.body).toBeGreaterThan(0);
      expect(widths.body).toBeCloseTo(widths.header, 1);
      expect(widths.body).toBeCloseTo(widths.toc, 1);
    } finally {
      rmSync(root, { recursive: true, force: true });
    }
  });
});

test.describe('exported static site', () => {
  test('copies a referenced attachment into its owner folder', async () => {
    const root = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-site-attachment-'));
    const dir = path.join(root, 'project');
    mkdirSync(dir, { recursive: true });
    try {
      dfcliOk(['init'], { cwd: dir });
      dfcliOk(
        ['adr', 'create', '--title', 'Attachment Export Decision', '--template', 'Default ADR template', '--no-edit', '--no-lint'],
        { cwd: dir },
      );
      const adrDir = path.join(dir, 'docs', 'adr');
      const filename = readdirSync(adrDir).find(name => name.startsWith('attachment-export-decision_'));
      expect(filename).toBeTruthy();
      const uuid = /([0-9a-f-]{36})\.md$/.exec(filename ?? '')?.[1];
      expect(uuid).toBeTruthy();
      const attachmentDir = path.join(adrDir, 'attachments', uuid ?? '');
      mkdirSync(attachmentDir, { recursive: true });
      writeFileSync(path.join(attachmentDir, 'diagram.png'), Buffer.from(PNG_BASE64, 'base64'));
      const filePath = path.join(adrDir, filename ?? '');
      writeFileSync(filePath, `${readFileSync(filePath, 'utf8')}\n![Diagram](attachments/${uuid}/diagram.png)\n`);

      const out = path.join(root, 'site');
      dfcliOk(['export', 'site', '--out', out, '--status', 'all', '--summaries', 'off'], { cwd: dir });
      expect(existsSync(path.join(out, 'adr', 'attachments', uuid ?? '', 'diagram.png'))).toBe(true);
      const html = readFileSync(path.join(out, 'adr', `${uuid}.html`), 'utf8');
      expect(html).toContain(`attachments/${uuid}/diagram.png`);
    } finally {
      rmSync(root, { recursive: true, force: true });
    }
  });
});

test.describe('exported static site with JavaScript', () => {
  test.use({ javaScriptEnabled: true });

  test('reveals the permalink copy button', async ({ page }) => {
    const root = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-site-js-'));
    const dir = path.join(root, 'project');
    mkdirSync(dir, { recursive: true });
    try {
      dfcliOk(['init'], { cwd: dir });
      dfcliOk(['adr', 'create', '--title', 'JS Decision', '--template', 'Default ADR template', '--no-edit', '--no-lint'], { cwd: dir });
      const out = path.join(root, 'site');
      dfcliOk(['export', 'site', '--out', out, '--status', 'all', '--summaries', 'off'], { cwd: dir });

      await page.goto(pathToFileURL(path.join(out, 'index.html')).href);
      await page.getByRole('link', { name: 'JS Decision' }).click();
      await expect(page.getByTestId('adr-permalink')).toContainText('adr/');
      await expect(page.locator('.df-copy')).toBeVisible();
    } finally {
      rmSync(root, { recursive: true, force: true });
    }
  });
});
