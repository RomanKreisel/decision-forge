const { spawn, spawnSync } = require('node:child_process');
const crypto = require('node:crypto');
const fs = require('node:fs');
const net = require('node:net');
const path = require('node:path');
const { chromium } = require('playwright');

const repoRoot = path.resolve(__dirname, '..', '..', '..');
const bin = path.join(repoRoot, 'dfcli.exe');
const workDir = path.join(repoRoot, 'tmp', 'demo-video');
const projectDir = path.join(workDir, 'project');
const adrDir = path.join(projectDir, 'docs', 'adr');
const summariesDir = path.join(adrDir, '.summaries');
const framesDir = path.join(workDir, 'slideshow');
const fakeScripts = path.join(repoRoot, 'apps', 'e2e', 'demo', 'fixtures', 'chat-scripts');
const outFile = path.resolve(process.argv[2] ?? path.join(repoRoot, 'docs', 'assets', 'decision-forge-demo.png'));
const demoModel = 'openai/gpt-6-luna';
const demoModelHash = crypto.createHash('sha256').update(demoModel).digest('hex').slice(0, 8);
const mermaidId = 'cf9f0b90-b4bc-407c-af6d-fa9c275c8a1c';
const mermaidSlug = 'mermaid-diagrams-in-adr-markdown';
const markdownId = 'def41877-6837-4d16-b345-efc909742307';
const markdownSlug = 'markdown-source-with-live-preview';
const filesystemId = '5c8fcb7a-17bb-4aae-9ea2-7152e636a28f';
const filesystemSlug = 'filesystem-as-the-only-storage-and-configuration-source';
const WIDTH = 1200;
const HEIGHT = 675;
const BAR_HEIGHT = 8;
const STEP_MS = 400;
const MAX_BYTES = 2_500_000;

const corpus = [
  'mermaid-diagrams-in-adr-markdown',
  'markdown-source-with-live-preview',
  'static-adr-site-export',
  'browser-print-export',
  'structured-user-questions-for-ai-interviews',
  'immediate-agent-writes-with-an-app-owned-undo-journal',
  'filesystem-as-the-only-storage-and-configuration-source',
  'adr-structure-definition',
  'ai-as-a-gated-capability',
  'whole-document-semantic-retrieval-with-an-in-memory-index',
];

function log(...args) {
  console.log('[slideshow]', ...args);
}

function run(command, args, options = {}) {
  const result = spawnSync(command, args, {
    cwd: options.cwd ?? repoRoot,
    env: options.env ? { ...process.env, ...options.env } : process.env,
    encoding: 'utf8',
    timeout: 120_000,
  });
  if (result.error || result.status !== 0) {
    throw new Error(`${command} ${args.join(' ')} failed: ${result.error ?? ''}\n${result.stdout ?? ''}\n${result.stderr ?? ''}`);
  }
  return result;
}

function reservePort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.on('error', reject);
    server.listen(0, '127.0.0.1', () => {
      const { port } = server.address();
      server.close(() => resolve(port));
    });
  });
}

const sleep = ms => new Promise(resolve => setTimeout(resolve, ms));

async function waitForHealth(baseUrl, server, output) {
  const deadline = Date.now() + 30_000;
  while (Date.now() < deadline) {
    if (server.exitCode !== null) throw new Error(`dfcli web exited early (${server.exitCode})\n${output()}`);
    try {
      const response = await fetch(`${baseUrl}/api/health`);
      if (response.ok) return;
    } catch { /* not up yet */ }
    await sleep(200);
  }
  throw new Error(`dfcli web did not become healthy\n${output()}`);
}

