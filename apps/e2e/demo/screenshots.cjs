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
const fakeScripts = path.join(repoRoot, 'apps', 'e2e', 'demo', 'fixtures', 'chat-scripts');
const outDir = path.resolve(process.argv[2] ?? path.join(repoRoot, 'docs', 'assets'));
const demoModel = 'openai/gpt-6-luna';
const demoModelHash = crypto.createHash('sha256').update(demoModel).digest('hex').slice(0, 8);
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
  console.log('[screenshots]', ...args);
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

async function createContext(browser, cookieName, cookieValue, baseUrl, width, height) {
  const context = await browser.newContext({
    viewport: { width, height },
    deviceScaleFactor: 2,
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

async function main() {
  fs.mkdirSync(outDir, { recursive: true });
  fs.mkdirSync(workDir, { recursive: true });
  seedProject();

  const filesystemEntry = fs.readdirSync(adrDir).find(name => name.startsWith('filesystem-as-the-only-storage-and-configuration-source_'));
  if (!filesystemEntry) throw new Error('filesystem ADR not seeded');
  writeDemoSidecars(
    path.join(adrDir, filesystemEntry),
    'All durable state lives in project files: ADRs, templates, and configuration are plain Markdown or YAML, while embeddings and summaries are disposable sidecars. This keeps the corpus portable, diffable, and usable without a database.',
    'DecisionForge keeps the corpus and its configuration on the filesystem so the user owns ordinary, versioned files. Embedding vectors and AI summaries are disposable hidden sidecars, never a second source of truth. A database would add a migration surface and make the tool the owner of the data, which the project explicitly avoids.',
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

    // List, detail, and semantic search stills at the 1440x900@2x size of the
    // existing documentation screenshots.
    const context = await createContext(browser, cookieName, cookieValue, baseUrl, 1440, 900);
    const page = await context.newPage();

    await goto(page, baseUrl, '/');
    await page.locator('.adr-row').first().waitFor({ state: 'visible', timeout: 30_000 });
    await page.waitForFunction(() => document.querySelectorAll('.adr-row').length >= 10, null, { timeout: 30_000 });
    await page.waitForTimeout(800);
    await page.screenshot({ path: path.join(outDir, 'adr-list.png') });
    log('captured adr-list.png');

    await goto(page, baseUrl, `/adrs/${filesystemId}_${filesystemSlug}`);
    await page.locator('h1').first().waitFor({ state: 'visible', timeout: 30_000 });
    await page.getByTestId('adr-ai-preview').waitFor({ state: 'visible', timeout: 30_000 });
    await page.locator('.markdown-surface').waitFor({ state: 'visible', timeout: 30_000 });
    await page.waitForTimeout(500);
    await page.screenshot({ path: path.join(outDir, 'adr-read.png') });
    log('captured adr-read.png');

    await goto(page, baseUrl, '/');
    await page.locator('.adr-row').first().waitFor({ state: 'visible', timeout: 30_000 });
    await page.getByTestId('search-input').fill('Why does DecisionForge use the filesystem as the only source of truth?');
    await page.getByTestId('list-search-mode-ai').click();
    await page.getByTestId('search-input').press('Enter');
    await page.getByTestId('search-answer').waitFor({ state: 'visible', timeout: 30_000 });
    await page.waitForTimeout(700);
    await page.screenshot({ path: path.join(outDir, 'ai-search.png') });
    log('captured ai-search.png');
    await context.close();

    // Chat plus review still at 1920x1080@2x. Create the demo ADR through the
    // interview, clear the interview transcript/journal, then apply a
    // follow-up edit so the drawer and /changes show one focused review turn.
    const reviewContext = await createContext(browser, cookieName, cookieValue, baseUrl, 1920, 1080);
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

    await reviewPage.getByTestId('chat-ask-user-question').waitFor({ state: 'visible', timeout: 30_000 });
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
    await reviewPage.screenshot({ path: path.join(outDir, 'ai-changes-chat.png') });
    log('captured ai-changes-chat.png');
    await reviewContext.close();

    log(`wrote screenshots to ${outDir}`);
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
