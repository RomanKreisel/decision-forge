// Assembles the static unit-test coverage site published by the Pages
// workflow: copies the Go and Angular HTML reports and renders an index page
// with the summary tables from `.cache/coverage/*-summary.md`.
//
// Usage: node tools/coverage-site.mjs [output-directory]
// Default output directory: _site/coverage
import {
  copyFileSync,
  cpSync,
  existsSync,
  mkdirSync,
  readFileSync,
  readdirSync,
  rmSync,
  writeFileSync,
} from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const outDir = path.resolve(repoRoot, process.argv[2] ?? '_site/coverage');
const coverageCache = path.join(repoRoot, '.cache', 'coverage');
const goHtmlPath = path.join(coverageCache, 'go-coverage.html');
const goSummaryPath = path.join(coverageCache, 'go-summary.md');
const webSummaryPath = path.join(coverageCache, 'web-summary.md');
const webReportDir = path.join(repoRoot, 'apps', 'web-ui', 'coverage');

for (const [label, filePath] of [
  ['Go HTML report', goHtmlPath],
  ['Go coverage summary', goSummaryPath],
  ['front-end coverage summary', webSummaryPath],
]) {
  if (!existsSync(filePath)) {
    console.error(`[coverage:site] missing ${label}: ${filePath}`);
    console.error('[coverage:site] run `npm run test:cli` and `npm run test:web-ui` first');
    process.exit(1);
  }
}
if (!existsSync(path.join(webReportDir, 'index.html'))) {
  console.error(`[coverage:site] missing front-end HTML report: ${webReportDir}`);
  process.exit(1);
}

function escapeHtml(value) {
  return value
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&quot;')
    .replaceAll("'", '&#39;');
}