function extractToken(output) {
  const matches = [...output.matchAll(/#bootstrap=([A-Za-z0-9_-]+)/g)];
  return matches.length === 0 ? null : matches[matches.length - 1][1];
}

async function waitForToken(output, timeoutMs = 15_000) {
  const deadline = Date.now() + timeoutMs;
  while (Date.now() < deadline) {
    const token = extractToken(output());
    if (token !== null) return token;
    await sleep(100);
  }
  throw new Error(`no bootstrap token\n${output()}`);
}

function sidecarPaths(adrFile) {
  const name = path.basename(adrFile);
  return {
    summary: path.join(summariesDir, `${name}.summary.openai-gpt-6-luna-${demoModelHash}.json`),
    preview: path.join(summariesDir, `${name}.preview.openai-gpt-6-luna-${demoModelHash}.json`),
  };
}

function writeDemoSidecars(adrFile, summary, preview, labels = ['filesystem', 'local-first', 'configuration', 'markdown', 'storage']) {
  const bytes = fs.readFileSync(adrFile);
  const sha256 = crypto.createHash('sha256').update(bytes).digest('hex');
  const paths = sidecarPaths(adrFile);
  fs.mkdirSync(summariesDir, { recursive: true });
  fs.writeFileSync(paths.summary, `${JSON.stringify({
    schemaVersion: 1,
    model: demoModel,
    sha256,
    generatedAt: new Date().toISOString(),
    summary,
    labels,
  }, null, 2)}\n`, 'utf8');
  fs.writeFileSync(paths.preview, `${JSON.stringify({
    schemaVersion: 1,
    model: demoModel,
    sha256,
    generatedAt: new Date().toISOString(),
    preview,
  }, null, 2)}\n`, 'utf8');
}

function seedProject() {
  fs.rmSync(projectDir, { recursive: true, force: true });
  fs.mkdirSync(projectDir, { recursive: true });
  run(bin, ['init'], { cwd: projectDir });
  fs.mkdirSync(summariesDir, { recursive: true });

  for (const name of corpus) {
    const file = fs.readdirSync(path.join(repoRoot, 'docs', 'adr')).find(entry => entry.startsWith(`${name}_`) && entry.endsWith('.md'));
    if (!file) throw new Error(`missing ADR ${name}`);
    fs.copyFileSync(path.join(repoRoot, 'docs', 'adr', file), path.join(adrDir, file));
    const oldSummary = `${file}.summary.deepseek-deepseek-v4-1-flash-1017-caf1ef1f.json`;
    const oldPreview = `${file}.preview.deepseek-deepseek-v4-1-flash-1017-caf1ef1f.json`;
    for (const [oldName, kind] of [[oldSummary, 'summary'], [oldPreview, 'preview']]) {
      const sourceSidecar = path.join(repoRoot, 'docs', 'adr', '.summaries', oldName);
      if (!fs.existsSync(sourceSidecar)) continue;
      const data = JSON.parse(fs.readFileSync(sourceSidecar, 'utf8'));
      data.model = demoModel;
      const newName = `${file}.${kind}.openai-gpt-6-luna-${demoModelHash}.json`;
      fs.writeFileSync(path.join(summariesDir, newName), `${JSON.stringify(data, null, 2)}\n`, 'utf8');
    }
  }
  log(`seeded ${corpus.length} ADRs in ${projectDir}`);
}

async function createContext(browser, cookieName, cookieValue, baseUrl) {
  const context = await browser.newContext({
    viewport: { width: WIDTH, height: HEIGHT },
    deviceScaleFactor: 1,
    locale: 'en-US',
    colorScheme: 'light',
    reducedMotion: 'no-preference',
  });
  await context.addInitScript(() => {
    try { sessionStorage.setItem('df.intro.seen', '1'); } catch { /* ignore */ }
  });
  await context.addCookies([{ name: cookieName, value: cookieValue, url: baseUrl, httpOnly: true, sameSite: 'Strict' }]);
  return context;
}

async function goto(page, baseUrl, route) {
  await page.goto(baseUrl + route, { waitUntil: 'load' });
  await page.evaluate(() => document.fonts.ready).catch(() => {});
}

function escapeHtml(text) {
  return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
}

function stripAnsi(text) {
  return text.replace(/\x1b\[[0-9;]*m/g, '');
}

function terminalHtml(blocks) {
  const lines = blocks.flatMap(block => [
    `<div class="line cmd"><span class="prompt">$</span> ${escapeHtml(block.cmd)}</div>`,
    ...stripAnsi(block.out).trimEnd().split('\n').map(line => `<div class="line">${escapeHtml(line)}</div>`),
    '<div class="line gap"></div>',
  ]);
  return `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>
    :root { color-scheme: dark; }
    * { box-sizing: border-box; }
    html, body { margin: 0; width: 100%; height: 100%; }
    body { background: #121719; color: #d6dde0; font-family: "Cascadia Mono", Consolas, "Courier New", monospace; padding: 0 0 76px; display: flex; align-items: center; justify-content: center; }
    .card { width: ${WIDTH}px; height: ${HEIGHT}px; display: flex; flex-direction: column; }
    .bar { height: 46px; flex: none; display: flex; align-items: center; gap: 8px; padding: 0 22px; border-bottom: 1px solid #2b363a; background: #161d20; }
    .dot { width: 11px; height: 11px; border-radius: 50%; background: #344247; }
    .title { margin-left: 10px; font: 400 14px/1 "Segoe UI", system-ui, sans-serif; color: #9ba7aa; letter-spacing: .02em; }
    .term { flex: 1; padding: 26px 34px; overflow: hidden; font-size: 17px; line-height: 1.52; }
    .line { white-space: pre; }
    .cmd { color: #f4f1ea; }
    .prompt { color: #e8a87c; }
    .gap { height: 17px; }
  </style></head><body><div class="card"><div class="bar"><span class="dot"></span><span class="dot"></span><span class="dot"></span><span class="title">dfcli — decision-forge</span></div><div class="term">${lines.join('')}</div></div></body></html>`;
}

function captionHtml(imageFile, caption) {
  const image = `data:image/png;base64,${fs.readFileSync(imageFile).toString('base64')}`;
  return `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>
    :root { color-scheme: dark; }
    * { box-sizing: border-box; }
    html, body { margin: 0; width: 100%; height: 100%; overflow: hidden; background: #121719; }
    .shot { display: block; width: 100%; height: 100%; object-fit: cover; }
    .caption { position: absolute; left: 24px; bottom: 22px; max-width: calc(100% - 48px); padding: 10px 18px; border-radius: 10px; background: #e8a87c; color: #121719; font: 600 20px/1.25 "Segoe UI", system-ui, sans-serif; letter-spacing: .01em; box-shadow: 0 10px 24px rgba(0, 0, 0, .35), 0 0 0 1px rgba(18, 23, 25, .25); }
    .progress { position: absolute; left: 0; right: 0; bottom: 0; height: ${BAR_HEIGHT}px; background: rgba(18, 23, 25, .6); }
    .progress i { display: block; width: 0; height: 100%; background: #e8a87c; }
  </style></head><body><img class="shot" src="${image}" alt=""><div class="caption">${escapeHtml(caption)}</div><div class="progress"><i></i></div></body></html>`;
}

const CRC_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    table[n] = c >>> 0;
  }
  return table;
})();

