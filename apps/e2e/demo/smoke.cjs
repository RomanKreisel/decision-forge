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
const demoModel = 'openai/gpt-6-luna';
const demoModelHash = crypto.createHash('sha256').update(demoModel).digest('hex').slice(0, 8);
const createdId = '4c07b931-5e16-4b09-9ab4-d588abcec68d';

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
  console.log('[demo]', ...args);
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

function sleep(ms) {
  return new Promise(resolve => setTimeout(resolve, ms));
}

async function waitForHealth(baseUrl, server, output) {
  const deadline = Date.now() + 30_000;
  while (Date.now() < deadline) {
    if (server.exitCode !== null) {
      throw new Error(`dfcli web exited early (${server.exitCode})\n${output()}`);
    }
    try {
      const response = await fetch(`${baseUrl}/api/health`);
      if (response.ok) return;
    } catch {
      // not up yet
    }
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

function writeDemoSidecars(adrFile, summary, preview) {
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
    labels: ['onboarding', 'architecture-digest', 'static-site', 'diagrams', 'documentation'],
  }, null, 2)}\n`, 'utf8');
  fs.writeFileSync(paths.preview, `${JSON.stringify({
    schemaVersion: 1,
    model: demoModel,
    sha256,
    generatedAt: new Date().toISOString(),
    preview,
  }, null, 2)}\n`, 'utf8');
  return adrFile;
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
    const file = fs.readdirSync(repoRoot + '/docs/adr').find(entry => entry.startsWith(`${name}_`) && entry.endsWith('.md'));
    if (!file) throw new Error(`missing ADR ${name}`);
    const source = path.join(repoRoot, 'docs', 'adr', file);
    fs.copyFileSync(source, path.join(adrDir, file));

    const oldSummary = `${file}.summary.deepseek-deepseek-v4-1-flash-1017-caf1ef1f.json`;
    const oldPreview = `${file}.preview.deepseek-deepseek-v4-1-flash-1017-caf1ef1f.json`;
    for (const [oldName, kind] of [[oldSummary, 'summary'], [oldPreview, 'preview']]) {
      const sourceSidecar = path.join(repoRoot, 'docs', 'adr', '.summaries', oldName);
      // Previews are generated on demand and only a few are cached; summaries
      // are required for the demo's cached AI summary cards.
      if (!fs.existsSync(sourceSidecar)) {
        log(`no cached ${kind} for ${name}; the fake provider will synthesize one`);
        continue;
      }
      const data = JSON.parse(fs.readFileSync(sourceSidecar, 'utf8'));
      data.model = demoModel;
      const newName = `${file}.${kind}.openai-gpt-6-luna-${demoModelHash}.json`;
      fs.writeFileSync(path.join(summariesDir, newName), `${JSON.stringify(data, null, 2)}\n`, 'utf8');
    }
  }
  log(`seeded ${corpus.length} ADRs in ${projectDir}`);
}

async function main() {
  fs.mkdirSync(workDir, { recursive: true });
  seedProject();

  const port = await reservePort();
  const baseUrl = `http://127.0.0.1:${port}`;
  let output = '';
  const server = spawn(bin, ['web', '--no-browser', '-p', String(port)], {
    cwd: projectDir,
    env: {
      ...process.env,
      DF_SECRET_STORE: 'memory',
      DF_FAKE_SCRIPTS: fakeScripts,
    },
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
    log(`server ${baseUrl}`);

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
    const configUpdate = {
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
    };
    const updated = await api('/api/config', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', 'If-Match': cfg.etag },
      body: JSON.stringify(configUpdate),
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
        theme: 'light',
        language: 'en',
        editorMode: 'markdown',
        editorTab: 'write',
        chatMode: 'edit',
        adrPreviewCollapsed: false,
        searchAnswerCollapsed: false,
      }),
    });
    if (ui.status !== 200) throw new Error(`ui state failed: ${ui.status} ${ui.text}`);

    browser = await chromium.launch({ headless: true });
    const context = await browser.newContext({
      viewport: { width: 1920, height: 1080 },
      locale: 'en-US',
      colorScheme: 'light',
      reducedMotion: 'no-preference',
    });
    await context.addCookies([{ name: cookieName, value: cookieValue, url: baseUrl, httpOnly: true, sameSite: 'Strict' }]);
    const page = await context.newPage();

    async function goto(route) {
      await page.goto(baseUrl + route, { waitUntil: 'load' });
      const overlay = page.locator('df-intro-overlay');
      try {
        if ((await overlay.count()) > 0) await overlay.waitFor({ state: 'detached', timeout: 15_000 });
      } catch { /* overlay is first-visit-only */ }
    }

    await goto('/');
    await page.locator('.adr-row').first().waitFor({ state: 'visible', timeout: 30_000 });
    const placeholder = await page.getByTestId('search-input').getAttribute('placeholder');
    log(`language placeholder: ${placeholder}`);
    if (!/Search/.test(placeholder ?? '')) throw new Error('app is not in English');

    await page.getByTestId('search-input').fill('How do we handle diagrams in ADRs?');
    await page.getByTestId('list-search-mode-ai').click();
    await page.getByTestId('search-input').press('Enter');
    await page.getByTestId('search-answer').waitFor({ state: 'visible', timeout: 30_000 });
    const answer = await page.getByTestId('search-answer').innerText();
    log(`answer: ${answer.replace(/\s+/g, ' ').slice(0, 240)}`);
    const rows = await page.locator('.adr-row .row-link').allTextContents();
    log(`rows: ${rows.slice(0, 5).join(' | ')}`);
    await page.screenshot({ path: path.join(workDir, 'smoke-search.png') });

    await goto('/adrs/cf9f0b90-b4bc-407c-af6d-fa9c275c8a1c_mermaid-diagrams-in-adr-markdown');
    await page.locator('h1').first().waitFor({ state: 'visible', timeout: 30_000 });
    await page.locator('figure.df-mermaid svg').first().waitFor({ state: 'visible', timeout: 30_000 });
    const preview = await page.getByTestId('adr-ai-preview').innerText().catch(() => '');
    log(`preview: ${preview.replace(/\s+/g, ' ').slice(0, 200)}`);
    await page.screenshot({ path: path.join(workDir, 'smoke-mermaid.png'), fullPage: false });

    await goto('/');
    await page.getByTestId('header-chat').click();
    await page.getByTestId('chat-drawer').waitFor({ state: 'visible', timeout: 10_000 });
    await page.getByTestId('chat-input').fill('Draft an ADR for a generated onboarding digest.');
    await page.getByTestId('chat-send').click();
    const card = page.getByTestId('chat-ask-user');
    await card.waitFor({ state: 'visible', timeout: 30_000 });
    log(`q1: ${await page.getByTestId('chat-ask-user-question').innerText()}`);
    await page.getByTestId('chat-ask-user-option-0').click();
    await page.getByTestId('chat-ask-user-text').fill('We see many reads on a small set of objects that change infrequently.');
    await page.getByTestId('chat-ask-user-submit').click();

    await page.getByTestId('chat-ask-user-question').waitFor({ state: 'visible', timeout: 30_000 });
    log(`q2: ${await page.getByTestId('chat-ask-user-question').innerText()}`);
    await page.getByTestId('chat-ask-user-option-0').click();
    await page.getByTestId('chat-ask-user-submit').click();

    await card.waitFor({ state: 'detached', timeout: 30_000 });
    await page.waitForTimeout(1000);
    await page.screenshot({ path: path.join(workDir, 'smoke-interview.png') });
    const created = await api('/api/adrs');
    const createdItem = (created.body?.items ?? []).find(item => item.id === createdId);
    log(`created: ${createdItem ? createdItem.title : 'MISSING'}`);

    writeDemoSidecars(
      createdAdrFile(),
      'Publishes a generated architecture digest for onboarding, grouping decisions by domain with diagrams, owners, and links to the source ADRs. The digest is generated from the corpus so it stays current.',
      'New developers need a guided entry point into the architecture, but the answers are spread across the ADR corpus. This decision publishes a generated digest with diagrams, owners, and links to the source records. Because it is generated from the corpus, it stays current without a second document to maintain.',
    );

    // Keep the create record before the follow-up edit. The update diff then
    // has a real on-disk pre-image with frontmatter instead of the create
    // journal's body-only snapshot.
    const beforeUpdate = await api('/api/ai/changes');
    const createRecord = (beforeUpdate.body?.groups ?? [])
      .flatMap(group => group.records ?? [])
      .find(item => item.adrUuid === createdId && item.operation === 'create');
    if (createRecord) {
      const kept = await api(`/api/ai/changes/${createRecord.id}/keep`, { method: 'POST' });
      log(`kept create record: ${kept.status}`);
    }

    await goto(`/adrs/${createdId}_publish-a-generated-architecture-digest-for-onboarding`);
    await page.locator('h1').first().waitFor({ state: 'visible', timeout: 30_000 });
    await page.screenshot({ path: path.join(workDir, 'smoke-created.png') });

    const update = await api('/api/ai/chat', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ message: 'Please tighten the consequences of the onboarding digest.', stream: false, context: { mode: 'edit' } }),
    });
    log(`update turn: ${update.status}`);
    writeDemoSidecars(
      createdAdrFile(),
      'Publishes a generated architecture digest for onboarding, grouping decisions by domain with diagrams, owners, and links to the source ADRs. Generation adds a small build-time cost, so the digest stays scoped to accepted decisions.',
      'New developers need a guided entry point into the architecture, but the answers are spread across the ADR corpus. This decision publishes a generated digest with diagrams, owners, and links to the source records. Because it is generated from the corpus, it stays current without a second document to maintain; the trade-off is a small build-time cost and a clear ownership model.',
    );
    const changes = await api('/api/ai/changes');
    const groups = changes.body?.groups ?? [];
    const record = groups.flatMap(group => group.records ?? []).find(item => item.adrUuid === createdId && item.operation === 'update');
    log(`update record: ${record ? record.id : 'MISSING'}`);
    if (record) {
      await goto(`/changes?change=${record.id}`);
      await page.getByTestId('changes-page').waitFor({ state: 'visible', timeout: 30_000 });
      await page.getByTestId('changes-detail').waitFor({ state: 'visible', timeout: 30_000 }).catch(() => {});
      const block = page.locator('[data-testid^="changes-block-diff-"]').first();
      await block.waitFor({ state: 'visible', timeout: 30_000 }).catch(() => log('no block diff appeared'));
      await page.screenshot({ path: path.join(workDir, 'smoke-changes.png') });
    }

    await goto(`/adrs/${createdId}_publish-a-generated-architecture-digest-for-onboarding`);
    const popupPromise = context.waitForEvent('page', { timeout: 20_000 }).catch(() => null);
    await page.getByTestId('adr-export-pdf').click();
    const popup = await popupPromise;
    if (popup) {
      await popup.waitForLoadState('load', { timeout: 60_000 }).catch(() => {});
      await popup.locator('.df-print-document').waitFor({ state: 'visible', timeout: 60_000 }).catch(() => {});
      log(`print url: ${popup.url()}`);
      await popup.screenshot({ path: path.join(workDir, 'smoke-print.png') }).catch(() => {});
      await popup.pdf({ path: path.join(workDir, 'created-adr.pdf'), format: 'A4', printBackground: true }).catch(error => log(`pdf failed: ${error.message}`));
    } else {
      log('print popup did not open');
    }

    log('smoke complete');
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