function renderInline(text) {
  return escapeHtml(text)
    .replaceAll(/`([^`]+)`/g, '<code>$1</code>')
    .replaceAll(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
}

function splitTableRow(line) {
  return line
    .trim()
    .replace(/^\|/, '')
    .replace(/\|$/, '')
    .split('|')
    .map(cell => cell.trim());
}

function renderSummary(markdown) {
  const lines = markdown.split(/\r?\n/);
  let html = '';
  let index = 0;

  while (index < lines.length) {
    const line = lines[index].trim();
    if (line === '') {
      index += 1;
      continue;
    }
    if (line.startsWith('## ')) {
      html += `<h2>${renderInline(line.slice(3))}</h2>\n`;
      index += 1;
      continue;
    }
    if (!line.startsWith('|')) {
      html += `<p>${renderInline(line)}</p>\n`;
      index += 1;
      continue;
    }

    const tableLines = [];
    while (index < lines.length && lines[index].trim().startsWith('|')) {
      tableLines.push(lines[index].trim());
      index += 1;
    }
    if (tableLines.length < 2) {
      throw new Error(`malformed coverage summary table near: ${line}`);
    }
    const headers = splitTableRow(tableLines[0]);
    const separators = splitTableRow(tableLines[1]);
    if (
      headers.length !== separators.length ||
      separators.some(cell => !/^:?-+:?$/.test(cell))
    ) {
      throw new Error(`malformed coverage summary table header near: ${line}`);
    }
    const alignRight = separators.map(cell => cell.endsWith(':'));

    html += '<table><thead><tr>';
    html += headers
      .map(
        (header, column) =>
          `<th${alignRight[column] ? ' class="right"' : ''}>${renderInline(header)}</th>`,
      )
      .join('');
    html += '</tr></thead><tbody>\n';
    for (const rowLine of tableLines.slice(2)) {
      const cells = splitTableRow(rowLine);
      if (cells.length !== headers.length) {
        throw new Error(`malformed coverage summary row: ${rowLine}`);
      }
      html += '<tr>';
      html += cells
        .map(
          (cell, column) =>
            `<td${alignRight[column] ? ' class="right"' : ''}>${renderInline(cell)}</td>`,
        )
        .join('');
      html += '</tr>\n';
    }
    html += '</tbody></table>\n';
  }

  return html;
}

let summaryHtml;
try {
  summaryHtml =
    renderSummary(readFileSync(goSummaryPath, 'utf8')) +
    renderSummary(readFileSync(webSummaryPath, 'utf8'));
} catch (error) {
  console.error(`[coverage:site] could not render coverage summaries: ${error.message}`);
  process.exit(1);
}

rmSync(outDir, { recursive: true, force: true });
mkdirSync(outDir, { recursive: true });
copyFileSync(goHtmlPath, path.join(outDir, 'go.html'));
cpSync(webReportDir, path.join(outDir, 'web'), { recursive: true });

const NOINDEX_META = '<meta name="robots" content="noindex, nofollow">';

function ensureNoindex(html) {
  if (/<meta[^>]+name=["']robots["']/i.test(html)) {
    return html;
  }
  return html.replace(/<head([^>]*)>/i, `<head$1>\n  ${NOINDEX_META}`);
}

function addNoindexToHtml(dir) {
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) {
      addNoindexToHtml(full);
    } else if (entry.isFile() && entry.name.endsWith('.html')) {
      const html = readFileSync(full, 'utf8');
      writeFileSync(full, ensureNoindex(html), 'utf8');
    }
  }
}

// Coverage reports are build artifacts, not landing pages: keep them out of
// search indexes even if a crawler discovers a direct report URL.
addNoindexToHtml(outDir);

const indexHtml = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  ${NOINDEX_META}
  <title>DecisionForge unit-test coverage</title>
  <link rel="icon" type="image/x-icon" href="../favicons/favicon.ico">
  <link rel="icon" type="image/png" sizes="32x32" href="../favicons/favicon-32x32.png">
  <link rel="icon" type="image/png" sizes="16x16" href="../favicons/favicon-16x16.png">
  <link rel="apple-touch-icon" sizes="180x180" href="../favicons/apple-touch-icon.png">
  <style>
    :root {
      color-scheme: light dark;
      --bg: #f7f7f5;
      --panel: #ffffff;
      --text: #171717;
      --muted: #5f6368;
      --border: #dedfd9;
      --accent: #0b57d0;
      --accent-soft: #e8f0fe;
      --code-bg: #eeeeeb;
    }
    @media (prefers-color-scheme: dark) {
      :root {
        --bg: #121316;
        --panel: #1b1d21;
        --text: #f1f3f4;
        --muted: #a8adb5;
        --border: #32363d;
        --accent: #8ab4f8;
        --accent-soft: #1f314d;
        --code-bg: #292c32;
      }
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      background: var(--bg);
      color: var(--text);
      font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
      line-height: 1.5;
    }
    main { max-width: 1100px; margin: 0 auto; padding: 2.5rem 1.25rem 4rem; }
    .eyebrow {
      margin: 0;
      color: var(--muted);
      font-size: 0.75rem;
      font-weight: 700;
      letter-spacing: 0.08em;
      text-transform: uppercase;
    }
    h1 { margin: 0.25rem 0 0.5rem; font-size: clamp(2rem, 5vw, 3rem); letter-spacing: -0.03em; }
    .lede { max-width: 70ch; margin: 0; color: var(--muted); }
    .cards {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(240px, 1fr));
      gap: 1rem;
      margin: 2rem 0;
    }
    .card {
      display: block;
      padding: 1rem 1.25rem;
      border: 1px solid var(--border);
      border-radius: 12px;
      background: var(--panel);
      color: inherit;
      text-decoration: none;
    }
    .card:hover, .card:focus-visible {
      border-color: var(--accent);
      box-shadow: 0 0 0 3px var(--accent-soft);
      outline: none;
    }
    .card strong { display: block; margin-bottom: 0.2rem; color: var(--accent); font-size: 1.05rem; }
    .card span { color: var(--muted); font-size: 0.9rem; }
    .summary {
      padding: 1rem 1.25rem 1.5rem;
      border: 1px solid var(--border);
      border-radius: 12px;
      background: var(--panel);
      overflow-x: auto;
    }
    .summary h2 { margin: 1.5rem 0 0.5rem; font-size: 1.35rem; letter-spacing: -0.02em; }
    .summary h2:first-child { margin-top: 0.25rem; }
    table { width: 100%; margin-top: 0.75rem; border-collapse: collapse; font-size: 0.92rem; }
    th, td { padding: 0.45rem 0.65rem; border-bottom: 1px solid var(--border); text-align: left; }
    th { font-weight: 650; }
    th.right, td.right { text-align: right; font-variant-numeric: tabular-nums; }
    tbody tr:last-child td { border-bottom: 0; }
    code {
      padding: 0.12em 0.35em;
      border-radius: 4px;
      background: var(--code-bg);
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 0.9em;
    }
    footer { margin-top: 2rem; color: var(--muted); font-size: 0.9rem; }
    footer a { color: var(--accent); }
  </style>
</head>
<body>
  <main>
    <p class="eyebrow">DecisionForge</p>
    <h1>Unit-test coverage</h1>
    <p class="lede">
      Statement and branch coverage generated on every merge to <code>main</code>.
      Open the reports below to inspect individual files or packages.
    </p>
    <nav class="cards" aria-label="Coverage reports">
      <a class="card" href="go.html">
        <strong>Go coverage report</strong>
        <span>Browsable source view for Go packages and tools</span>
      </a>
      <a class="card" href="web/index.html">
        <strong>Front-end coverage report</strong>
        <span>Angular/Vitest HTML report with per-file breakdown</span>
      </a>
    </nav>
    <section class="summary" aria-label="Coverage summary">
${summaryHtml}    </section>
    <footer>
      <a href="../">Project page</a> ·
      <a href="../adr/">Architecture Decision Records</a> ·
      <a href="https://github.com/RomanKreisel/decision-forge">Source repository</a>
    </footer>
  </main>
</body>
</html>
`;

writeFileSync(path.join(outDir, 'index.html'), indexHtml, 'utf8');
process.stdout.write(`[coverage:site] wrote coverage site to ${path.relative(repoRoot, outDir)}\n`);