function crc32(buf) {
  let crc = 0xffffffff;
  for (let i = 0; i < buf.length; i++) crc = CRC_TABLE[(crc ^ buf[i]) & 0xff] ^ (crc >>> 8);
  return (crc ^ 0xffffffff) >>> 0;
}

function chunk(type, data) {
  const length = Buffer.alloc(4);
  length.writeUInt32BE(data.length);
  const typeBytes = Buffer.from(type, 'ascii');
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(Buffer.concat([typeBytes, data])));
  return Buffer.concat([length, typeBytes, data, crc]);
}

function parsePng(file) {
  const bytes = fs.readFileSync(file);
  if (!bytes.subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]))) {
    throw new Error(`${file} is not a PNG`);
  }
  const ihdr = [];
  const idat = [];
  for (let offset = 8; offset < bytes.length;) {
    const length = bytes.readUInt32BE(offset);
    const type = bytes.toString('ascii', offset + 4, offset + 8);
    const data = bytes.subarray(offset + 8, offset + 8 + length);
    if (type === 'IHDR') ihdr.push(data);
    if (type === 'IDAT') idat.push(data);
    if (type === 'IEND') return { ihdr: ihdr[0], idat, width: ihdr[0].readUInt32BE(0), height: ihdr[0].readUInt32BE(4) };
    offset += 12 + length;
  }
  throw new Error(`${file} has no IEND chunk`);
}

