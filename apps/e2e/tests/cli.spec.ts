import { spawnSync } from 'node:child_process';
import { appendFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, renameSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { expect, test } from '@playwright/test';
import { dfcli, dfcliOk } from '../helpers/dfcli';
import { startJsonlSession } from '../helpers/jsonl-session';
import { userSettingsPath } from '../helpers/runtime';

/**
 * CLI command matrix against scratch projects (no server involved). Every
 * group creates its own throwaway directory so the shared E2E project is
 * never mutated from here.
 */
test.describe('dfcli command matrix', () => {
  const fakeEditorPath = path.resolve(__dirname, '..', 'fixtures', 'fake-editor.mjs');

  function scratchDir(): string {
    return mkdtempSync(path.join(os.tmpdir(), 'df-e2e-cli-'));
  }

  function linkDirectory(target: string, link: string): void {
    if (process.platform === 'win32') {
      const result = spawnSync('cmd', ['/c', 'mklink', '/J', link, target], { encoding: 'utf8' });
      if (result.status !== 0) {
        throw new Error(`mklink /J failed: ${result.stdout}${result.stderr}`);
      }
      return;
    }
    symlinkSync(target, link, 'dir');
  }

  function initProject(adrDir?: string): string {
    const dir = scratchDir();
    const args = ['init'];
    if (adrDir !== undefined) {
      args.push('--adr-dir', adrDir);
    }
    dfcliOk(args, { cwd: dir });
    return dir;
  }

  function initProjectWithDemo(pack: string): string {
    const dir = scratchDir();
    dfcliOk(['init', `--demo=${pack}`], { cwd: dir });
    return dir;
  }

  function createAdr(dir: string, title: string, extra: string[] = []): string {
    const result = dfcliOk(
      ['adr', 'create', '--title', title, '--template', 'Default ADR template', '--no-edit', '--no-lint', ...extra],
      { cwd: dir },
    );
    expect(result.stdout).toContain('Created ADR:');
    return result.stdout.trim().replace(/^Created ADR:\s*/, '');
  }

  test('init and web fail closed on a linked .decision-forge', () => {
    const dir = scratchDir();
    const outside = scratchDir();
    linkDirectory(outside, path.join(dir, '.decision-forge'));

    const init = dfcli(['init'], { cwd: dir });
    expect(init.status).not.toBe(0);
    expect(init.stderr.toLowerCase()).toContain('unsafe path');
    expect(existsSync(path.join(dir, 'docs', 'adr'))).toBe(false);

    const web = dfcli(['web', '--no-browser', '-p', '0'], { cwd: dir });
    expect(web.status).not.toBe(0);
    expect(web.stderr.toLowerCase()).toContain('unsafe path');
    expect(readdirSync(outside)).toEqual([]);
  });

  test('allow_linked_adr_dir opts into a linked corpus and pins the resolved target', () => {
    const dir = initProject();
    createAdr(dir, 'Shared Corpus Decision');
    const adrDir = path.join(dir, 'docs', 'adr');
    const shared = path.join(scratchDir(), 'shared-adr');
    renameSync(adrDir, shared);
    linkDirectory(shared, adrDir);

    const blocked = dfcli(['adr', 'list'], { cwd: dir });
    expect(blocked.status).not.toBe(0);
    expect(blocked.stderr.toLowerCase()).toContain('unsafe path');

    appendFileSync(path.join(dir, '.decision-forge', 'config.yml'), 'allow_linked_adr_dir: true\n');
    const listed = dfcliOk(['adr', 'list'], { cwd: dir });
    expect(listed.stdout).toContain('Shared Corpus Decision');
  });

  test('--version and --help work without a project', () => {
    const version = dfcliOk(['--version'], { cwd: os.tmpdir() });
    expect(version.stdout.trim()).toMatch(/^dfcli version \d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$/);

    const help = dfcliOk(['--help'], { cwd: os.tmpdir() });
    expect(help.stdout).toContain('Usage');
    expect(help.stdout).toContain('adr');
    expect(help.stdout).toContain('web');

    const webHelp = dfcliOk(['web', '--help'], { cwd: os.tmpdir() });
    expect(webHelp.stdout).toContain('--stdio');
    expect(webHelp.stdout).toContain('human or jsonl');
  });

  test('licenses prints the embedded third-party notices', () => {
    const result = dfcliOk(['licenses'], { cwd: os.tmpdir() });
    expect(result.stdout).toContain('Copyright 2026 Roman Kreisel');
    expect(result.stdout).toContain('swagger-ui-dist');
    expect(result.stdout).toContain('SIL Open Font License');
  });

  test('ai status reports an unconfigured project and exits 0', () => {
    const dir = initProject();
    const result = dfcliOk(['ai', 'status'], { cwd: dir });
    expect(result.stdout).toContain('Provider: not configured');
    expect(result.stdout).toContain('Key scope: global');
    expect(result.stdout).toContain('Key configured: no');
    expect(result.stdout).toContain('Ready: no');
    expect(result.stdout).toContain('Chat model: not configured');
    expect(result.stdout).toContain('Summary sidecars:');
    expect(result.stdout).toContain('Sidecars:');
  });

  test('ai status shows fake-provider effective models and stable JSON', () => {
    const dir = initProject();
    // AI settings live in the local file; writing it directly is the supported
    // manual-edit path.
    writeFileSync(
      userSettingsPath(dir, 'ai-settings.yml'),
      'version: 1\nai_enabled: true\nai_provider: fake\n',
      'utf8',
    );

    const text = dfcliOk(['ai', 'status'], { cwd: dir });
    expect(text.stdout).toContain('Provider: fake');
    expect(text.stdout).toContain('Chat model: openai/gpt-6-luna');
    expect(text.stdout).toContain('Embedding model: openai/text-embedding-3-small');
    expect(text.stdout).toContain('Key configured: no');
    // The fake provider needs no key, so it is ready for tests and demos.
    expect(text.stdout).toContain('Ready: yes');

    const json = dfcliOk(['ai', 'status', '--format', 'json'], { cwd: dir });
    const report = JSON.parse(json.stdout) as Record<string, unknown>;
    for (const field of ['ready', 'aiEnabled', 'provider', 'plan', 'keyScope', 'keyConfigured', 'chatModel', 'summaryModel', 'searchModel', 'embeddingModel', 'summarySidecars', 'embeddingSidecars', 'sidecars']) {
      expect(report).toHaveProperty(field);
    }
    expect(report.provider).toBe('fake');
    expect(report.chatModel).toBe('openai/gpt-6-luna');
    expect(report.plan).toBe('go');
    // Personal settings are not stored in the shared config file.
    expect(readFileSync(path.join(dir, '.decision-forge', 'config.yml'), 'utf8')).not.toMatch(/^ai_/m);
    expect(readFileSync(userSettingsPath(dir, 'ai-settings.yml'), 'utf8')).toContain('ai_provider: fake');

    const checks = dfcliOk(['ai', 'status', '--check-credentials', '--test-completion'], {
      cwd: dir,
      env: { DF_FAKE_SCRIPTS: path.resolve(__dirname, '..', 'fixtures', 'fake-ai-scripts') },
    });
    expect(checks.stdout).toContain('Credentials check: OK');
    expect(checks.stdout).toContain('Chat completion check: OK');
  });

  test('ai status connection tests fail non-zero without a key', () => {
    const dir = initProject();
    writeFileSync(
      userSettingsPath(dir, 'ai-settings.yml'),
      'version: 1\nai_enabled: true\nai_provider: openrouter\n',
      'utf8',
    );
    const result = dfcli(['ai', 'status', '--check-credentials'], {
      cwd: dir,
      env: { DF_SECRET_STORE: 'memory' },
    });
    expect(result.status).not.toBe(0);
    expect(result.stdout).toContain('Credentials check: FAILED');
    expect(result.stderr).toContain('one or more AI connection tests failed');
  });

  test('adr view renders text, json, and raw output without AI', () => {
    const dir = initProject();
    const id = '11111111-1111-4111-8111-111111111111';
    const adrDir = path.join(dir, 'docs', 'adr');
    writeFileSync(
      path.join(adrDir, `${id}.md`),
      `---\nid: "${id}"\nstatus: accepted\ndate: 2026-01-01\ndecision-makers:\n  - name: Example\n    email: example@example.com\n---\n\n# Alpha Decision\n\nAlpha body.\n`,
      'utf8',
    );

    const text = dfcliOk(['adr', 'view', '11111111', '--summary=never'], { cwd: dir });
    expect(text.stdout).toContain('Alpha Decision');
    expect(text.stdout).toContain('Alpha body.');

    const json = dfcliOk(['adr', 'view', '11111111', '--summary=never', '--format', 'json'], { cwd: dir });
    const body = JSON.parse(json.stdout) as Record<string, unknown>;
    expect(body.title).toBe('Alpha Decision');
    expect(String(body.body)).toContain('Alpha body.');

    const raw = dfcliOk(['adr', 'view', '11111111', '--summary=never', '--raw'], { cwd: dir });
    expect(raw.stdout).toContain('# Alpha Decision');
    expect(raw.stdout).not.toContain('id: "');
  });

  test('adr search keyword finds matches and semantic search uses the UI answer pipeline', () => {
    const dir = initProject();
    const id = '11111111-1111-4111-8111-111111111111';
    const adrDir = path.join(dir, 'docs', 'adr');
    writeFileSync(
      path.join(adrDir, `${id}.md`),
      `---\nid: "${id}"\nstatus: accepted\ndate: 2026-01-01\ndecision-makers:\n  - name: Example\n    email: example@example.com\n---\n\n# Alpha Decision\n\nThe agent loop is owned by the app.\n`,
      'utf8',
    );
    writeFileSync(
      userSettingsPath(dir, 'ai-settings.yml'),
      'version: 1\nai_enabled: true\nai_provider: fake\nai_chat_model: chat\nai_summary_model: summary\nai_search_model: search\nai_embedding_model: embed\nai_search_prompt: rank\nai_search_answer_prompt: answer\n',
      'utf8',
    );
    const env = { DF_FAKE_SCRIPTS: path.resolve(__dirname, '..', 'fixtures', 'fake-ai-scripts') };

    const keyword = dfcliOk(['adr', 'search', 'agent'], { cwd: dir });
    expect(keyword.stdout).toContain('Alpha Decision');

    const keywordJson = dfcliOk(['adr', 'search', 'agent', '--format', 'json'], { cwd: dir });
    const keywordBody = JSON.parse(keywordJson.stdout) as { hits?: Array<{ shortId?: string }> };
    expect(keywordBody.hits?.[0]?.shortId).toBe('1');

    const semantic = dfcliOk(['adr', 'search', '--semantic', 'how does the agent loop work?'], { cwd: dir, env });
    expect(semantic.stdout).toContain('Use an owned agent loop');
    expect(semantic.stdout).toContain('Alpha Decision');

    const semanticJson = dfcliOk(['adr', 'search', '--semantic', 'how does the agent loop work?', '--format', 'json'], { cwd: dir, env });
    const semanticBody = JSON.parse(semanticJson.stdout) as { hits?: Array<{ shortId?: string }> };
    expect(semanticBody.hits?.[0]?.shortId).toBe('1');

    const ask = dfcliOk(['ai', 'ask', 'agent loop'], { cwd: dir, env });
    expect(ask.stdout).toContain('Use an owned agent loop');
    expect(ask.stdout).toContain('Alpha Decision');

    const json = dfcliOk(['ai', 'ask', 'agent loop', '--format', 'json'], { cwd: dir, env });
    const body = JSON.parse(json.stdout) as { answer?: string; hits?: Array<{ shortId?: string }> };
    expect(body.answer).toContain('Use an owned agent loop');
    expect(body.hits?.length).toBeGreaterThan(0);
    expect(body.hits?.[0]?.shortId).toBe('1');
  });

  test('adr search and ai ask fall back to summaries when embeddings fail', () => {
    const dir = initProject();
    const id = '11111111-1111-4111-8111-111111111111';
    const adrDir = path.join(dir, 'docs', 'adr');
    writeFileSync(
      path.join(adrDir, `${id}.md`),
      `---\nid: "${id}"\nstatus: accepted\ndate: 2026-01-01\ndecision-makers:\n  - name: Example\n    email: example@example.com\n---\n\n# Alpha Decision\n\nThe agent loop is owned by the app.\n`,
      'utf8',
    );
    writeFileSync(
      userSettingsPath(dir, 'ai-settings.yml'),
      'version: 1\nai_enabled: true\nai_provider: fake\nai_chat_model: chat\nai_summary_model: summary\nai_search_model: search\nai_embedding_model: embed\nai_search_prompt: rank\nai_search_answer_prompt: answer\n',
      'utf8',
    );
    const env = { DF_FAKE_SCRIPTS: path.resolve(__dirname, '..', 'fixtures', 'fake-ai-scripts') };

    const fallback = dfcliOk(['ai', 'ask', 'embed-outage-agent storage decision?'], { cwd: dir, env });
    expect(fallback.stderr).toContain('semantic embeddings unavailable; used AI summary fallback');
    expect(fallback.stdout).toContain('Alpha Decision');

    const json = dfcliOk(['ai', 'ask', 'embed-outage-agent storage decision?', '--format', 'json'], { cwd: dir, env });
    const body = JSON.parse(json.stdout) as { fallbackKind?: string; fallbackReason?: string; hits?: Array<{ shortId?: string }> };
    expect(body.fallbackKind).toBe('embeddings');
    expect(body.fallbackReason).toContain('fake embedding model failed on purpose');
    expect(body.hits?.length).toBe(1);
    expect(body.hits?.[0]?.shortId).toBe('1');

    const summaries = readdirSync(path.join(adrDir, '.summaries'));
    expect(summaries).toHaveLength(1);
  });

  test('semantic search and ai ask fail with actionable errors when AI is unconfigured', () => {
    const dir = initProject();
    const search = dfcli(['adr', 'search', '--semantic', 'agent loop'], { cwd: dir });
    expect(search.status).not.toBe(0);
    expect(search.stderr).toContain('semantic search is unavailable');

    const ask = dfcli(['ai', 'ask', 'agent loop'], { cwd: dir });
    expect(ask.status).not.toBe(0);
    expect(ask.stderr).toContain('AI is unavailable');
  });

  test('ai refresh reports progress and refreshes both scopes in parallel', () => {
    const dir = initProject();
    const id = '11111111-1111-4111-8111-111111111111';
    writeFileSync(
      path.join(dir, 'docs', 'adr', `${id}.md`),
      `---\nid: "${id}"\nstatus: accepted\ndate: 2026-01-01\ndecision-makers:\n  - name: Example\n    email: example@example.com\n---\n\n# Alpha Decision\n\nAlpha body.\n`,
      'utf8',
    );
    writeFileSync(
      userSettingsPath(dir, 'ai-settings.yml'),
      'version: 1\nai_enabled: true\nai_provider: fake\nai_summary_model: summary\nai_embedding_model: embed\n',
      'utf8',
    );
    const env = { DF_FAKE_SCRIPTS: path.resolve(__dirname, '..', 'fixtures', 'fake-ai-scripts') };

    const dryRun = dfcliOk(['ai', 'refresh', '--only', 'embeddings', '--dry-run'], { cwd: dir, env });
    expect(dryRun.stdout).toContain('Would refresh embeddings');
    expect(dryRun.stdout).toContain('Embedding model: embed');

    const refresh = dfcliOk(['ai', 'refresh', '--only', 'all', '--threads', '4'], { cwd: dir, env });
    expect(refresh.stdout).toContain('Refreshed 1 summaries and 1 embeddings');
    expect(refresh.stderr).toContain('Summaries:');
    expect(refresh.stderr).toContain('Embeddings:');
  });

  test('web rejects an unknown --stdio value before starting', () => {
    const dir = initProject();
    const result = dfcli(['web', '--stdio=bogus'], { cwd: dir });
    expect(result.status).not.toBe(0);
    expect(result.stderr).toContain('invalid --stdio value');
    expect(result.stderr).toContain('valid: human, jsonl');
  });

  test('web --stdio=jsonl speaks the versioned launcher protocol', async () => {
    const dir = initProject();
    const session = startJsonlSession(dir);
    try {
      const ready = await session.waitForEvent('ready');
      const firstLine = JSON.parse(session.lines[0] ?? '{}') as { t?: unknown };
      expect(firstLine.t).toBe('ready');
      expect(ready.v).toBe(1);
      expect(typeof ready.port).toBe('number');
      expect(ready.port as number).toBeGreaterThan(0);

      const uiURL = `http://127.0.0.1:${String(ready.port)}`;
      expect(ready.url).toBe(uiURL);
      expect(ready.docs).toBe(`${uiURL}/docs`);
      expect(typeof ready.token).toBe('string');
      expect((ready.token as string).length).toBeGreaterThan(0);
      expect(ready.link).toBe(`${uiURL}/#bootstrap=${String(ready.token)}`);
      expect(ready.sessions).toBe(0);

      session.send({ t: 'open' });
      const minted = await session.waitForEvent('token.minted');
      expect(typeof minted.token).toBe('string');
      expect(minted.token).not.toBe(ready.token);
      expect(minted.link).toBe(`${uiURL}/#bootstrap=${String(minted.token)}`);

      const bootstrap = await fetch(`${uiURL}/api/auth/bootstrap`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ token: minted.token }),
      });
      expect(bootstrap.ok).toBe(true);

      const consumed = await session.waitForEvent('token.consumed');
      expect(typeof consumed.token).toBe('string');
      expect(consumed.token).not.toBe(minted.token);
      expect(consumed.link).toBe(`${uiURL}/#bootstrap=${String(consumed.token)}`);
      expect(consumed.sessions).toBe(1);

      session.send({ t: 'shutdown', reason: 'e2e' });
      const shutdown = await session.waitForEvent('shutdown');
      expect(shutdown.reason).toBe('e2e');
      const exit = await session.waitForEvent('exit');
      expect(exit.code).toBe(0);
      expect(await session.waitForExit(10_000)).toBe(0);

      // The contract is that stdout is JSONL only: every line decodes to an
      // event with a t field.
      for (const line of session.lines) {
        const event = JSON.parse(line) as { t?: unknown };
        expect(typeof event.t).toBe('string');
      }
    } finally {
      session.terminate();
    }
  });

  test('init creates the full project layout and is idempotent', () => {
    const dir = initProject();

    expect(existsSync(path.join(dir, '.decision-forge', 'config.yml'))).toBe(true);
    expect(existsSync(path.join(dir, '.decision-forge', 'ai-settings.yml'))).toBe(false);
    expect(existsSync(path.join(dir, '.decision-forge', 'ui-state.yml'))).toBe(false);
    expect(existsSync(userSettingsPath(dir, 'ai-settings.yml'))).toBe(true);
    expect(existsSync(path.join(dir, '.decision-forge', '.gitignore'))).toBe(true);
    expect(existsSync(path.join(dir, '.decision-forge', '.hgignore'))).toBe(true);
    expect(existsSync(path.join(dir, '.decision-forge', '.bzrignore'))).toBe(true);
    expect(existsSync(path.join(dir, '.decision-forge', 'local'))).toBe(true);
    expect(existsSync(path.join(dir, 'docs', 'adr', 'templates', 'adr-template.md'))).toBe(true);
    const stateIgnore = readFileSync(path.join(dir, '.decision-forge', '.gitignore'), 'utf8');
    expect(stateIgnore).toContain('local/');
    expect(stateIgnore).not.toContain('ai-settings.yml');
    expect(stateIgnore).not.toContain('ui-state.yml');
    if (existsSync(path.join(dir, '.gitignore'))) {
      const projectIgnore = readFileSync(path.join(dir, '.gitignore'), 'utf8');
      expect(projectIgnore).not.toContain('.decision-forge/ai-settings.yml');
      expect(projectIgnore).not.toContain('.decision-forge/ui-state.yml');
    }
    const aiSettings = readFileSync(userSettingsPath(dir, 'ai-settings.yml'), 'utf8');
    expect(aiSettings).toContain('ai_provider: ""');
    expect(aiSettings).toContain('ai_enabled: false');
    expect(aiSettings).toContain('ai_key_scope: global');
    const initialConfig = readFileSync(path.join(dir, '.decision-forge', 'config.yml'), 'utf8');
    expect(initialConfig).toMatch(/^project_id: [0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/m);
    expect(initialConfig).not.toMatch(/^ai_/m);
    expect(readFileSync(path.join(dir, 'docs', 'adr', 'templates', 'adr-template.md'), 'utf8')).toContain('<uuid-v4>');
    expect(readdirSync(path.join(dir, 'docs', 'adr')).filter(name => name.endsWith('.md'))).toEqual([]);
    expect(existsSync(path.join(dir, 'docs', 'adr', 'README.md'))).toBe(false);

    const configBefore = readFileSync(path.join(dir, '.decision-forge', 'config.yml'), 'utf8');
    const again = dfcliOk(['init'], { cwd: dir });
    expect(again.stdout).toContain('Project already initialized');
    expect(again.stdout).toMatch(/Project ID: [0-9a-f-]{36}/);
    expect(readFileSync(path.join(dir, '.decision-forge', 'config.yml'), 'utf8')).toBe(configBefore);
  });

  test('init --adr-dir places config and template in a custom directory', () => {
    const dir = initProject('custom/decisions');
    const config = readFileSync(path.join(dir, '.decision-forge', 'config.yml'), 'utf8');
    expect(config).toContain('adr_dir: custom/decisions');
    expect(existsSync(path.join(dir, 'custom', 'decisions', 'templates', 'adr-template.md'))).toBe(true);
  });

  test('init rejects absolute and escaping ADR directories', () => {
    const dir = scratchDir();
    const absolute = dfcli(['init', '--adr-dir', path.resolve(dir, 'elsewhere')], { cwd: dir });
    expect(absolute.status).toBe(1);

    const escaping = dfcli(['init', '--adr-dir', '../outside'], { cwd: dir });
    expect(escaping.status).toBe(1);
    expect(existsSync(path.join(dir, '.decision-forge', 'config.yml'))).toBe(false);
  });

  test('init --demo=list prints every pack and writes nothing', () => {
    const dir = scratchDir();
    const result = dfcliOk(['init', '--demo=list'], { cwd: dir });

    for (const pack of ['recipe-box', 'expenses', 'livescores', 'marketplace', 'none']) {
      expect(result.stdout).toContain(pack);
    }
    expect(existsSync(path.join(dir, '.decision-forge'))).toBe(false);
    rmSync(dir, { recursive: true, force: true });
  });

  test('init --demo seeds a pack and the seeded corpus lints clean', () => {
    const dir = initProjectWithDemo('recipe-box');
    const adrDir = path.join(dir, 'docs', 'adr');
    const adrFiles = readdirSync(adrDir, { withFileTypes: true })
      .filter(entry => entry.isFile() && entry.name.endsWith('.md') && entry.name !== 'README.md')
      .map(entry => entry.name);
    expect(adrFiles).toHaveLength(8);
    expect(existsSync(path.join(adrDir, 'README.md'))).toBe(true);
    expect(readFileSync(path.join(adrDir, 'README.md'), 'utf8')).toContain('Do not treat these ADRs');

    const lint = dfcliOk(['adr', 'lint'], { cwd: dir });
    expect(lint.stdout).toContain('8 files checked: 8 OK, 0 Failed');

    const list = dfcliOk(['adr', 'list'], { cwd: dir });
    expect(list.stdout).toContain('Build recipe-box as a Laravel monolith');
    rmSync(dir, { recursive: true, force: true });
  });

  test('init --demo=marketplace seeds the 160 ADR pack and lints clean', () => {
    const dir = initProjectWithDemo('marketplace');
    const adrDir = path.join(dir, 'docs', 'adr');
    const adrCount = readdirSync(adrDir, { withFileTypes: true })
      .filter(entry => entry.isFile() && entry.name.endsWith('.md') && entry.name !== 'README.md').length;
    expect(adrCount).toBe(160);

    const lint = dfcliOk(['adr', 'lint'], { cwd: dir });
    expect(lint.stdout).toContain('160 files checked: 160 OK, 0 Failed');
    rmSync(dir, { recursive: true, force: true });
  });

  test('every demo pack matches its manifest status histogram', () => {
    const packs = [
      { id: 'recipe-box', counts: { accepted: 6, superseded: 1, rejected: 1 } },
      { id: 'expenses', counts: { accepted: 13, superseded: 2, rejected: 1, deprecated: 1, proposed: 1 } },
      { id: 'livescores', counts: { accepted: 34, superseded: 7, rejected: 4, deprecated: 3, proposed: 2 } },
      { id: 'marketplace', counts: { accepted: 110, superseded: 25, rejected: 12, deprecated: 8, proposed: 5 } },
    ];

    for (const pack of packs) {
      const dir = initProjectWithDemo(pack.id);
      try {
        const output = dfcliOk(['adr', 'list', '--format', 'json'], { cwd: dir }).stdout;
        const items = JSON.parse(output) as { Title: string; Status: string }[];
        const total = Object.values(pack.counts).reduce((sum, count) => sum + count, 0);
        expect(items, pack.id).toHaveLength(total);

        const actual: Record<string, number> = {};
        for (const item of items) actual[item.Status] = (actual[item.Status] ?? 0) + 1;
        for (const [status, count] of Object.entries(pack.counts)) {
          expect(actual[status] ?? 0, `${pack.id} ${status}`).toBe(count);
        }
      } finally {
        rmSync(dir, { recursive: true, force: true });
      }
    }
  });

  test('init --demo=none behaves like a plain init', () => {
    const dir = scratchDir();
    dfcliOk(['init', '--demo=none'], { cwd: dir });
    expect(existsSync(path.join(dir, '.decision-forge', 'config.yml'))).toBe(true);
    expect(readdirSync(path.join(dir, 'docs', 'adr')).filter(name => name.endsWith('.md'))).toEqual([]);
    expect(existsSync(path.join(dir, 'docs', 'adr', 'README.md'))).toBe(false);
    rmSync(dir, { recursive: true, force: true });
  });

  test('init rejects an unknown demo pack and a second seeding', () => {
    const dir = scratchDir();
    const unknown = dfcli(['init', '--demo=php'], { cwd: dir });
    expect(unknown.status).toBe(1);
    expect(unknown.stderr).toContain('unknown demo pack');
    expect(unknown.stderr).toContain('recipe-box');
    expect(existsSync(path.join(dir, '.decision-forge'))).toBe(false);

    const seeded = initProjectWithDemo('recipe-box');
    const again = dfcli(['init', '--demo=expenses'], { cwd: seeded });
    expect(again.status).toBe(1);
    expect(again.stderr).toContain('project already initialized');
    rmSync(dir, { recursive: true, force: true });
    rmSync(seeded, { recursive: true, force: true });
  });

  test('init --demo refuses an ADR directory that already holds ADRs', () => {
    const dir = scratchDir();
    const adrDir = path.join(dir, 'docs', 'adr');
    mkdirSync(adrDir, { recursive: true });
    writeFileSync(path.join(adrDir, 'keep.md'), '# Existing decision\n');

    const result = dfcli(['init', '--demo=recipe-box'], { cwd: dir });
    expect(result.status).toBe(1);
    expect(result.stderr).toContain('already contains ADRs');
    expect(existsSync(path.join(dir, '.decision-forge', 'config.yml'))).toBe(false);
    expect(readdirSync(adrDir)).toEqual(['keep.md']);
    rmSync(dir, { recursive: true, force: true });
  });

  test('adr commands fail outside an initialized project', () => {
    const dir = scratchDir();
    const result = dfcli(['adr', 'list'], { cwd: dir });
    expect(result.status).toBe(1);
    expect(result.stderr).toContain("Run 'dfcli init' first");
    rmSync(dir, { recursive: true, force: true });
  });

  test('adr --project-root addresses an explicit project and walk-up finds it', () => {
    const dir = initProject();
    createAdr(dir, 'CLI scoped adr');

    // Explicit --project-root from an unrelated working directory.
    const viaFlag = dfcliOk(['adr', '--project-root', dir, 'list'], { cwd: os.tmpdir() });
    expect(viaFlag.stdout).toContain('CLI scoped adr');

    // Walk-up discovery from a nested directory inside the project.
    const nested = path.join(dir, 'docs', 'adr', 'templates');
    const viaWalkUp = dfcliOk(['adr', 'list'], { cwd: nested });
    expect(viaWalkUp.stdout).toContain('CLI scoped adr');
  });

  test('adr create validates flags and templates', () => {
    const dir = initProject();

    // No TTY in the spawned process: interactive prompts must be refused.
    const noTty = dfcli(['adr', 'create'], { cwd: dir });
    expect(noTty.status).toBe(1);
    expect(noTty.stderr).toContain('TTY');

    const unknownTemplate = dfcli(
      ['adr', 'create', '--title', 'X', '--template', 'Nope', '--no-edit', '--no-lint'],
      { cwd: dir },
    );
    expect(unknownTemplate.status).toBe(1);
    expect(unknownTemplate.stderr).toContain('not found');

    // --no-edit returns before the lint step: a non-interactive create is
    // silent about lint findings (they surface via `adr lint`).
    const created = dfcliOk(['adr', 'create', '--title', 'Lint me', '--template', 'Default ADR template', '--no-edit'], { cwd: dir });
    expect(created.stdout).toContain('Created ADR:');
    expect(created.stderr).toBe('');
    expect(readdirSync(path.join(dir, 'docs', 'adr')).some(file => file.startsWith('lint-me_'))).toBe(true);
  });

  test('adr edit opens $EDITOR, normalizes adr:// links, and lints', () => {
    const dir = initProject();
    const firstPath = createAdr(dir, 'Edit target adr');
    const secondPath = createAdr(dir, 'Link source adr');

    // dfcli word-splits $EDITOR without shell quoting, so the script path
    // must not contain spaces.
    const fixEnv = {
      VISUAL: '',
      EDITOR: `node ${fakeEditorPath}`,
    };
    const prefix = path.basename(firstPath).replace(/^edit-target-adr_/, '').slice(0, 8);
    const fixed = dfcliOk(['adr', 'edit', prefix], { cwd: dir, env: fixEnv });
    expect(fixed.stdout).toContain('OK');
    expect(readFileSync(firstPath, 'utf8')).toContain('editor@example.com');

    const secondName = path.basename(secondPath);
    const secondUuid = secondName.replace(/^link-source-adr_/, '').replace(/\.md$/, '');
    const appendEnv = {
      VISUAL: '',
      EDITOR: `node ${fakeEditorPath}`,
      FAKE_EDITOR_MODE: 'append',
      FAKE_EDITOR_TEXT: `\n[See the source](adr://${secondUuid}/link-source-adr.md)`,
    };
    const edited = dfcliOk(['adr', 'edit', prefix], { cwd: dir, env: appendEnv });
    expect(edited.stdout).toContain('OK');

    // The adr:// link must have been normalized to the on-disk relative form.
    const content = readFileSync(firstPath, 'utf8');
    expect(content).toContain(`[See the source](link-source-adr_${secondUuid}.md)`);
    expect(content).not.toContain('adr://');
  });

  test('adr edit without $EDITOR fails with an actionable message', () => {
    const dir = initProject();
    const createdPath = createAdr(dir, 'No editor adr');
    const prefix = path.basename(createdPath).replace(/^no-editor-adr_/, '').slice(0, 8);

    const result = dfcli(['adr', 'edit', prefix, '--no-lint'], { cwd: dir, env: { VISUAL: '', EDITOR: '' } });
    expect(result.status).toBe(1);
    expect(result.stderr).toContain('set $EDITOR or $VISUAL');
  });

  test('adr edit and lint resolve UUID prefixes and reject unknown ones', () => {
    const dir = initProject();
    const createdPath = createAdr(dir, 'Prefix adr');
    const uuid = path.basename(createdPath).replace(/^prefix-adr_/, '').replace(/\.md$/, '');

    // Lint only passes once the placeholder role members are fixed.
    dfcliOk(['adr', 'edit', uuid.slice(0, 6)], {
      cwd: dir,
      env: { VISUAL: '', EDITOR: `node ${fakeEditorPath}` },
    });
    const byPrefix = dfcliOk(['adr', 'lint', uuid.slice(0, 6)], { cwd: dir });
    expect(byPrefix.stdout).toContain('OK');

    const missing = dfcli(['adr', 'edit', 'deadbeef', '--no-lint'], { cwd: dir });
    expect(missing.status).toBe(1);
    expect(missing.stderr).toContain('no ADR with UUID prefix "deadbeef"');
  });

  test('adr lint reports findings and a summary across the corpus', () => {
    const dir = initProject();
    createAdr(dir, 'Unfixed adr');

    const result = dfcli(['adr', 'lint'], { cwd: dir });
    expect(result.status).toBe(1);
    expect(result.stdout).toContain('1 file checked');
    expect(result.stderr.toLowerCase()).toContain('placeholder');

    const verbose = dfcli(['adr', 'lint', '--verbose'], { cwd: dir });
    expect(verbose.status).toBe(1);
    expect(verbose.stderr).toContain('issue');
  });

  test('adr label set validates the project taxonomy and writes frontmatter', () => {
    const dir = initProject();
    const createdPath = createAdr(dir, 'Label target adr');
    const uuid = /([0-9a-f-]{36})\.md$/.exec(createdPath)?.[1];
    expect(uuid).toBeTruthy();
    const prefix = uuid?.slice(0, 8) ?? '';

    const set = dfcliOk(['adr', 'label', 'set', prefix, '--label', 'Data', '--label', 'Technology'], { cwd: dir });
    expect(set.stdout).toContain('labels = Data, Technology');
    expect(readFileSync(createdPath, 'utf8')).toContain('labels:');

    const dryRun = dfcliOk(['adr', 'label', 'apply', '--all', '--heuristic', '--dry-run'], { cwd: dir });
    expect(dryRun.stdout).toContain('Label target adr:');

    const unknown = dfcli(['adr', 'label', 'set', prefix, '--label', 'Bogus'], { cwd: dir });
    expect(unknown.status).toBe(1);
    expect(unknown.stderr).toContain('not defined');
  });

  test('adr lint fails on missing and unreferenced attachments', () => {
    const dir = initProject();
    const adrDir = path.join(dir, 'docs', 'adr');
    const adrFile = createAdr(dir, 'Attachment lint target');
    const uuid = /([0-9a-f-]{36})\.md$/.exec(adrFile)?.[1];
    expect(uuid).toBeTruthy();
    writeFileSync(
      adrFile,
      `${readFileSync(adrFile, 'utf8')}\n![gone](attachments/${uuid}/missing.png)\n`,
    );
    const missing = dfcli(['adr', 'lint', '--json'], { cwd: dir });
    expect(missing.status).toBe(1);
    expect(missing.stdout).toContain('"Code": "attachmentTargetNotFound"');

    mkdirSync(path.join(adrDir, 'attachments', uuid ?? ''), { recursive: true });
    writeFileSync(path.join(adrDir, 'attachments', uuid ?? '', 'orphan.png'), Buffer.from([0x89, 0x50, 0x4e, 0x47]));
    const unreferenced = dfcli(['adr', 'lint', '--json'], { cwd: dir });
    expect(unreferenced.status).toBe(1);
    expect(unreferenced.stdout).toContain('"Code": "attachmentUnreferenced"');
  });
});

