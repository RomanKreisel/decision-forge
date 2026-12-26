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
const shotsDir = path.join(workDir, 'raw');
const fakeScripts = path.join(repoRoot, 'apps', 'e2e', 'demo', 'fixtures', 'chat-scripts');
const demoModel = 'openai/gpt-6-luna';
const demoModelHash = crypto.createHash('sha256').update(demoModel).digest('hex').slice(0, 8);
const createdId = '4c07b931-5e16-4b09-9ab4-d588abcec68d';
const createdSlug = 'use-an-in-memory-http-response-cache-instead-of-redis';
const mermaidSlug = 'mermaid-diagrams-in-adr-markdown';
const filesystemId = '5c8fcb7a-17bb-4aae-9ea2-7152e636a28f';
const filesystemSlug = 'filesystem-as-the-only-storage-and-configuration-source';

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
  console.log('[record]', ...args);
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
    summary: path.join(adrDir, '.summaries', `${name}.summary.openai-gpt-6-luna-${demoModelHash}.json`),
    preview: path.join(adrDir, '.summaries', `${name}.preview.openai-gpt-6-luna-${demoModelHash}.json`),
  };
}

function writeDemoSidecars(adrFile, summary, preview, labels = ['onboarding', 'architecture-digest', 'static-site', 'diagrams', 'documentation']) {
  const bytes = fs.readFileSync(adrFile);
  const sha256 = crypto.createHash('sha256').update(bytes).digest('hex');
  const paths = sidecarPaths(adrFile);
  fs.mkdirSync(path.dirname(paths.summary), { recursive: true });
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

function createdAdrFile() {
  const entry = fs.readdirSync(adrDir).find(name => name.endsWith(`_${createdId}.md`));
  if (!entry) throw new Error(`created ADR file ${createdId} not found`);
  return path.join(adrDir, entry);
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
  log(`seeded ${corpus.length} ADRs`);
}

function logoSrc() {
  const bytes = fs.readFileSync(path.join(repoRoot, 'docs', 'assets', 'decision-forge.png'));
  return `data:image/png;base64,${bytes.toString('base64')}`;
}

function introHtml() {
  const logo = logoSrc();
  return `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>
    :root { color-scheme: light; }
    * { box-sizing: border-box; }
    html,body { margin:0; width:100%; height:100%; }
    body { background:#f6f4ef; color:#1e2528; display:flex; align-items:center; justify-content:center; font-family:"Segoe UI",system-ui,sans-serif; }
    .card { text-align:center; opacity:0; transform:translateY(8px); animation: cardIn 1.1s cubic-bezier(.2,.7,.2,1) .05s forwards; }
    .logo { width:172px; height:172px; display:block; margin:0 auto 26px; filter:drop-shadow(0 18px 30px rgba(30,37,40,.14)); opacity:0; transform:scale(.94); animation: logoIn 1.25s cubic-bezier(.2,.7,.2,1) forwards; }
    .name { font:600 54px/1.05 Georgia,"Times New Roman",serif; letter-spacing:-.02em; }
    .tagline { margin-top:14px; font:400 22px/1.3 "Segoe UI",system-ui,sans-serif; color:#687076; letter-spacing:.01em; opacity:0; animation: textIn .8s ease .55s forwards; }
    @keyframes logoIn { to { opacity:1; transform:scale(1); } }
    @keyframes cardIn { to { opacity:1; transform:translateY(0); } }
    @keyframes textIn { to { opacity:1; } }
  </style></head><body><div class="card"><img class="logo" src="${logo}" alt=""><div class="name">DecisionForge</div><div class="tagline">The reasoning behind your architecture.</div></div></body></html>`;
}

function taglineHtml() {
  const logo = logoSrc();
  return `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>
    :root { color-scheme: light; }
    * { box-sizing: border-box; }
    html,body { margin:0; width:100%; height:100%; }
    body { background:#f6f4ef; color:#1e2528; display:flex; align-items:center; justify-content:center; font-family:"Segoe UI",system-ui,sans-serif; }
    .card { text-align:center; opacity:0; animation: cardIn .9s ease .05s forwards; }
    .logo { width:172px; height:172px; display:block; margin:0 auto 26px; filter:drop-shadow(0 18px 30px rgba(30,37,40,.14)); }
    .name { font:600 54px/1.05 Georgia,"Times New Roman",serif; letter-spacing:-.02em; }
    .tagline { margin-top:16px; font:400 24px/1.35 "Segoe UI",system-ui,sans-serif; color:#3f4a4f; }
    .credit { margin-top:34px; font:400 12px/1.4 "Segoe UI",system-ui,sans-serif; color:#8a9296; letter-spacing:.02em; }
    @keyframes cardIn { to { opacity:1; } }
  </style></head><body><div class="card"><img class="logo" src="${logo}" alt=""><div class="name">DecisionForge</div><div class="tagline">Architecture memory, built in.</div><div class="credit">Music: “Pleasant Porridge” by Kevin MacLeod (incompetech.com), CC BY 4.0</div></div></body></html>`;
}

function closeHighlights() {
  const file = path.join(workDir, 'audio', '08-more.words.json');
  if (!fs.existsSync(file)) throw new Error(`missing close word timings ${file}; run tts.cjs first`);
  const words = JSON.parse(fs.readFileSync(file, 'utf8'));
  const find = (text, from = 0) => {
    const target = text.replace(/[^a-z0-9]/gi, '').toLowerCase();
    for (let i = from; i < words.length; i++) {
      if (words[i].text.replace(/[^a-z0-9]/gi, '').toLowerCase() === target) return i;
    }
    return -1;
  };
  const linting = find('Linting');
  const multiple = find('multiple');
  const windows = find('Windows');
  const cli = find('CLI');
  if ([linting, multiple, windows, cli].some(index => index < 0)) {
    throw new Error('close word timings do not contain the expected callouts');
  }
  const at = index => words[index].startMs / 1000 + 0.15;
  const last = words[words.length - 1];
  const end = last.startMs / 1000 + last.durationMs / 1000 + 0.55;
  return [
    { keys: ['linting'], at: at(linting), end: at(multiple) },
    { keys: ['providers', 'keys'], at: at(multiple), end: at(windows - 1) },
    { keys: ['launcher'], at: at(windows - 1), end: at(cli - 1) },
    { keys: ['cli'], at: at(cli - 1), end },
  ];
}

function applyHighlights(steps) {
  const tiles = Array.from(document.querySelectorAll('.tile'));
  const apply = keys => {
    document.body.classList.add('focused');
    tiles.forEach(tile => tile.classList.toggle('active', keys.indexOf(tile.dataset.key) !== -1));
  };
  steps.forEach(step => setTimeout(() => apply(step.keys), step.at * 1000));
  const last = steps[steps.length - 1];
  setTimeout(() => {
    document.body.classList.remove('focused');
    tiles.forEach(tile => tile.classList.remove('active'));
  }, last.end * 1000);
}

function moreHtml() {
  const tiles = [
    ['linting', 'Linting in CI', 'Broken links fail the build'],
    ['git', 'Git-friendly', 'Transient summaries stay gitignored'],
    ['prompts', 'Custom system prompts', 'Interview · Search · Summary'],
    ['links', 'Stable links', 'References survive renames'],
    ['labels', 'AI labels', 'Summaries and tags, cached'],
    ['providers', 'Multiple AI providers', 'OpenRouter · OpenCode'],
    ['keys', 'Per-project API keys', 'Optional, bring your own key'],
    ['launcher', 'Windows launcher', 'Start the local app from the tray'],
    ['mermaid', 'Mermaid diagrams', 'Diagrams stay in Markdown'],
    ['cli', 'CLI for the nerds', 'dfcli'],
  ];
  const tileHtml = tiles.map(([key, title, sub], i) => `
    <article class="tile" data-key="${key}" style="animation-delay:${0.15 + i * 0.04}s">
      <strong>${title}</strong>
      <span>${sub}</span>
    </article>`).join('');
  const highlights = closeHighlights();
  const script = `<script>(${applyHighlights.toString()})(${JSON.stringify(highlights)});</script>`;
  return `<!doctype html><html lang="en"><head><meta charset="utf-8"><style>
    :root { --bg:#121719; --fg:#f4f1ea; --muted:#9ba7aa; --accent:#e8a87c; --line:#2b363a; }
    * { box-sizing: border-box; }
    html,body { margin:0; width:100%; height:100%; }
    body { background:radial-gradient(1200px 700px at 50% 0%, #1b2529 0%, var(--bg) 62%); color:var(--fg); font-family:"Segoe UI",system-ui,sans-serif; display:flex; align-items:center; justify-content:center; }
    main { width:1680px; }
    h1 { margin:0 0 38px; font:600 46px/1.1 Georgia,"Times New Roman",serif; letter-spacing:-.01em; opacity:0; animation: in .7s ease .15s forwards; }
    h1 span { color:var(--accent); }
    .grid { display:grid; grid-template-columns:repeat(5, 1fr); gap:16px; }
    .tile { min-height:150px; border:1px solid var(--line); border-radius:18px; padding:28px 26px; background:rgba(255,255,255,.025); display:flex; flex-direction:column; justify-content:center; gap:10px; opacity:0; transform:translateY(14px); animation: in .55s cubic-bezier(.2,.7,.2,1) forwards; transition: filter .4s ease, border-color .4s ease, background .4s ease, box-shadow .4s ease; }
    strong { display:block; font-size:21px; line-height:1.22; letter-spacing:-.01em; }
    .tile span:last-child { color:var(--muted); font-size:14px; line-height:1.35; }
    body.focused .tile:not(.active) { filter:brightness(.55) saturate(.65); }
    .tile.active { border-color:rgba(232,168,124,.9); background:rgba(232,168,124,.10); box-shadow:0 0 0 1px rgba(232,168,124,.25), 0 18px 44px rgba(0,0,0,.30); }
    @keyframes in { to { opacity:1; transform:translateY(0); } }
  </style></head><body><main><h1>And there is <span>more.</span></h1><div class="grid">${tileHtml}</div></main>${script}</body></html>`;
}

async function main() {
  fs.mkdirSync(workDir, { recursive: true });
  fs.rmSync(shotsDir, { recursive: true, force: true });
  fs.mkdirSync(shotsDir, { recursive: true });
  seedProject();

  const filesystemEntry = fs.readdirSync(adrDir).find(name => name.startsWith('filesystem-as-the-only-storage-and-configuration-source_'));
  if (!filesystemEntry) throw new Error('filesystem ADR not seeded');
  writeDemoSidecars(
    path.join(adrDir, filesystemEntry),
    'All durable state lives in project files: ADRs, templates, and configuration are plain Markdown or YAML, while embeddings and summaries are disposable sidecars. This keeps the corpus portable, diffable, and usable without a database.',
    'DecisionForge keeps the corpus and its configuration on the filesystem so the user owns ordinary, versioned files. Embedding vectors and AI summaries are disposable hidden sidecars, never a second source of truth. A database would add a migration surface and make the tool the owner of the data, which the project explicitly avoids.',
    ['filesystem', 'local-first', 'configuration', 'markdown', 'storage'],
  );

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
    const context = await browser.newContext({
      viewport: { width: 1920, height: 1080 },
      locale: 'en-US',
      colorScheme: 'light',
      reducedMotion: 'no-preference',
      recordVideo: {
        dir: shotsDir,
        size: { width: 1920, height: 1080 },
        fps: 25,
        showActions: {
          duration: 650,
          cursor: 'pointer',
          position: 'top-right',
          style: {
            title: 'display:none',
            highlight: 'outline: 2px solid rgba(37,99,235,.65); outline-offset: 2px; border-radius: 6px; background: rgba(37,99,235,.07);',
          },
        },
      },
    });
    await context.addInitScript(() => {
      try { sessionStorage.setItem('df.intro.seen', '1'); } catch { /* ignore */ }
    });
    await context.addCookies([{ name: cookieName, value: cookieValue, url: baseUrl, httpOnly: true, sameSite: 'Strict' }]);

    const timings = {};
    async function shot(name, fn) {
      const page = await context.newPage();
      const started = Date.now();
      const marks = {};
      const mark = key => { marks[key] = Date.now() - started; };
      try {
        await fn(page, mark);
        await page.waitForTimeout(400);
      } finally {
        const video = page.video();
        await page.close();
        if (video) await video.saveAs(path.join(shotsDir, `${name}.webm`));
        timings[name] = { started, marks, endMs: Date.now() - started };
        log(`${name} recorded (${((Date.now() - started) / 1000).toFixed(1)}s)`);
      }
    }

    async function goto(page, route) {
      await page.goto(baseUrl + route, { waitUntil: 'load' });
      await page.evaluate(() => document.fonts.ready).catch(() => {});
    }

    // HTML cards first; they do not touch the app.
    await shot('intro', async page => {
      await page.setContent(introHtml(), { waitUntil: 'load' });
      await page.waitForTimeout(6200);
    });
    await shot('more', async page => {
      await page.setContent(moreHtml(), { waitUntil: 'load' });
      await page.waitForTimeout(16_000);
    });
    await shot('tagline', async page => {
      await page.setContent(taglineHtml(), { waitUntil: 'load' });
      await page.waitForTimeout(9500);
    });

    await shot('hook', async (page, mark) => {
      await goto(page, '/');
      await page.locator('.adr-row').first().waitFor({ state: 'visible', timeout: 30_000 });
      mark('ready');
      await page.mouse.move(960, 540);
      await page.waitForTimeout(8500);
    });

    await shot('foundation', async (page, mark) => {
      await goto(page, `/adrs/cf9f0b90-b4bc-407c-af6d-fa9c275c8a1c_${mermaidSlug}/edit`);
      await page.locator('[data-testid="editor-markdown"] .cm-content').waitFor({ state: 'visible', timeout: 30_000 });
      await page.getByTestId('editor-markdown').locator('.cm-content').click();
      await page.keyboard.press('ControlOrMeta+f');
      await page.keyboard.type('flowchart TB');
      await page.keyboard.press('Escape');
      mark('fence');
      await page.waitForTimeout(8000);
    });

    await shot('ask', async (page, mark) => {
      await goto(page, '/');
      await page.locator('.adr-row').first().waitFor({ state: 'visible', timeout: 30_000 });
      await page.getByTestId('search-input').fill('Why does DecisionForge use the filesystem as the only source of truth?');
      await page.getByTestId('list-search-mode-ai').click();
      mark('enter');
      await page.getByTestId('search-input').press('Enter');
      await page.getByTestId('search-answer').waitFor({ state: 'visible', timeout: 30_000 });
      mark('answer');
      await page.waitForTimeout(7500);
    });

    await shot('record', async (page, mark) => {
      await goto(page, `/adrs/${filesystemId}_${filesystemSlug}`);
      await page.locator('h1').first().waitFor({ state: 'visible', timeout: 30_000 });
      await page.getByTestId('adr-ai-preview').waitFor({ state: 'visible', timeout: 30_000 }).catch(() => {});
      mark('preview');
      await page.waitForTimeout(3400);
      await page.locator('pre').first().scrollIntoViewIfNeeded().catch(() => {});
      mark('layout');
      await page.waitForTimeout(5200);
    });

    await shot('create-chat', async (page, mark) => {
      await goto(page, '/');
      await page.locator('.adr-row').first().waitFor({ state: 'visible', timeout: 30_000 });
      await page.getByTestId('header-chat').click();
      await page.getByTestId('chat-drawer').waitFor({ state: 'visible', timeout: 10_000 });
      await page.getByTestId('chat-input').fill('Draft an ADR for an in-memory HTTP response cache.');
      mark('send');
      await page.getByTestId('chat-send').click();

      const card = page.getByTestId('chat-ask-user');
      await card.waitFor({ state: 'visible', timeout: 30_000 });
      await page.getByTestId('chat-ask-user-option-0').click();
      const answer = page.getByTestId('chat-ask-user-text');
      await answer.click();
      await answer.pressSequentially('We see many reads on a small set of objects that change infrequently.', { delay: 55 });
      mark('q1');
      await page.getByTestId('chat-ask-user-submit').click();

      await page.getByTestId('chat-ask-user-question').waitFor({ state: 'visible', timeout: 30_000 });
      await page.getByTestId('chat-ask-user-option-0').click();
      mark('q2');
      await page.getByTestId('chat-ask-user-submit').click();

      await card.waitFor({ state: 'detached', timeout: 30_000 });
      mark('created');
      await page.waitForTimeout(3500);
    });

    writeDemoSidecars(
      createdAdrFile(),
      'Adds a bounded in-process HTTP response cache for repeated live-match reads and rejects Redis for now to avoid another service and failure mode. The cache is per instance, with short TTLs and single-flight protection.',
      'Repeated live-match reads were hitting the primary database, so the team adds a bounded in-process response cache with short TTLs and single-flight protection. Redis was rejected for now because a shared cache would add another service, failure mode, and deployment surface. The trade-off is a per-instance cache that starts cold after a restart.',
    );

    await shot('create-adr', async (page, mark) => {
      await goto(page, `/adrs/${createdId}_${createdSlug}`);
      await page.locator('h1').first().waitFor({ state: 'visible', timeout: 30_000 });
      mark('preview');
      await page.waitForTimeout(2200);
      await page.getByTestId('markdown-viewer').locator('table').first().scrollIntoViewIfNeeded().catch(() => {});
      mark('table');
      await page.waitForTimeout(3500);
    });

    const beforeUpdate = await api('/api/ai/changes');
    const createRecord = (beforeUpdate.body?.groups ?? [])
      .flatMap(group => group.records ?? [])
      .find(item => item.adrUuid === createdId && item.operation === 'create');
    if (createRecord) await api(`/api/ai/changes/${createRecord.id}/keep`, { method: 'POST' });

    const update = await api('/api/ai/chat', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        message: 'Please tighten the consequences of the cache decision.',
        stream: false,
        context: { mode: 'edit' },
      }),
    });
    if (update.status !== 200) throw new Error(`update turn failed: ${update.status} ${update.text}`);
    writeDemoSidecars(
      createdAdrFile(),
      'Adds a bounded in-process HTTP response cache for repeated live-match reads and rejects Redis for now to avoid another service and failure mode. The cache is per instance, with short TTLs, single-flight protection, and a small cold-start cost after deployment.',
      'Repeated live-match reads were hitting the primary database, so the team adds a bounded in-process response cache with short TTLs and single-flight protection. Redis was rejected for now because a shared cache would add another service, failure mode, and deployment surface. The trade-off is a per-instance cache that starts cold after a restart; a cold instance can still add a short latency spike after deployment.',
    );

    const changes = await api('/api/ai/changes');
    const updateRecord = (changes.body?.groups ?? [])
      .flatMap(group => group.records ?? [])
      .find(item => item.adrUuid === createdId && item.operation === 'update');
    if (!updateRecord) throw new Error('update change record missing');

    await shot('review', async (page, mark) => {
      await goto(page, `/changes?change=${updateRecord.id}`);
      await page.getByTestId('changes-page').waitFor({ state: 'visible', timeout: 30_000 });
      const block = page.locator('[data-testid^="changes-block-diff-"]').first();
      await block.waitFor({ state: 'visible', timeout: 30_000 });
      await block.scrollIntoViewIfNeeded();
      mark('diff');
      await page.waitForTimeout(6000);
      await page.getByTestId('changes-record-keep').click();
      mark('keep');
      await page.waitForTimeout(3500);
    });

    await shot('export-print', async (page, mark) => {
      await goto(page, `/adrs/${createdId}_${createdSlug}`);
      await page.locator('h1').first().waitFor({ state: 'visible', timeout: 30_000 });
      const popupPromise = context.waitForEvent('page', { timeout: 20_000 });
      await page.getByTestId('adr-export-pdf').click();
      const popup = await popupPromise;
      await popup.locator('.df-print-document').waitFor({ state: 'visible', timeout: 60_000 });
      mark('print');
      await popup.waitForTimeout(2000);
      await popup.evaluate(() => window.scrollTo(0, 0));
      await popup.waitForTimeout(6500);
      await popup.pdf({ path: path.join(workDir, 'created-adr.pdf'), format: 'A4', printBackground: true }).catch(() => {});
      const video = popup.video();
      await popup.close();
      if (video) await video.saveAs(path.join(shotsDir, 'export-print-popup.webm'));
    });

    await shot('export-page', async (page, mark) => {
      await goto(page, '/export');
      await page.getByTestId('export-page').waitFor({ state: 'visible', timeout: 30_000 });
      mark('page');
      await page.waitForTimeout(5000);
    });

    fs.writeFileSync(path.join(workDir, 'timings.json'), `${JSON.stringify(timings, null, 2)}\n`, 'utf8');
    log('recording complete');
  } finally {
    await browser?.close().catch(() => {});
    if (server.exitCode === null) {
      server.kill();
      await new Promise(resolve => server.once('exit', resolve));
    }
  }
}

if (require.main === module) {
  main().catch(error => {
    console.error(error);
    process.exit(1);
  });
}

module.exports = { moreHtml };