// APNG frames reuse each screenshot's PNG IDAT stream as-is: same bit depth
// and color type, no pixel decoding or re-encoding needed. Frames after the
// first may cover a sub-rectangle (x, y) for cheap progress-bar updates.
function encodeApng(frames) {
  if (frames.length === 0) throw new Error('no frames');
  const first = parsePng(frames[0].file);
  if (first.width !== WIDTH || first.height !== HEIGHT) {
    throw new Error(`${frames[0].file} is ${first.width}x${first.height}, expected ${WIDTH}x${HEIGHT}`);
  }
  const signature = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
  const parts = [signature, chunk('IHDR', first.ihdr)];
  const actl = Buffer.alloc(8);
  actl.writeUInt32BE(frames.length, 0);
  actl.writeUInt32BE(0, 4);
  parts.push(chunk('acTL', actl));
  let sequence = 0;
  const fctl = (width, height, x, y, delayMs) => {
    const data = Buffer.alloc(26);
    data.writeUInt32BE(sequence++, 0);
    data.writeUInt32BE(width, 4);
    data.writeUInt32BE(height, 8);
    data.writeUInt32BE(x, 12);
    data.writeUInt32BE(y, 16);
    data.writeUInt16BE(delayMs, 20);
    data.writeUInt16BE(1000, 22);
    data[24] = 0; // dispose_op: none
    data[25] = 0; // blend_op: source
    return data;
  };
  frames.forEach((frame, index) => {
    const png = parsePng(frame.file);
    if (!png.ihdr.subarray(8, 13).equals(first.ihdr.subarray(8, 13))) {
      throw new Error(`${frame.file} does not match the first frame's bit depth or color type`);
    }
    const x = frame.x ?? 0;
    const y = frame.y ?? 0;
    if (x + png.width > first.width || y + png.height > first.height) {
      throw new Error(`${frame.file} at ${x},${y} (${png.width}x${png.height}) exceeds the ${first.width}x${first.height} canvas`);
    }
    parts.push(chunk('fcTL', fctl(png.width, png.height, x, y, Math.round(frame.delayMs))));
    for (const data of png.idat) {
      if (index === 0) {
        parts.push(chunk('IDAT', data));
      } else {
        const seq = Buffer.alloc(4);
        seq.writeUInt32BE(sequence++);
        parts.push(chunk('fdAT', Buffer.concat([seq, data])));
      }
    }
  });
  parts.push(chunk('IEND', Buffer.alloc(0)));
  return Buffer.concat(parts);
}

function checkApng(file, expectedFrames) {
  const bytes = fs.readFileSync(file);
  const signature = bytes.subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]));
  if (!signature) throw new Error(`${file} is not a PNG/APNG`);
  const width = bytes.readUInt32BE(16);
  const height = bytes.readUInt32BE(20);
  let frames = 0;
  for (let offset = 8; offset < bytes.length;) {
    const length = bytes.readUInt32BE(offset);
    const type = bytes.toString('ascii', offset + 4, offset + 8);
    if (type === 'acTL') frames = bytes.readUInt32BE(offset + 8);
    if (type === 'IEND') break;
    offset += 12 + length;
  }
  if (width !== WIDTH || height !== HEIGHT) throw new Error(`${file} is ${width}x${height}, expected ${WIDTH}x${HEIGHT}`);
  if (frames !== expectedFrames) throw new Error(`${file} has ${frames} APNG frames, expected ${expectedFrames}`);
  if (bytes.length > MAX_BYTES) throw new Error(`${file} is ${bytes.length} bytes, over the ${MAX_BYTES} byte README budget`);
  return bytes.length;
}