test.describe('dfcli cleanup', () => {
  function scratchProject(): { dir: string; adrDir: string } {
    const dir = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-cleanup-'));
    dfcliOk(['init'], { cwd: dir });
    return { dir, adrDir: path.join(dir, 'docs', 'adr') };
  }

  test('no scope prints the inventory and deletes nothing', () => {
    const { dir } = scratchProject();
    const cacheDir = path.join(dir, 'docs', 'adr', '.embeddings');
    mkdirSync(cacheDir, { recursive: true });
    const cacheFile = path.join(cacheDir, 'kept_11111111-1111-4111-8111-111111111111.embedding.json');
    writeFileSync(cacheFile, '{}');

    const result = dfcliOk(['cleanup'], { cwd: dir });
    expect(result.stdout).toContain('cache');
    expect(result.stdout).toContain('Nothing was deleted');
    expect(existsSync(cacheFile)).toBe(true);
  });

  test('--cache --yes removes caches but never ADR files', () => {
    const { dir, adrDir } = scratchProject();
    const created = dfcliOk(
      ['adr', 'create', '--title', 'Keep me', '--template', 'Default ADR template', '--no-edit', '--no-lint'],
      { cwd: dir },
    );
    const adrFile = created.stdout.trim().replace(/^Created ADR:\s*/, '');
    const cacheDir = path.join(adrDir, '.embeddings');
    mkdirSync(cacheDir, { recursive: true });
    const cacheFile = path.join(cacheDir, path.basename(adrFile));
    writeFileSync(cacheFile, '{}');

    const result = dfcliOk(['cleanup', '--cache', '--yes'], { cwd: dir });
    expect(result.stdout).toContain('deleted cache');
    expect(existsSync(cacheFile)).toBe(false);
    expect(existsSync(adrFile)).toBe(true);
  });

  test('--orphans removes ownerless folders and legacy flat files only', () => {
    const { dir, adrDir } = scratchProject();
    const created = dfcliOk(
      ['adr', 'create', '--title', 'Attachment cleanup target', '--template', 'Default ADR template', '--no-edit', '--no-lint'],
      { cwd: dir },
    );
    const adrFile = created.stdout.trim().replace(/^Created ADR:\s*/, '');
    const uuid = /([0-9a-f-]{36})\.md$/.exec(adrFile)?.[1];
    expect(uuid).toBeTruthy();
    const ownerDir = path.join(adrDir, 'attachments', uuid ?? '');
    mkdirSync(ownerDir, { recursive: true });
    const referenced = path.join(ownerDir, 'referenced.png');
    writeFileSync(referenced, Buffer.from([0x89, 0x50, 0x4e, 0x47]));
    writeFileSync(adrFile, `${readFileSync(adrFile, 'utf8')}\n![ref](attachments/${uuid}/referenced.png)\n`);

    const orphanDir = path.join(adrDir, 'attachments', '22222222-2222-4222-8222-222222222222');
    mkdirSync(orphanDir, { recursive: true });
    writeFileSync(path.join(orphanDir, 'old.png'), Buffer.from([0x89, 0x50, 0x4e, 0x47]));
    const legacy = path.join(adrDir, 'attachments', 'legacy.png');
    writeFileSync(legacy, Buffer.from([0x89, 0x50, 0x4e, 0x47]));

    dfcliOk(['cleanup', '--orphans', '--yes'], { cwd: dir });
    expect(existsSync(referenced)).toBe(true);
    expect(existsSync(orphanDir)).toBe(false);
    expect(existsSync(legacy)).toBe(false);
  });

  test('destructive cleanup without a terminal needs --yes', () => {
    const { dir } = scratchProject();
    const result = dfcli(['cleanup', '--cache'], { cwd: dir });
    expect(result.status).not.toBe(0);
    expect(result.stderr).toContain('confirmation required');
  });

  /**
   * Seeds the chat-state layout the app itself writes: a transcript, one
   * pending change chain with its group, and the UI-state preference file
   * (which cleanup must never delete).
   */
  function seedChatState(dir: string, pending = true): { chatDir: string; changesDir: string; uiState: string } {
    const chatDir = path.join(dir, '.decision-forge', 'chat');
    const changesDir = path.join(chatDir, 'changes');
    mkdirSync(path.join(changesDir, 'groups'), { recursive: true });
    writeFileSync(
      path.join(chatDir, 'transcript.jsonl'),
      `${JSON.stringify({ role: 'user', content: 'seed the chat transcript', timestamp: new Date().toISOString() })}\n`,
    );

    const adrUuid = '11111111-1111-4111-8111-111111111111';
    const recordId = 'aaaaaaaa-0000-4000-8000-000000000001';
    const groupId = 'bbbbbbbb-0000-4000-8000-000000000002';
    const blockId = 'cccccccc-0000-4000-8000-000000000003';
    const oldText = '## Decision\n\nKeep the original text.';
    const newText = '## Decision\n\nUse SQLite with WAL mode.';
    writeFileSync(
      path.join(changesDir, `adr-${adrUuid}.json`),
      `${JSON.stringify({
        id: `adr-${adrUuid}`,
        target: 'adr',
        adrUuid,
        path: `docs/adr/seed-target_${adrUuid}.md`,
        baseContent: `## Context\n\nSeed context.\n\n${oldText}`,
        currentETag: 'seed-etag',
        updatedAt: new Date().toISOString(),
        records: [
          {
            id: recordId,
            chainId: `adr-${adrUuid}`,
            groupId,
            runId: 'seed-run',
            turnId: 'seed-turn',
            timestamp: new Date().toISOString(),
            operation: 'update',
            target: 'adr',
            path: `docs/adr/seed-target_${adrUuid}.md`,
            adrUuid,
            preContent: `## Context\n\nSeed context.\n\n${oldText}`,
            postContent: `## Context\n\nSeed context.\n\n${newText}`,
            preETag: 'seed-etag',
            postETag: 'seed-etag-2',
            blocks: [
              {
                id: blockId,
                path: `docs/adr/seed-target_${adrUuid}.md`,
                oldStartLine: 5,
                oldLineCount: 1,
                newStartLine: 5,
                newLineCount: 1,
                oldText,
                newText,
                state: pending ? 'pending' : 'kept',
              },
            ],
            diff: `-${oldText}\n+${newText}`,
            added: 1,
            removed: 1,
            applied: true,
          },
        ],
      }, null, 2)}\n`,
    );
    writeFileSync(
      path.join(changesDir, 'groups', `${groupId}.json`),
      `${JSON.stringify({
        id: groupId,
        summary: 'Seed the cleanup change store',
        runId: 'seed-run',
        turnId: 'seed-turn',
        timestamp: new Date().toISOString(),
        recordIds: [recordId],
      }, null, 2)}\n`,
    );

    const uiState = userSettingsPath(dir, 'ui-state.yml');
    writeFileSync(uiState, 'theme: dark\nlanguage: de\neditorMode: markdown\neditorTab: preview\nchatMode: read\n');
    return { chatDir, changesDir, uiState };
  }

  test('no scope lists chat-state in the inventory and deletes nothing', () => {
    const { dir } = scratchProject();
    const seeded = seedChatState(dir);

    const result = dfcliOk(['cleanup'], { cwd: dir });
    expect(result.stdout).toContain('chat-state');
    expect(result.stdout).toContain('Nothing was deleted');
    expect(existsSync(path.join(seeded.chatDir, 'transcript.jsonl'))).toBe(true);
    expect(existsSync(path.join(seeded.changesDir, 'adr-11111111-1111-4111-8111-111111111111.json'))).toBe(true);
    expect(existsSync(seeded.uiState)).toBe(true);
  });

  test('--chat-state --dry-run reports the store and keeps every file', () => {
    const { dir } = scratchProject();
    const seeded = seedChatState(dir);

    const result = dfcliOk(['cleanup', '--chat-state', '--dry-run'], { cwd: dir });
    expect(result.stdout).toContain('would delete chat-state');
    expect(existsSync(path.join(seeded.chatDir, 'transcript.jsonl'))).toBe(true);
    expect(existsSync(path.join(seeded.changesDir, 'adr-11111111-1111-4111-8111-111111111111.json'))).toBe(true);
    expect(existsSync(seeded.uiState)).toBe(true);
  });

  test('--chat-state --yes removes the transcript and change store but not preferences', () => {
    const { dir } = scratchProject();
    const seeded = seedChatState(dir, false);

    const result = dfcliOk(['cleanup', '--chat-state', '--yes'], { cwd: dir });
    expect(result.stdout).toContain('deleted chat-state');
    expect(existsSync(seeded.chatDir)).toBe(false);
    expect(existsSync(seeded.uiState)).toBe(true);
  });

  test('--all includes chat-state alongside the other scopes', () => {
    const { dir } = scratchProject();
    const seeded = seedChatState(dir, false);
    const cacheDir = path.join(dir, 'docs', 'adr', '.embeddings');
    mkdirSync(cacheDir, { recursive: true });
    writeFileSync(path.join(cacheDir, 'cached.embedding.json'), '{}');

    const result = dfcliOk(['cleanup', '--all', '--yes'], { cwd: dir });
    expect(result.stdout).toContain('deleted cache');
    expect(result.stdout).toContain('deleted chat-state');
    expect(existsSync(seeded.chatDir)).toBe(false);
    expect(existsSync(seeded.uiState)).toBe(true);
  });

  test('--chat-state refuses pending changes unless --force', () => {
    const { dir } = scratchProject();
    const seeded = seedChatState(dir, true);

    const refused = dfcli(['cleanup', '--chat-state', '--yes'], { cwd: dir });
    expect(refused.status).not.toBe(0);
    expect(`${refused.stdout}\n${refused.stderr}`).toMatch(/pending/i);
    expect(`${refused.stdout}\n${refused.stderr}`).toContain('--force');
    expect(existsSync(path.join(seeded.chatDir, 'transcript.jsonl'))).toBe(true);
    expect(existsSync(path.join(seeded.changesDir, 'adr-11111111-1111-4111-8111-111111111111.json'))).toBe(true);
  });

  test('--force settles pending changes as kept and then removes the store', () => {
    const { dir } = scratchProject();
    const seeded = seedChatState(dir, true);
    const adrPath = path.join(dir, 'docs', 'adr', 'seed-target_11111111-1111-4111-8111-111111111111.md');
    writeFileSync(adrPath, '## Context\n\nSeed context.\n\n## Decision\n\nUse SQLite with WAL mode.\n');

    const forced = dfcliOk(['cleanup', '--chat-state', '--force', '--yes'], { cwd: dir });
    expect(`${forced.stdout}\n${forced.stderr}`).toMatch(/settled|kept/i);
    expect(existsSync(seeded.chatDir)).toBe(false);
    expect(existsSync(seeded.uiState)).toBe(true);
    // Settling never rewrites content: the applied bytes stay on disk.
    expect(readFileSync(adrPath, 'utf8')).toContain('Use SQLite with WAL mode.');
  });
});

test.describe('dfcli adr lint --fix', () => {
  function createCleanADR(dir: string, title: string): string {
    const created = dfcliOk(
      ['adr', 'create', '--title', title, '--template', 'Default ADR template', '--no-edit', '--no-lint'],
      { cwd: dir },
    );
    const targetFile = created.stdout.trim().replace(/^Created ADR:\s*/, '');
    // Make the draft lint-clean: the template ships placeholder role members
    // and placeholder Relations links.
    const text = readFileSync(targetFile, 'utf8')
      .replaceAll('<Full Name>', 'Clean Person')
      .replaceAll('<email@example.com>', 'clean@example.com')
      .split('\n')
      .filter(line => !line.startsWith('- [related-adr]'))
      .join('\n');
    writeFileSync(targetFile, text);
    return targetFile;
  }

  test('renames a stale filename and rewrites links by UUID in one run', () => {
    const dir = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-fix-'));
    dfcliOk(['init'], { cwd: dir });
    const targetFile = createCleanADR(dir, 'Original Target');
    const sourceFile = createCleanADR(dir, 'Reference Source');
    const adrDir = path.join(dir, 'docs', 'adr');
    const targetName = path.basename(targetFile);
    const staleName = targetName.replace(/^original-target_/, 'stale-name_');
    const uuid = targetName.slice(targetName.lastIndexOf('_') + 1);
    const stalePath = path.join(adrDir, staleName);
    renameSync(targetFile, stalePath);
    appendFileSync(sourceFile, `\nSee [the target](${staleName}).\n`);

    const fixed = dfcliOk(['adr', 'lint', '--fix'], { cwd: dir });
    expect(fixed.stdout).toContain(`renamed ${staleName} -> ${targetName}`);
    expect(fixed.stdout).toMatch(/rewrote references in .*reference-source_/);
    expect(readFileSync(sourceFile, 'utf8')).toContain(`(${targetName})`);
    expect(uuid.length).toBeGreaterThan(0);
    dfcliOk(['adr', 'lint'], { cwd: dir });
  });

  test('repairs a link to a renamed ADR by UUID', () => {
    const dir = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-refs-'));
    dfcliOk(['init'], { cwd: dir });
    const targetFile = createCleanADR(dir, 'Original Target');
    const sourceFile = createCleanADR(dir, 'Reference Source');
    const adrDir = path.join(dir, 'docs', 'adr');
    const targetName = path.basename(targetFile);
    const renamedName = targetName.replace(/^original-target_/, 'renamed-target_');
    renameSync(targetFile, path.join(adrDir, renamedName));
    writeFileSync(
      path.join(adrDir, renamedName),
      readFileSync(path.join(adrDir, renamedName), 'utf8').replace('# Original Target', '# Renamed Target'),
    );
    appendFileSync(sourceFile, `\nSee [the target](${targetName}).\n`);

    const repaired = dfcliOk(['adr', 'lint', '--fix'], { cwd: dir });
    expect(repaired.stdout).toMatch(/rewrote references in .*reference-source_/);
    expect(readFileSync(sourceFile, 'utf8')).toContain(`(${renamedName})`);
    dfcliOk(['adr', 'lint'], { cwd: dir });
  });

  test('repairs a stored web URL to an ADR without touching foreign or attachment links', () => {
    const dir = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-selfurl-'));
    dfcliOk(['init'], { cwd: dir });
    const targetFile = createCleanADR(dir, 'Original Target');
    const sourceFile = createCleanADR(dir, 'Reference Source');
    const targetName = path.basename(targetFile);
    const targetUuid = targetName.slice(targetName.lastIndexOf('_') + 1).replace(/\.md$/, '');
    const selfUrl = `http://127.0.0.1:59792/adrs/${targetUuid}_original-target#decision`;
    const foreign = 'https://other.example.com/adrs/33333333-3333-4333-8333-333333333333_foreign';
    const attachment = `https://adr.example.com/adr/attachments/diagram_${targetUuid}.png`;
    appendFileSync(
      sourceFile,
      `\nSee [the target](${selfUrl}).\n\n[foreign](${foreign})\n\n![diagram](${attachment})\n`,
    );

    const warning = dfcli(['adr', 'lint'], { cwd: dir });
    expect(warning.status).toBe(0);
    expect(warning.stderr).toContain('uses a web URL');

    const strict = dfcli(['adr', 'lint', '--strict'], { cwd: dir });
    expect(strict.status).not.toBe(0);

    const fixed = dfcliOk(['adr', 'lint', '--fix'], { cwd: dir });
    expect(fixed.stdout).toMatch(/rewrote references in .*reference-source_/);
    const repaired = readFileSync(sourceFile, 'utf8');
    expect(repaired).toContain(`(${targetName}#decision)`);
    expect(repaired).toContain(foreign);
    expect(repaired).toContain(attachment);
    expect(repaired).not.toContain(selfUrl);

    dfcliOk(['adr', 'lint', '--strict'], { cwd: dir });
  });

  test('llms generate and check write accepted closure, labels, and AGENTS snippet', () => {
    const dir = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-llms-'));
    dfcliOk(['init'], { cwd: dir });
    const adrDir = path.join(dir, 'docs', 'adr');
    const acceptedId = '11111111-1111-4111-8111-111111111111';
    const deprecatedId = '22222222-2222-4222-8222-222222222222';
    const rejectedId = '33333333-3333-4333-8333-333333333333';
    const proposedId = '44444444-4444-4444-8444-444444444444';
    const acceptedName = `current_${acceptedId}.md`;
    const deprecatedName = `old_${deprecatedId}.md`;
    const rejectedName = `rejected_${rejectedId}.md`;
    const proposedName = `unrelated_${proposedId}.md`;
    writeFileSync(
      path.join(adrDir, acceptedName),
      `---
id: ${acceptedId}
status: accepted
supersededBy: ""
date: 2026-01-03
decision-makers:
  - name: Alice
    email: alice@example.com
notes: ""
labels:
  - Security
  - Data
---

# Current Decision

See [Old Decision](${deprecatedName}).
`,
    );
    writeFileSync(
      path.join(adrDir, deprecatedName),
      `---
id: ${deprecatedId}
status: deprecated
supersededBy: ""
date: 2026-01-02
decision-makers:
  - name: Alice
    email: alice@example.com
notes: ""
---

# Old Decision

See [Rejected Decision](${rejectedName}).
`,
    );
    writeFileSync(
      path.join(adrDir, rejectedName),
      `---
id: ${rejectedId}
status: rejected
supersededBy: ""
date: 2026-01-01
decision-makers:
  - name: Alice
    email: alice@example.com
notes: ""
---

# Rejected Decision
`,
    );
    writeFileSync(
      path.join(adrDir, proposedName),
      `---
id: ${proposedId}
status: proposed
supersededBy: ""
date: 2026-01-04
decision-makers:
  - name: Alice
    email: alice@example.com
notes: ""
---

# Unrelated Proposed
`,
    );

    const missing = dfcli(['llms', 'check'], { cwd: dir });
    expect(missing.status).not.toBe(0);
    expect(`${missing.stdout}\n${missing.stderr}`).toContain('missing');

    const target = path.join(adrDir, 'llms.txt');
    writeFileSync(target, 'stale');
    const stale = dfcli(['llms', 'check'], { cwd: dir });
    expect(stale.status).not.toBe(0);
    expect(`${stale.stdout}\n${stale.stderr}`).toContain('out of date');

    const generated = dfcliOk(['llms', 'generate'], { cwd: dir });
    expect(generated.stdout).toContain('Wrote docs/adr/llms.txt');
    expect(generated.stdout).toContain('Add this to AGENTS.md:');
    expect(generated.stdout).toContain('read `docs/adr/llms.txt` first');
    const text = readFileSync(target, 'utf8');
    expect(text).toContain('# Architecture Decisions');
    expect(text).toContain('Only accepted ADRs are binding');
    expect(text).toContain('Auto-generated by DecisionForge. Do not edit manually');
    expect(text).toContain(`- [Current Decision](${acceptedName}) — 2026-01-03 · Data, Security`);
    expect(text).toContain(`- [Old Decision](${deprecatedName}) — 2026-01-02`);
    expect(text).toContain(`- [Rejected Decision](${rejectedName}) — 2026-01-01`);
    expect(text).not.toContain('Unrelated Proposed');
    expect(text).not.toContain('exported from DecisionForge on');

    const unchanged = dfcliOk(['llms', 'generate'], { cwd: dir });
    expect(unchanged.stdout).toContain('Unchanged docs/adr/llms.txt');
    dfcliOk(['llms', 'check'], { cwd: dir });

    writeFileSync(target, 'manual edit');
    const outOfDate = dfcli(['llms', 'check'], { cwd: dir });
    expect(outOfDate.status).not.toBe(0);
    expect(`${outOfDate.stdout}\n${outOfDate.stderr}`).toContain('out of date');
  });

  test('static site export writes a portable, machine-readable site', () => {
    const root = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-export-'));
    const dir = path.join(root, 'project');
    mkdirSync(dir, { recursive: true });
    dfcliOk(['init'], { cwd: dir });
    createCleanADR(dir, 'Exportable Decision');
    const out = path.join(root, 'published');

    const result = dfcliOk(
      ['export', 'site', '--out', out, '--status', 'all', '--summaries', 'off', '--no-javascript', '--json'],
      { cwd: dir },
    );
    const body = JSON.parse(result.stdout) as { Included: unknown[]; Files: string[] };
    expect(body.Included.length).toBeGreaterThan(0);
    expect(result.stderr).toContain('public, unauthenticated copy');
    expect(result.stdout).toContain('assets/site.css');

    expect(existsSync(path.join(out, 'index.html'))).toBe(true);
    expect(existsSync(path.join(out, 'index.json'))).toBe(true);
    expect(existsSync(path.join(out, 'llms.txt'))).toBe(true);
    expect(existsSync(path.join(out, 'export-manifest.json'))).toBe(true);
    expect(readFileSync(path.join(out, 'index.html'), 'utf8')).toContain('Exportable Decision');
    expect(readFileSync(path.join(out, 'index.html'), 'utf8')).not.toContain('<script');
    expect(readFileSync(path.join(out, 'llms.txt'), 'utf8')).toContain('Exportable Decision');
  });

  test('static site export allows an empty project subdirectory and rejects non-empty output', () => {
    const root = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-export-in-project-'));
    try {
      const dir = path.join(root, 'project');
      mkdirSync(dir, { recursive: true });
      dfcliOk(['init'], { cwd: dir });
      createCleanADR(dir, 'Project Site Decision');
      const out = path.join(dir, '_site', 'adr');

      dfcliOk(
        ['export', 'site', '--out', out, '--status', 'all', '--summaries', 'off'],
        { cwd: dir },
      );
      expect(existsSync(path.join(out, 'index.html'))).toBe(true);

      const refused = dfcli(
        ['export', 'site', '--out', out, '--status', 'all', '--summaries', 'off'],
        { cwd: dir },
      );
      expect(refused.status).not.toBe(0);
      expect(`${refused.stdout}\n${refused.stderr}`).toContain('not empty');

      const forced = dfcliOk(
        ['export', 'site', '--out', out, '--status', 'all', '--summaries', 'off', '--force'],
        { cwd: dir },
      );
      expect(forced.stdout).toContain('Exported');

      const foreign = path.join(dir, 'site-foreign');
      mkdirSync(foreign, { recursive: true });
      writeFileSync(path.join(foreign, 'keep.txt'), 'keep');
      const foreignRefused = dfcli(
        ['export', 'site', '--out', foreign, '--status', 'all', '--summaries', 'off'],
        { cwd: dir },
      );
      expect(foreignRefused.status).not.toBe(0);
      expect(`${foreignRefused.stdout}\n${foreignRefused.stderr}`).toContain('not empty');
      expect(readFileSync(path.join(foreign, 'keep.txt'), 'utf8')).toBe('keep');
    } finally {
      rmSync(root, { recursive: true, force: true });
    }
  });
});