async function main() {
  fs.mkdirSync(framesDir, { recursive: true });
  fs.mkdirSync(path.dirname(outFile), { recursive: true });
  seedProject();

  const filesystemEntry = fs.readdirSync(adrDir).find(name => name.startsWith('filesystem-as-the-only-storage-and-configuration-source_'));
  if (!filesystemEntry) throw new Error('filesystem ADR not seeded');
  writeDemoSidecars(
    path.join(adrDir, filesystemEntry),
    'All durable state lives in project files: ADRs, templates, and configuration are plain Markdown or YAML, while embeddings and summaries are disposable sidecars. This keeps the corpus portable, diffable, and usable without a database.',
    'DecisionForge keeps the corpus and its configuration on the filesystem so the user owns ordinary, versioned files. Embedding vectors and AI summaries are disposable hidden sidecars, never a second source of truth. A database would add a migration surface and make the tool the owner of the data, which the project explicitly avoids.',
  );

  const raw = {};
  const shot = async (page, name) => {
    const file = path.join(framesDir, `${name}-raw.png`);
    await page.screenshot({ path: file });
    raw[name] = file;
    log(`captured ${name}`);
  };

  // CLI terminal card from real output of the seeded demo project.
  const listOut = run(bin, ['adr', 'list'], { cwd: projectDir }).stdout;
  const searchOut = run(bin, ['adr', 'search', 'mermaid'], { cwd: projectDir }).stdout;
  const terminalBrowser = await chromium.launch({ headless: true });
  const terminalPage = await terminalBrowser.newPage({ viewport: { width: WIDTH, height: HEIGHT }, deviceScaleFactor: 1 });
  await terminalPage.setContent(terminalHtml([
    { cmd: 'dfcli adr list', out: listOut },
    { cmd: 'dfcli adr search "mermaid"', out: searchOut },
  ]));
  await terminalPage.evaluate(() => document.fonts.ready).catch(() => {});
  const overflow = await terminalPage.evaluate(() => {
    const term = document.querySelector('.term');
    return term.scrollHeight - term.clientHeight;
  });
  if (overflow > 0) throw new Error(`terminal scene overflows by ${overflow}px`);
  await shot(terminalPage, 'cli');
  await terminalBrowser.close();

  const port = await reservePort();
  const baseUrl = `http://127.0.0.1:${port}`;
  let output = '';
  const server = spawn(bin, ['web', '--no-browser', '-p', String(port)], {
    cwd: projectDir,
    env: { ...process.env, DF_SECRET_STORE: 'memory', DF_FAKE_SCRIPTS: fakeScripts },
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  server.stdout.on('data', chunk => { output += String(chunk); });
  server.stderr.on('data', chunk => { output += String(chunk); });
  const getOutput = () => output;

  let browser;
  try {
    await waitForHealth(baseUrl, server, getOutput);
    const token = await waitForToken(getOutput);
    const bootstrap = await fetch(`${baseUrl}/api/auth/bootstrap`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ token }),
    });
    if (!bootstrap.ok) throw new Error(`bootstrap failed: ${bootstrap.status}`);
    const setCookie = bootstrap.headers.get('set-cookie');
    if (!setCookie) throw new Error('bootstrap returned no cookie');
    const [cookieName, cookieValue] = setCookie.split(';')[0].split('=');

    const api = async (pathAndQuery, init = {}) => {
      const headers = new Headers(init.headers);
      headers.set('Cookie', `${cookieName}=${cookieValue}`);
      const response = await fetch(baseUrl + pathAndQuery, { ...init, headers });
      const text = await response.text();
      let body;
      try { body = text ? JSON.parse(text) : undefined; } catch { body = undefined; }
      return { status: response.status, etag: response.headers.get('etag') ?? '', body, text };
    };

    const cfg = await api('/api/config');
    if (cfg.status !== 200) throw new Error(`config failed: ${cfg.status} ${cfg.text}`);
    const updated = await api('/api/config', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', 'If-Match': cfg.etag },
      body: JSON.stringify({
        adrDir: cfg.body.adrDir,
        aiProvider: 'fake',
        aiOpencodePlan: 'go',
        templates: cfg.body.templates ?? [],
        aiEnabled: true,
        aiEmbeddingModel: 'openai/text-embedding-3-small',
        aiChatModel: demoModel,
        aiSummaryModel: demoModel,
        aiSearchModel: demoModel,
        aiSearchPrompt: 'DF_DEMO_RERANK',
        aiSearchAnswerPrompt: 'DF_DEMO_ANSWER',
        aiChatSystemPrompt: cfg.body.aiChatSystemPrompt,
        aiCostCapUsd: 0.5,
        aiRunTimeoutSeconds: 1800,
        aiWebSearchProvider: 'wikipedia',
        aiAutoKeepOldestChanges: true,
        modelValidation: 'changed',
      }),
    });
    if (updated.status !== 200) throw new Error(`config update failed: ${updated.status} ${updated.text}`);
    const key = await api('/api/config/ai-key', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ apiKey: 'demo-key' }),
    });
    if (key.status !== 200) throw new Error(`key failed: ${key.status} ${key.text}`);
    const ui = await api('/api/ui-state', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        theme: 'light', language: 'en', editorMode: 'markdown', editorTab: 'write',
        chatMode: 'edit', adrPreviewCollapsed: false, searchAnswerCollapsed: false,
      }),
    });
    if (ui.status !== 200) throw new Error(`ui state failed: ${ui.status} ${ui.text}`);

    browser = await chromium.launch({ headless: true });
    const context = await createContext(browser, cookieName, cookieValue, baseUrl);
    const page = await context.newPage();

    await goto(page, baseUrl, '/');
    await page.locator('.adr-row').first().waitFor({ state: 'visible', timeout: 30_000 });
    await page.waitForFunction(() => document.querySelectorAll('.adr-row').length >= 10, null, { timeout: 30_000 });
    await page.waitForTimeout(800);
    await shot(page, 'adr-list');

    await goto(page, baseUrl, `/adrs/${mermaidId}_${mermaidSlug}`);
    await page.locator('h1').first().waitFor({ state: 'visible', timeout: 30_000 });
    const diagram = page.locator('figure.df-mermaid svg').first();
    await diagram.waitFor({ state: 'visible', timeout: 30_000 });
    await diagram.scrollIntoViewIfNeeded();
    await page.waitForTimeout(500);
    await shot(page, 'mermaid');

    await goto(page, baseUrl, `/adrs/${markdownId}_${markdownSlug}/edit`);
    await page.locator('[data-testid="editor-markdown"][data-editor-ready="true"]').waitFor({ state: 'visible', timeout: 30_000 });
    await page.getByTestId('editor-preview').waitFor({ state: 'visible', timeout: 30_000 });
    await page.locator('[data-testid="editor-preview"] h2').first().waitFor({ state: 'visible', timeout: 30_000 });
    await page.waitForTimeout(600);
    await shot(page, 'editor');

    await goto(page, baseUrl, '/');
    await page.locator('.adr-row').first().waitFor({ state: 'visible', timeout: 30_000 });
    await page.getByTestId('search-input').fill('Why does DecisionForge use the filesystem as the only source of truth?');
    await page.getByTestId('list-search-mode-ai').click();
    await page.getByTestId('search-input').press('Enter');
    await page.getByTestId('search-answer').waitFor({ state: 'visible', timeout: 30_000 });
    await page.waitForTimeout(700);
    await shot(page, 'ai-search');
    await context.close();

    const reviewContext = await createContext(browser, cookieName, cookieValue, baseUrl);
    const reviewPage = await reviewContext.newPage();
    await goto(reviewPage, baseUrl, '/');
    await reviewPage.locator('.adr-row').first().waitFor({ state: 'visible', timeout: 30_000 });
    await reviewPage.getByTestId('header-chat').click();
    await reviewPage.getByTestId('chat-drawer').waitFor({ state: 'visible', timeout: 10_000 });
    await reviewPage.getByTestId('chat-input').fill('Draft an ADR for an in-memory HTTP response cache.');
    await reviewPage.getByTestId('chat-send').click();

    const card = reviewPage.getByTestId('chat-ask-user');
    await card.waitFor({ state: 'visible', timeout: 30_000 });
    await reviewPage.getByTestId('chat-ask-user-option-0').click();
    await reviewPage.getByTestId('chat-ask-user-text').fill('We see many reads on a small set of objects that change infrequently.');
    await reviewPage.getByTestId('chat-ask-user-submit').click();

    // Wait for the second question's text; the card from question one stays visible while the answer posts.
    await reviewPage.getByTestId('chat-ask-user-question').filter({ hasText: 'What rules out Redis?' }).waitFor({ state: 'visible', timeout: 30_000 });
    await reviewPage.getByTestId('chat-ask-user-option-0').click();
    await reviewPage.getByTestId('chat-ask-user-submit').click();
    await card.waitFor({ state: 'detached', timeout: 30_000 });
    await reviewPage.getByText('I drafted the ADR and added it to the change journal.').waitFor({ state: 'visible', timeout: 30_000 });

    let cleared = await api('/api/ai/chat/history', { method: 'DELETE' });
    for (let attempt = 0; attempt < 20 && cleared.status === 409; attempt++) {
      await sleep(250);
      cleared = await api('/api/ai/chat/history', { method: 'DELETE' });
    }
    if (cleared.status >= 400) throw new Error(`clear chat failed: ${cleared.status} ${cleared.text}`);

    await goto(reviewPage, baseUrl, '/');
    await reviewPage.locator('.adr-row').first().waitFor({ state: 'visible', timeout: 30_000 });
    await reviewPage.getByTestId('header-chat').click();
    await reviewPage.getByTestId('chat-drawer').waitFor({ state: 'visible', timeout: 10_000 });
    await reviewPage.getByTestId('chat-input').fill('Please tighten the consequences of the cache decision.');
    await reviewPage.getByTestId('chat-send').click();
    await reviewPage.getByText('I tightened the consequences and recorded the change for review.').waitFor({ state: 'visible', timeout: 30_000 });

    await reviewPage.locator('[data-testid="header-changes"]').click();
    await reviewPage.waitForURL(/\/changes/, { timeout: 15_000 });
    await reviewPage.getByTestId('changes-page').waitFor({ state: 'visible', timeout: 30_000 });
    await reviewPage.getByTestId('changes-detail').waitFor({ state: 'visible', timeout: 30_000 });
    await reviewPage.locator('[data-testid^="changes-block-diff-"]').first().waitFor({ state: 'visible', timeout: 30_000 });
    await reviewPage.getByTestId('chat-drawer').waitFor({ state: 'visible', timeout: 10_000 });
    await reviewPage.waitForTimeout(600);
    await shot(reviewPage, 'ai-changes-chat');
    await reviewContext.close();

    const scenes = [
      { raw: 'adr-list', caption: 'Browse and filter decisions', durationMs: 8400 },
      { raw: 'ai-search', caption: 'Ask in your own words — grounded answers with citations', durationMs: 8400 },
      { raw: 'cli', caption: 'dfcli — list and search from your terminal', durationMs: 8400 },
      { raw: 'editor', caption: 'Edit by hand — or ask the agent to do it', durationMs: 8400 },
      { raw: 'ai-changes-chat', caption: 'Review every AI edit, next to the chat that made it', durationMs: 8400 },
      { raw: 'mermaid', caption: 'Mermaid diagrams stay in Markdown', durationMs: 9600 },
    ];

    const captionPage = await browser.newPage({ viewport: { width: WIDTH, height: HEIGHT }, deviceScaleFactor: 1 });
    const frames = [];
    const setProgress = fraction => captionPage.evaluate(value => {
      document.querySelector('.progress i').style.width = `${Math.round(value * 100)}%`;
    }, fraction);
    for (const scene of scenes) {
      await captionPage.setContent(captionHtml(raw[scene.raw], scene.caption));
      await captionPage.evaluate(() => document.fonts.ready).catch(() => {});
      const steps = Math.round(scene.durationMs / STEP_MS) - 1;
      const stepMs = Math.round(scene.durationMs / (steps + 1));
      // Each slide's bar starts empty and fills to 100% over its own duration.
      await setProgress(0);
      const file = path.join(framesDir, `${scene.raw}-frame.png`);
      await captionPage.screenshot({ path: file });
      frames.push({ file, delayMs: stepMs });
      for (let step = 1; step <= steps; step++) {
        await setProgress(step / steps);
        const barFile = path.join(framesDir, `${scene.raw}-bar-${step}.png`);
        await captionPage.screenshot({ path: barFile, clip: { x: 0, y: HEIGHT - BAR_HEIGHT, width: WIDTH, height: BAR_HEIGHT } });
        frames.push({ file: barFile, delayMs: stepMs, x: 0, y: HEIGHT - BAR_HEIGHT });
      }
    }
    await captionPage.close();

    fs.writeFileSync(outFile, encodeApng(frames));
    const bytes = checkApng(outFile, frames.length);
    log(`wrote ${outFile} (${frames.length} scenes, ${(bytes / 1024).toFixed(0)} KiB)`);
  } finally {
    await browser?.close().catch(() => {});
    if (server.exitCode === null) {
      server.kill();
      await new Promise(resolve => server.once('exit', resolve));
    }
  }
}

main().catch(error => {
  console.error(error);
  process.exit(1);
});
