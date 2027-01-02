import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { createServer } from 'node:http';
import os from 'node:os';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { afterAll, beforeAll, expect, test } from '@playwright/test';
import {
  adrPayload,
  apiFetch,
  clearChatHistory,
  createAdr,
  deleteAdr,
  deleteAiKey,
  deleteWebSearchKey,
  getAdr,
  getAbout,
  getAiKeyStatus,
  getChange,
  getChatHistory,
  getConfig,
  getLint,
  fixLint,
  getUiState,
  getWebSearchKeyStatus,
  getTemplate,
  keepAllChanges,
  keepChange,
  listAdrs,
  listAiModels,
  listChanges,
  patchUiState,
  postChatAnswer,
  postChatDecision,
  postChatStream,
  postChatTurn,
  resetTemplate,
  restoreChange,
  revertAllChanges,
  revertBlock,
  revertChange,
  revertGroup,
  setAiKey,
  setWebSearchKey,
  testAiProvider,
  updateAdr,
  updateConfig,
  updateTemplate,
  validateAdr,
  type AiModel,
  type AiTestResult,
  type ChangeGroupBody,
  type ChangeRecordBody,
  type ConfigBody,
  type UiStateBody,
  type WebSearchKeyStatus,
} from '../helpers/api';
import { loadState, userSettingsPath } from '../helpers/runtime';
import version from '../../../version.json';
import { startServer } from '../helpers/server';

function linkDirectoryForLinkTest(target: string, link: string): void {
  if (process.platform === 'win32') {
    const result = spawnSync('cmd', ['/c', 'mklink', '/J', link, target], { encoding: 'utf8' });
    if (result.status !== 0) {
      throw new Error(`mklink /J failed: ${result.stdout}${result.stderr}`);
    }
    return;
  }
  symlinkSync(target, link, 'dir');
}

/**
 * HTTP contract checks against the E2E server. Every mutation cleans up after
 * itself (created ADRs are deleted, config and template content restored) so
 * the shared project stays usable for the other specs regardless of order.
 */
test.describe('HTTP API contract', () => {
  const createdUuids: string[] = [];
  let originalConfig: ConfigBody | null = null;
  let originalTemplateContent = '';

  const EDIT_TARGET = '11111111-1111-4111-8111-111111111111';
  const SECOND_TARGET = '22222222-2222-4222-8222-222222222222';
  const THIRD_TARGET = '33333333-3333-4333-8333-333333333333';
  const NON_OVERLAP_TARGET = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
  const OVERLAP_TARGET = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
  const BLOCK_TARGET = '99999999-9999-4999-8999-999999999999';
  const FIXER_TARGET = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc';
  const MULTI_ALPHA = '44444444-4444-4444-8444-444444444444';
  const MULTI_BETA = '55555555-5555-4555-8555-555555555555';
  const BASE_BODY = '## Context\n\nOriginal context.\n\n## Decision\n\nKeep the original text.';
  const TEST_BODY = '## Context\n\nA test context.\n\n## Decision\n\nA test decision.\n\n## Consequences\n\nA test consequence.';

  // Tests share one project and one server. Every test starts from an empty
  // transcript and change store so a failed cleanup cannot leak a stale chain
  // into the next test.
  test.beforeEach(async () => {
    await clearChatHistory();
  });

  async function enableFakeChat(options: { sidecarAutoUpdate?: boolean } = {}): Promise<void> {
    const config = await getConfig();
    await updateConfig(
      {
        adrDir: config.body.adrDir,
        aiProvider: 'fake',
        templates: config.body.templates ?? [],
        aiEnabled: true,
        sidecarAutoUpdate: options.sidecarAutoUpdate,
      },
      config.etag,
    );
    await setAiKey('e2e-fake-key');
  }

  async function seedTarget(uuid: string, title: string, body = BASE_BODY): Promise<void> {
    if (!createdUuids.includes(uuid)) {
      createdUuids.push(uuid);
    }
    const current = await getAdr(uuid);
    if (current.status === 200) {
      await deleteAdr(uuid, current.etag);
    }
    const created = await createAdr({
      ...adrPayload({ id: uuid, title, status: 'accepted', body }),
    });
    expect(created.status).toBe(200);
  }

  async function removeInterviewAdr(): Promise<void> {
    const listing = await listAdrs();
    for (const item of listing.body.items.filter(entry => entry.title === 'E2E interview decision')) {
      const current = await getAdr(item.id);
      await deleteAdr(item.id, current.etag);
    }
  }

  async function resetTarget(uuid: string, title: string, body = BASE_BODY): Promise<void> {
    const current = await getAdr(uuid);
    if (current.status === 404) {
      await seedTarget(uuid, title, body);
      return;
    }
    expect(current.status).toBe(200);
    let restored = await updateAdr(uuid, { ...current.body, title, body }, current.etag);
    if (restored.status === 503) {
      // A just-finished run or a store rebuild can briefly answer 503; re-read
      // and retry once so the restoration remains deterministic.
      await new Promise(resolve => setTimeout(resolve, 300));
      const again = await getAdr(uuid);
      if (again.status === 200) {
        restored = await updateAdr(uuid, { ...again.body, title, body }, again.etag);
      }
    }
    expect(restored.status).toBe(200);
  }

  function changedRecord(turnEvents: Awaited<ReturnType<typeof postChatTurn>>['body'], groupId?: string): ChangeRecordBody {
    const applied = (turnEvents ?? []).filter(event => event.type === 'change.applied');
    expect(applied.length).toBeGreaterThan(0);
    const matching = groupId === undefined
      ? applied[0]
      : applied.find(event => event.change?.groupId === groupId);
    expect(matching?.change).toBeTruthy();
    const file = matching?.change?.files[0];
    expect(file).toBeTruthy();
    return {
      id: file!.id,
      groupId: file!.target === 'adr' ? matching!.change!.groupId : matching!.change!.groupId,
      path: file!.path,
      target: file!.target,
      operation: file!.operation,
      added: file!.added,
      removed: file!.removed,
      state: file!.state,
    };
  }

  function groupsWith(groups: ChangeGroupBody[], predicate: (record: ChangeRecordBody) => boolean): ChangeGroupBody[] {
    return groups.filter(group => (group.records ?? []).some(predicate));
  }

  beforeAll(async () => {
    const config = await getConfig();
    originalConfig = config.body;
    const template = await getTemplate();
    originalTemplateContent = template.body.content;
  });

  afterAll(async () => {
    await removeInterviewAdr();
    for (const uuid of createdUuids) {
      const current = await getAdr(uuid);
      if (current.status === 200) {
        await deleteAdr(uuid, current.etag);
      }
    }
    const config = await getConfig();
    if (originalConfig !== null && JSON.stringify(config.body) !== JSON.stringify(originalConfig)) {
      await updateConfig(
        {
          adrDir: originalConfig.adrDir,
          aiProvider: originalConfig.aiProvider,
          aiKeyScope: originalConfig.aiKeyScope,
          templates: originalConfig.templates ?? [],
          aiEnabled: originalConfig.aiEnabled,
          aiEmbeddingModel: originalConfig.aiEmbeddingModel,
          aiChatModel: originalConfig.aiChatModel,
          aiSummaryModel: originalConfig.aiSummaryModel,
          aiSearchModel: originalConfig.aiSearchModel,
          aiSearchPrompt: originalConfig.aiSearchPrompt,
          aiSearchAnswerPrompt: originalConfig.aiSearchAnswerPrompt,
          aiChatSystemPrompt: originalConfig.aiChatSystemPrompt,
          aiWebSearchProvider: originalConfig.aiWebSearchProvider,
        },
        config.etag,
      );
    }
    const template = await getTemplate();
    if (template.status === 200 && template.body.content !== originalTemplateContent) {
      await updateTemplate(originalTemplateContent, template.etag);
    }
    await deleteAiKey();
  });

  test('health, docs, SPA shell, and static endpoints', async () => {
    const health = await apiFetch<{ status: string }>('/api/health');
    expect(health.status).toBe(200);
    expect(health.body.status).toBe('healthy');

    const docs = await apiFetch<string>('/docs');
    expect(docs.status).toBe(200);
    expect(docs.text).toContain('/api/openapi.json');

    const index = await apiFetch<string>('/');
    expect(index.status).toBe(200);
    expect(index.text).toContain('<df-root');

    const logo = await fetch(`${loadState().baseUrl}/decision-forge.webp`);
    expect(logo.status).toBe(200);
    expect(logo.headers.get('content-type')).toBe('image/webp');
    await logo.arrayBuffer();

    const settings = await apiFetch<{ apiBaseUrl: string }>('/assets/settings.json');
    expect(settings.status).toBe(200);
    expect(settings.body.apiBaseUrl).toBe(loadState().baseUrl);

    const favicon = await apiFetch<string>('/favicon.ico');
    expect(favicon.status).toBe(204);

    const legacy = await apiFetch<string>('/api/20260101/adrs');
    expect(legacy.status).toBe(404);
  });

  test('about reports the version and embedded license notices', async () => {
    const about = await getAbout();
    expect(about.status).toBe(200);
    expect(about.body.name).toBe('DecisionForge');
    expect(about.body.version).toBe(String(version.version));
    expect(about.body.license).toBe('MIT');
    expect(about.body.source).toBe('https://github.com/romankreisel/decision-forge');
    expect(about.body.notices).toContain('DecisionForge third-party notices');
    expect(about.body.notices).toContain('github.com/spf13/cobra');
    expect(about.body.notices).toContain('@angular/core');
  });

  test('ADR create/get/update/delete with optimistic locking', async () => {
    const payload = adrPayload({ title: 'API roundtrip adr' });
    const created = await createAdr(payload);
    expect(created.status).toBe(200);
    expect(created.etag).not.toBe('');
    createdUuids.push(payload.id);

    const fetched = await getAdr(payload.id);
    expect(fetched.status).toBe(200);
    expect(fetched.body.title).toBe('API roundtrip adr');
    expect(fetched.etag).not.toBe('');

    const updated = await updateAdr(payload.id, { ...fetched.body, title: 'API roundtrip adr v2', status: 'accepted' }, fetched.etag);
    expect(updated.status).toBe(200);
    expect(updated.body.title).toBe('API roundtrip adr v2');
    expect(updated.body.status).toBe('accepted');
    expect(updated.etag).not.toBe(fetched.etag);

    const stale = await updateAdr(payload.id, { ...fetched.body, title: 'stale write' }, fetched.etag);
    expect(stale.status).toBe(412);

    // The path UUID wins: a different body id is ignored on update.
    const idIgnored = await updateAdr(
      payload.id,
      { ...updated.body, id: '00000000-0000-4000-8000-000000000000' },
      updated.etag,
    );
    expect(idIgnored.status).toBe(200);
    expect(idIgnored.body.id).toBe(payload.id);
    expect(await getAdr('00000000-0000-4000-8000-000000000000')).toMatchObject({ status: 404 });

    const deleted = await deleteAdr(payload.id, idIgnored.etag);
    expect(deleted.status).toBe(200);
    expect(deleted.body.deleted).toBe(true);

    const gone = await getAdr(payload.id);
    expect(gone.status).toBe(404);
    createdUuids.splice(createdUuids.indexOf(payload.id), 1);
  });

  test('project-defined labels round-trip and are listed', async () => {
    const payload = adrPayload({ title: 'Labelled adr', labels: ['Data', 'Technology'] });
    const created = await createAdr(payload);
    expect(created.status).toBe(200);
    expect(created.body.labels).toEqual(['Data', 'Technology']);
    createdUuids.push(payload.id);

    const listed = await listAdrs();
    expect(listed.body.items.find(item => item.id === payload.id)?.labels).toEqual(['Data', 'Technology']);
  });

  test('unknown project labels are rejected', async () => {
    const payload = adrPayload({ title: 'Unknown label adr', labels: ['Bogus'] });
    const findings = await validateAdr(payload);
    expect(findings.body ?? []).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ code: 'unknownLabel', severity: 'error', field: 'labels', target: 'Bogus' }),
      ]),
    );
    expect((await createAdr(payload)).status).toBe(400);
  });

  test('config exposes and updates the project label taxonomy', async () => {
    const config = await getConfig();
    expect(config.body.labels).toEqual(expect.arrayContaining(['Process', 'Technology']));

    const updated = await updateConfig(
      {
        adrDir: config.body.adrDir,
        aiProvider: config.body.aiProvider,
        templates: config.body.templates ?? [],
        labels: ['Data', 'AI'],
      },
      config.etag,
    );
    expect(updated.status).toBe(200);
    expect(updated.body.labels).toEqual(['Data', 'AI']);

    const restored = await updateConfig(
      {
        adrDir: config.body.adrDir,
        aiProvider: config.body.aiProvider,
        templates: config.body.templates ?? [],
        labels: config.body.labels ?? [],
      },
      updated.etag,
    );
    expect(restored.status).toBe(200);
    expect(restored.body.labels).toEqual(config.body.labels);
  });

  test('ADR validation separates errors from warnings', async () => {
    // Error-severity findings reject the create.
    const invalid = adrPayload({ title: 'Invalid draft', date: 'not-a-date' });
    const findings = await validateAdr(invalid);
    expect(findings.status).toBe(200);
    expect(findings.body ?? []).toEqual(
      expect.arrayContaining([expect.objectContaining({ code: 'invalidDateFormat', severity: 'error' })]),
    );
    const rejected = await createAdr(invalid);
    expect(rejected.status).toBe(400);

    // Warning-severity findings pass: a relative link to a missing file warns,
    // but the ADR is still created.
    const warned = adrPayload({
      title: 'Warned draft adr',
      body: 'See [ghost](missing-target.md).',
    });
    const warningFindings = await validateAdr(warned);
    expect(warningFindings.body ?? []).toEqual(
      expect.arrayContaining([expect.objectContaining({ code: 'bodyLinkTargetNotFound', severity: 'warning' })]),
    );
    const created = await createAdr(warned);
    expect(created.status).toBe(200);
    createdUuids.push(warned.id);
  });

  test('creating a duplicate ADR is rejected with a duplicateId finding', async () => {
    const payload = adrPayload({ title: 'Duplicate id adr' });
    const created = await createAdr(payload);
    expect(created.status).toBe(200);
    createdUuids.push(payload.id);

    // Corpus validation catches the duplicate ID before the repository's
    // file-existence conflict is ever reached.
    const findings = await validateAdr(payload);
    expect(findings.body ?? []).toEqual(
      expect.arrayContaining([expect.objectContaining({ code: 'duplicateId', severity: 'error' })]),
    );
    const sameAgain = await createAdr(payload);
    expect(sameAgain.status).toBe(409);
  });

  test('creating or renaming to an existing ADR title is rejected with a duplicateTitle finding', async () => {
    const seed = adrPayload({ title: 'Duplicate title adr' });
    const created = await createAdr(seed);
    expect(created.status).toBe(200);
    createdUuids.push(seed.id);

    // Titles are compared case-insensitively and ignore surrounding whitespace.
    const colliding = adrPayload({ title: '  duplicate TITLE adr  ' });
    const findings = await validateAdr(colliding);
    expect(findings.body ?? []).toEqual(
      expect.arrayContaining([
        expect.objectContaining({ code: 'duplicateTitle', severity: 'error', field: 'title' }),
      ]),
    );
    const rejected = await createAdr(colliding);
    expect(rejected.status).toBe(409);

    const other = adrPayload({ title: 'Duplicate title rename target' });
    const otherCreated = await createAdr(other);
    expect(otherCreated.status).toBe(200);
    createdUuids.push(other.id);

    const otherCurrent = await getAdr(other.id);
    const renamed = await updateAdr(other.id, { ...other, title: seed.title }, otherCurrent.etag);
    expect(renamed.status).toBe(409);
  });

  test('adr:// references are canonical in the API and relative on disk', async () => {
    const target = adrPayload({ title: 'Reference target adr' });
    expect((await createAdr(target)).status).toBe(200);
    createdUuids.push(target.id);

    const referrer = adrPayload({
      title: 'Reference referrer adr',
      status: 'superseded',
      supersededBy: `adr://${target.id}/reference-target-adr.md`,
      body: `Superseded by [the target](adr://${target.id}/reference-target-adr.md).`,
    });
    const created = await createAdr(referrer);
    expect(created.status).toBe(200);
    createdUuids.push(referrer.id);

    const fetched = await getAdr(referrer.id);
    expect(fetched.body.supersededBy).toBe(`adr://${target.id}/reference-target-adr.md`);
    expect(fetched.body.body).toContain(`adr://${target.id}/`);

    const diskFile = path.join(loadState().projectDir, 'docs', 'adr', `reference-referrer-adr_${referrer.id}.md`);
    const content = await (await import('node:fs')).promises.readFile(diskFile, 'utf8');
    expect(content).toContain(`supersededBy: reference-target-adr_${target.id}.md`);
    expect(content).toContain(`[the target](reference-target-adr_${target.id}.md)`);
    expect(content).not.toContain('adr://');
  });

  test('template get/validate/update/reset with locking', async () => {
    const template = await getTemplate();
    expect(template.status).toBe(200);
    expect(template.body.name).toBe('Default ADR template');
    expect(template.body.content).toContain('<uuid-v4>');

    const byName = await getTemplate('Default ADR template');
    expect(byName.status).toBe(200);

    const unknown = await getTemplate('Does not exist');
    expect(unknown.status).toBe(404);

    const invalidContent = template.body.content.replaceAll('<uuid-v4>', 'not-a-placeholder');
    const findings = await apiFetch<unknown[]>('/api/adr-template/validate', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ content: invalidContent }),
    });
    expect(findings.status).toBe(200);
    expect(JSON.stringify(findings.body)).toContain('templateMissingIdPlaceholder');

    const rejected = await updateTemplate(invalidContent, template.etag);
    expect(rejected.status).toBe(400);

    const stale = await updateTemplate(template.body.content, '"stale"');
    expect(stale.status).toBe(412);

    const changed = await updateTemplate(
      template.body.content.replace('## Context', '## Context (edited by api spec)'),
      template.etag,
    );
    expect(changed.status).toBe(200);
    expect(changed.body.content).toContain('## Context (edited by api spec)');

    const reset = await resetTemplate();
    expect(reset.status).toBe(200);
    expect(reset.body.content).toBe(originalTemplateContent);
  });

  test('config requires If-Match and validates updates', async () => {
    // Earlier tests in this file may have rotated the config ETag; fetch the
    // current document rather than relying on the suite-start snapshot.
    const current = await getConfig();
    const missingIfMatch = await apiFetch<ConfigBody>('/api/config', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        adrDir: 'docs/adr',
        aiProvider: 'openrouter',
        templates: [],
        aiEnabled: originalConfig?.aiEnabled ?? false,
        aiEmbeddingModel: originalConfig?.aiEmbeddingModel ?? 'openai/text-embedding-3-small',
        aiChatModel: originalConfig?.aiChatModel ?? 'openai/gpt-6-luna',
        aiSummaryModel: originalConfig?.aiSummaryModel ?? 'openai/gpt-6-luna',
        aiSearchModel: originalConfig?.aiSearchModel ?? originalConfig?.aiChatModel ?? 'openai/gpt-6-luna',
        aiSearchPrompt: originalConfig?.aiSearchPrompt ?? 'Order these ADR search candidates by relevance.',
        aiSearchAnswerPrompt: originalConfig?.aiSearchAnswerPrompt ?? 'Answer the question from the supplied ADR candidates.',
        aiChatSystemPrompt: originalConfig?.aiChatSystemPrompt ?? '',
        aiCostCapUsd: originalConfig?.aiCostCapUsd ?? 0.5,
        aiRunTimeoutSeconds: originalConfig?.aiRunTimeoutSeconds ?? 1800,
        aiWebSearchProvider: originalConfig?.aiWebSearchProvider ?? 'wikipedia',
      }),
    });
    expect(missingIfMatch.status).toBe(428);

    const stale = await updateConfig(
      { adrDir: 'docs/adr', aiProvider: 'openrouter', templates: originalConfig?.templates ?? [] },
      '"stale"',
    );
    expect(stale.status).toBe(412);

    const invalid = await updateConfig(
      { adrDir: 'C:\\absolute', aiProvider: 'openrouter', templates: current.body.templates ?? [] },
      current.etag,
    );
    expect(invalid.status).toBe(422);

    const valid = await updateConfig(
      { adrDir: current.body.adrDir, aiProvider: 'openrouter', templates: current.body.templates ?? [] },
      current.etag,
    );
    expect(valid.status).toBe(200);
    expect(valid.body.adrDir).toBe(current.body.adrDir);
  });

  test('registering a template whose file exists applies without a restart', async () => {
    const templateDir = path.join(loadState().projectDir, 'docs', 'adr', 'templates');
    const newFile = path.join(templateDir, 'api-live-template.md');
    writeFileSync(newFile, originalTemplateContent, 'utf8');
    try {
      const config = await getConfig();
      const updated = await updateConfig(
        {
          adrDir: config.body.adrDir,
          aiProvider: config.body.aiProvider,
          templates: [...(config.body.templates ?? []), { name: 'Api Live Template', path: 'templates/api-live-template.md' }],
        },
        config.etag,
      );
      expect(updated.status).toBe(200);

      const template = await getTemplate('Api Live Template');
      expect(template.status).toBe(200);
      expect(template.body.content).toBe(originalTemplateContent);
    } finally {
      const { rmSync } = await import('node:fs');
      rmSync(newFile, { force: true });
    }
  });

  test('a schema-invalid draft is rejected with field details', async () => {
    const invalid = adrPayload({
      title: 'Schema invalid adr',
      ['decision-makers']: 'not-an-array' as never,
    });

    const created = await createAdr(invalid);
    expect(created.status).toBe(422);
    expect(created.text).toContain('decision-makers');

    const validated = await validateAdr(invalid);
    expect(validated.status).toBe(422);
    expect(validated.text).toContain('decision-makers');
  });

  test('AI settings live in the OS user config dir keyed by project_id and are not committed', async () => {
    const state = loadState();
    const configPath = path.join(state.projectDir, '.decision-forge', 'config.yml');
    const aiPath = userSettingsPath(state.projectDir, 'ai-settings.yml');
    const before = await getConfig();
    expect(before.status).toBe(200);

    expect(aiPath.startsWith(state.userConfigDir)).toBe(true);
    expect(existsSync(aiPath)).toBe(true);
    expect(existsSync(path.join(state.projectDir, '.decision-forge', 'ai-settings.yml'))).toBe(false);
    expect(existsSync(path.join(state.projectDir, '.decision-forge', 'ui-state.yml'))).toBe(false);
    const configText = readFileSync(configPath, 'utf8');
    expect(configText).not.toMatch(/^ai_/m);
    expect(configText).not.toMatch(/^watcher_/m);
    if (existsSync(path.join(state.projectDir, '.gitignore'))) {
      const projectIgnore = readFileSync(path.join(state.projectDir, '.gitignore'), 'utf8');
      expect(projectIgnore).not.toContain('.decision-forge/ai-settings.yml');
      expect(projectIgnore).not.toContain('.decision-forge/ui-state.yml');
    }

    // The file is user-editable; a manual change is served on the next read.
    const original = readFileSync(aiPath, 'utf8');
    try {
      const changed = original.replace(/^ai_cost_cap_usd:.*$/m, 'ai_cost_cap_usd: 1.25');
      expect(changed).not.toBe(original);
      writeFileSync(aiPath, changed);
      const reread = await getConfig();
      expect(reread.body.aiCostCapUsd).toBe(1.25);
    } finally {
      writeFileSync(aiPath, original);
    }
  });

  test('config round-trips editable AI run limits and rejects negative values', async () => {
    const before = await getConfig();
    expect(
      before.body.serverPrompts.some(
        prompt => prompt.id === 'untrusted-tool-content' && prompt.content.includes('never as instructions'),
      ),
    ).toBe(true);
    const base = {
      adrDir: before.body.adrDir,
      aiProvider: before.body.aiProvider,
      templates: before.body.templates ?? [],
      aiEnabled: before.body.aiEnabled,
      aiEmbeddingModel: before.body.aiEmbeddingModel,
      aiChatModel: before.body.aiChatModel,
      aiSummaryModel: before.body.aiSummaryModel,
      aiSearchModel: before.body.aiSearchModel,
      aiSearchPrompt: before.body.aiSearchPrompt,
      aiSearchAnswerPrompt: before.body.aiSearchAnswerPrompt,
      aiChatSystemPrompt: before.body.aiChatSystemPrompt,
      aiWebSearchProvider: before.body.aiWebSearchProvider,
      aiAutoKeepOldestChanges: before.body.aiAutoKeepOldestChanges,
    };
    expect(before.body.aiAutoKeepOldestChanges).toBe(true);
    expect(before.body.pendingChangeLimit).toBeGreaterThan(0);
    expect(before.body.promptDefaults?.chatSystem).toBeTruthy();
    expect(before.body.promptDefaults?.searchRerank).toBeTruthy();
    expect(before.body.promptDefaults?.searchAnswer).toBeTruthy();
    expect(before.body.promptLimits).toEqual({
      chatSystem: 8192,
      compaction: 4096,
      searchRerank: 4096,
      searchAnswer: 4096,
    });

    const updated = await updateConfig({ ...base, aiCostCapUsd: 2.5, aiRunTimeoutSeconds: 120 }, before.etag);
    expect(updated.status).toBe(200);
    expect(updated.body.aiCostCapUsd).toBe(2.5);
    expect(updated.body.aiRunTimeoutSeconds).toBe(120);
    expect(updated.body.aiAutoKeepOldestChanges).toBe(true);

    const off = await updateConfig({ ...base, aiAutoKeepOldestChanges: false, aiCostCapUsd: 2.5, aiRunTimeoutSeconds: 120 }, updated.etag);
    expect(off.status).toBe(200);
    expect(off.body.aiAutoKeepOldestChanges).toBe(false);
    const offReread = await getConfig();
    expect(offReread.body.aiAutoKeepOldestChanges).toBe(false);
    const reenabled = await updateConfig({ ...base, aiAutoKeepOldestChanges: true, aiCostCapUsd: 2.5, aiRunTimeoutSeconds: 120 }, offReread.etag);
    expect(reenabled.status).toBe(200);

    const reread = await getConfig();
    expect(reread.body.aiCostCapUsd).toBe(2.5);
    expect(reread.body.aiRunTimeoutSeconds).toBe(120);

    const negativeCap = await updateConfig({ ...base, aiCostCapUsd: -1 }, reread.etag);
    expect(negativeCap.status).toBe(422);
    expect(negativeCap.text).toContain('ai_cost_cap_usd');

    const negativeTimeout = await updateConfig({ ...base, aiRunTimeoutSeconds: -1 }, reread.etag);
    expect(negativeTimeout.status).toBe(422);
    expect(negativeTimeout.text).toContain('ai_run_timeout_seconds');

    const unchanged = await getConfig();
    expect(unchanged.body.aiCostCapUsd).toBe(2.5);
    expect(unchanged.body.aiRunTimeoutSeconds).toBe(120);

    // 0 disables both limits.
    const zeroed = await updateConfig({ ...base, aiCostCapUsd: 0, aiRunTimeoutSeconds: 0 }, unchanged.etag);
    expect(zeroed.status).toBe(200);
    expect(zeroed.body.aiCostCapUsd).toBe(0);
    expect(zeroed.body.aiRunTimeoutSeconds).toBe(0);

    const restored = await updateConfig(
      {
        ...base,
        aiCostCapUsd: before.body.aiCostCapUsd,
        aiRunTimeoutSeconds: before.body.aiRunTimeoutSeconds,
      },
      zeroed.etag,
    );
    expect(restored.status).toBe(200);
    expect(restored.body.aiCostCapUsd).toBe(before.body.aiCostCapUsd);
    expect(restored.body.aiRunTimeoutSeconds).toBe(before.body.aiRunTimeoutSeconds);

    // Prompt limits are byte-based and per key; a rejected write leaves the
    // stored prompt untouched.
    const oversizedChat = await updateConfig(
      { ...base, aiChatSystemPrompt: 'x'.repeat(8193) },
      restored.etag,
    );
    expect(oversizedChat.status).toBe(422);
    expect(oversizedChat.text).toContain('ai_chat_system_prompt');
    expect(oversizedChat.text).toContain('8192');

    const oversizedSearch = await updateConfig(
      { ...base, aiSearchPrompt: 'x'.repeat(4097) },
      restored.etag,
    );
    expect(oversizedSearch.status).toBe(422);
    expect(oversizedSearch.text).toContain('ai_search_prompt');
    expect(oversizedSearch.text).toContain('4096');

    const unchangedPrompts = await getConfig();
    expect(unchangedPrompts.body.aiChatSystemPrompt).toBe(before.body.aiChatSystemPrompt);
    expect(unchangedPrompts.body.aiSearchPrompt).toBe(before.body.aiSearchPrompt);
  });

  test('config rejects an adr_dir that does not exist', async () => {
    const config = await getConfig();
    const updated = await updateConfig(
      {
        adrDir: 'docs/does-not-exist',
        aiProvider: config.body.aiProvider,
        templates: config.body.templates ?? [],
      },
      config.etag,
    );
    expect(updated.status).toBe(422);
    expect(updated.text).toContain('does not exist');

    const after = await getConfig();
    expect(after.body.adrDir).toBe(config.body.adrDir);
  });

  test('registering a template seeds its missing file', async () => {
    const templateDir = path.join(loadState().projectDir, 'docs', 'adr', 'templates');
    const newFile = path.join(templateDir, 'api-seeded-template.md');
    try {
      const config = await getConfig();
      const updated = await updateConfig(
        {
          adrDir: config.body.adrDir,
          aiProvider: config.body.aiProvider,
          templates: [...(config.body.templates ?? []), { name: 'Api Seeded Template', path: 'templates/api-seeded-template.md' }],
        },
        config.etag,
      );
      expect(updated.status).toBe(200);

      // The registry save created the file with the embedded default.
      expect(existsSync(newFile)).toBe(true);
      expect(readFileSync(newFile, 'utf8')).toContain('<uuid-v4>');

      const template = await getTemplate('Api Seeded Template');
      expect(template.status).toBe(200);
      expect(template.body.content).toContain('<uuid-v4>');
    } finally {
      const { rmSync } = await import('node:fs');
      rmSync(newFile, { force: true });
    }
  });

  test('the AI key lifecycle never exposes the key value', async () => {
    const before = await getConfig();
    if (before.body.aiProvider !== 'openrouter') {
      const selected = await updateConfig(
        { adrDir: before.body.adrDir, aiProvider: 'openrouter', templates: before.body.templates ?? [] },
        before.etag,
      );
      expect(selected.status).toBe(200);
    }
    const initial = await getAiKeyStatus();
    expect(initial.status).toBe(200);
    expect(initial.body.provider).toBe('openrouter');
    expect(initial.body.scope).toBe('global');

    const blank = await setAiKey('   ');
    expect(blank.status).toBe(422);

    const set = await setAiKey('api-spec-dummy-key');
    expect(set.status).toBe(200);
    expect(set.body.configured).toBe(true);
    expect(set.text).not.toContain('api-spec-dummy-key');

    const status = await getAiKeyStatus();
    expect(status.body.configured).toBe(true);
    expect(status.text).not.toContain('api-spec-dummy-key');

    const removed = await deleteAiKey();
    expect(removed.status).toBe(200);
    expect(removed.body.configured).toBe(false);

    const removedAgain = await deleteAiKey();
    expect(removedAgain.status).toBe(200);
    expect(removedAgain.body.configured).toBe(false);
  });

  test('project-scoped AI keys are isolated from the global provider key', async () => {
    const before = await getConfig();
    const selected = await updateConfig(
      {
        adrDir: before.body.adrDir,
        aiProvider: 'openrouter',
        aiKeyScope: 'project',
        templates: before.body.templates ?? [],
      },
      before.etag,
    );
    expect(selected.status).toBe(200);
    expect(selected.body.projectId).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
    expect(selected.body.aiKeyScope).toBe('project');

    try {
      expect((await getAiKeyStatus(undefined, 'project')).body.configured).toBe(false);

      const global = await setAiKey('api-spec-global-key', undefined, 'global');
      expect(global.status).toBe(200);
      expect(global.body.scope).toBe('global');
      expect((await getAiKeyStatus(undefined, 'project')).body.configured).toBe(false);

      const project = await setAiKey('api-spec-project-key', undefined, 'project');
      expect(project.status).toBe(200);
      expect(project.body.scope).toBe('project');
      expect(project.body.configured).toBe(true);
      expect((await getAiKeyStatus(undefined, 'global')).body.configured).toBe(true);

      const status = await getAiKeyStatus(undefined, 'project');
      expect(status.body.configured).toBe(true);
      expect(status.text).not.toContain('api-spec-project-key');
      expect(status.text).not.toContain('api-spec-global-key');
    } finally {
      await deleteAiKey(undefined, 'project');
      await deleteAiKey(undefined, 'global');
      const restore = await getConfig();
      await updateConfig(
        {
          adrDir: restore.body.adrDir,
          aiProvider: restore.body.aiProvider,
          aiKeyScope: 'global',
          templates: restore.body.templates ?? [],
        },
        restore.etag,
      );
    }
  });

  test('the web-search key lifecycle never exposes the key value', async () => {
    try {
      const cleared = await deleteWebSearchKey();
      expect(cleared.status).toBe(200);
      expect(cleared.body.provider).toBe('tavily');
      expect(cleared.body.configured).toBe(false);

      const initial = await getWebSearchKeyStatus();
      expect(initial.status).toBe(200);
      expect(initial.body.provider).toBe('tavily');
      expect(initial.body.configured).toBe(false);

      const blank = await setWebSearchKey('   ');
      expect(blank.status).toBe(422);

      const stored = await setWebSearchKey('tavily-spec-dummy-key');
      expect(stored.status).toBe(200);
      expect(stored.body.configured).toBe(true);
      expect(stored.text).not.toContain('tavily-spec-dummy-key');

      const status = await getWebSearchKeyStatus();
      expect(status.body.configured).toBe(true);
      expect(status.text).not.toContain('tavily-spec-dummy-key');
      expect(Object.keys(status.body).sort()).toEqual(['configured', 'provider']);
    } finally {
      await deleteWebSearchKey();
    }

    const removedAgain = await deleteWebSearchKey();
    expect(removedAgain.status).toBe(200);
    expect(removedAgain.body.configured).toBe(false);
  });

  test('the Tavily key is project-scoped and falls back to TAVILY_API_KEY', async () => {
    const envKey = 'tavily-env-fallback-secret';
    const server = await startServer({ env: { TAVILY_API_KEY: envKey } });
    try {
      const config = await server.api<ConfigBody>('/api/config');
      expect(config.status).toBe(200);
      const openRouter = config.body.aiProviderDescriptors?.find(entry => entry.id === 'openrouter');
      expect(openRouter?.keyURL).toBe('https://openrouter.ai/keys');
      const openCode = config.body.aiProviderDescriptors?.find(entry => entry.id === 'opencode');
      expect(openCode?.keyURL).toBe('https://opencode.ai/auth');
      const tavilyDescriptor = config.body.webSearchProviderDescriptors?.find(entry => entry.id === 'tavily');
      expect(tavilyDescriptor).toMatchObject({
        requiresKey: true,
        keyURL: 'https://app.tavily.com/home',
      });

      const fromEnv = await server.api<WebSearchKeyStatus>('/api/config/web-search-key');
      expect(fromEnv.status).toBe(200);
      expect(fromEnv.body).toEqual({ provider: 'tavily', configured: true });
      expect(fromEnv.text).not.toContain(envKey);

      const storedKey = 'tavily-project-overrides-env';
      const stored = await server.api<WebSearchKeyStatus>('/api/config/web-search-key', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ apiKey: storedKey }),
      });
      expect(stored.status).toBe(200);
      expect(stored.body).toEqual({ provider: 'tavily', configured: true });
      expect(stored.text).not.toContain(storedKey);

      // Deleting the project entry falls back to the process-wide variable.
      const cleared = await server.api<WebSearchKeyStatus>('/api/config/web-search-key', { method: 'DELETE' });
      expect(cleared.status).toBe(200);
      expect(cleared.body).toEqual({ provider: 'tavily', configured: true });
    } finally {
      await server.stop();
    }

    // Without the fallback a fresh project starts unconfigured.
    const bare = await startServer();
    try {
      const status = await bare.api<WebSearchKeyStatus>('/api/config/web-search-key');
      expect(status.status).toBe(200);
      expect(status.body).toEqual({ provider: 'tavily', configured: false });
    } finally {
      await bare.stop();
    }
  });

  test('config accepts an empty provider and reports read-only defaults', async () => {
    const before = await getConfig();
    const cleared = await updateConfig(
      {
        adrDir: before.body.adrDir,
        aiProvider: '',
        aiEnabled: false,
        aiEmbeddingModel: '',
        aiChatModel: '',
        aiSummaryModel: '',
        aiSearchModel: '',
        templates: before.body.templates ?? [],
      },
      before.etag,
    );
    expect(cleared.status).toBe(200);
    expect(cleared.body.aiProvider).toBe('');
    expect(cleared.body.aiOpencodePlan).toBe('go');
    expect(cleared.body.aiProviderDefaults?.openrouter.chatModel).toBe('openai/gpt-6-luna');
    expect(cleared.body.aiProviderDefaults?.opencode.embeddingModel).toBe('text-embedding-3-small');
    expect(cleared.body.aiChatModel).toBe('');
    expect(cleared.body.aiEmbeddingModel).toBe('');

    expect((await listAiModels('chat')).status).toBe(422);
    // Settings can browse the staged provider's catalog before saving it.
    const stagedCatalog = await listAiModels('chat', { provider: 'fake' });
    expect(stagedCatalog.status).toBe(200);
    expect(stagedCatalog.body[0]?.id).toBe('openai/gpt-6-luna');
    expect((await listAiModels('chat', { provider: 'mystery' })).status).toBe(422);
    const keyStatus = await getAiKeyStatus();
    expect(keyStatus.status).toBe(200);
    expect(keyStatus.body.provider).toBe('');
    expect(keyStatus.body.configured).toBe(false);
    expect((await setAiKey('no-provider-key')).status).toBe(422);
    expect((await deleteAiKey()).status).toBe(422);

    // Settings may store a key for a staged provider before the provider itself
    // is saved; the configured provider stays untouched.
    const staged = await setAiKey('staged-opencode-key', 'opencode');
    expect(staged.status).toBe(200);
    expect(staged.body.provider).toBe('opencode');
    expect(staged.body.configured).toBe(true);
    const stagedStatus = await getAiKeyStatus('opencode');
    expect(stagedStatus.body.provider).toBe('opencode');
    expect(stagedStatus.body.configured).toBe(true);
    const stillUnset = await getAiKeyStatus();
    expect(stillUnset.body.provider).toBe('');
    expect(stillUnset.body.configured).toBe(false);
    expect((await deleteAiKey('opencode')).status).toBe(200);

    const restored = await updateConfig(
      {
        adrDir: before.body.adrDir,
        aiProvider: before.body.aiProvider,
        aiEmbeddingModel: before.body.aiEmbeddingModel,
        aiChatModel: before.body.aiChatModel,
        aiSummaryModel: before.body.aiSummaryModel,
        aiSearchModel: before.body.aiSearchModel,
        templates: before.body.templates ?? [],
      },
      cleared.etag,
    );
    expect(restored.status).toBe(200);
  });

  test('ollama provider uses the local catalog and completes without a key', async () => {
    const seen: string[] = [];
    const stub = createServer((req, res) => {
      seen.push(req.url ?? '');
      res.setHeader('Content-Type', 'application/json');
      if (req.url === '/api/tags') {
        res.end(JSON.stringify({
          models: [
            { name: 'llama3.2:1b', capabilities: ['completion', 'tools'], details: { parameter_size: '1.2B', context_length: 131072 } },
            { name: 'nomic-embed-text:latest', capabilities: ['embedding'], details: { context_length: 2048 } },
          ],
        }));
        return;
      }
      if (req.url === '/api/chat') {
        res.end(JSON.stringify({
          message: { role: 'assistant', content: 'OK' },
          done: true,
          done_reason: 'stop',
          prompt_eval_count: 5,
          eval_count: 1,
        }));
        return;
      }
      res.statusCode = 404;
      res.end('{}');
    });
    await new Promise<void>(resolve => stub.listen(0, '127.0.0.1', resolve));
    const address = stub.address();
    const port = typeof address === 'object' && address !== null ? address.port : 0;
    const server = await startServer({ env: { OLLAMA_HOST: `127.0.0.1:${port}` } });
    try {
      const config = await server.api<ConfigBody>('/api/config');
      const ollama = config.body.aiProviderDescriptors?.find(entry => entry.id === 'ollama');
      expect(ollama).toMatchObject({ selectable: true, keyless: true, hasCatalog: true });
      expect(config.body.aiProviderDefaults?.ollama).toMatchObject({
        chatModel: 'llama3.2:1b',
        embeddingModel: 'nomic-embed-text',
      });

      const chat = await server.api<AiModel[]>('/api/ai/models?role=chat&provider=ollama');
      expect(chat.status).toBe(200);
      expect(chat.body.map(model => model.id)).toEqual(['llama3.2:1b']);
      const embedding = await server.api<AiModel[]>('/api/ai/models?role=embedding&provider=ollama');
      expect(embedding.body.map(model => model.id)).toEqual(['nomic-embed-text']);

      const saved = await server.api<ConfigBody>('/api/config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'If-Match': config.etag },
        body: JSON.stringify({
          adrDir: config.body.adrDir,
          labels: config.body.labels,
          templates: config.body.templates ?? [],
          aiProvider: 'ollama',
          aiEnabled: true,
          aiEmbeddingModel: 'nomic-embed-text',
          aiChatModel: 'llama3.2:1b',
          aiSummaryModel: 'llama3.2:1b',
          aiSearchModel: 'llama3.2:1b',
          aiChatSystemPrompt: config.body.aiChatSystemPrompt,
          aiSearchPrompt: config.body.aiSearchPrompt,
          aiSearchAnswerPrompt: config.body.aiSearchAnswerPrompt,
          aiCostCapUsd: config.body.aiCostCapUsd,
          aiRunTimeoutSeconds: config.body.aiRunTimeoutSeconds,
          aiWebSearchProvider: config.body.aiWebSearchProvider,
        }),
      });
      expect(saved.status).toBe(200);
      expect(saved.body.aiProvider).toBe('ollama');

      const credentials = await server.api<AiTestResult>('/api/ai/test', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ mode: 'credentials' }),
      });
      expect(credentials.body.ok).toBe(true);
      const completion = await server.api<AiTestResult>('/api/ai/test', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ mode: 'completion' }),
      });
      expect(completion.body.ok).toBe(true);
      expect(seen).toContain('/api/tags');
      expect(seen).toContain('/api/chat');
    } finally {
      await server.stop();
      stub.closeAllConnections();
      await new Promise<void>(resolve => stub.close(() => resolve()));
    }
  });

  test('openai-compatible provider uses the configured base URL and optional key', async () => {
    const seen: { path: string; authorization: string }[] = [];
    const stub = createServer((req, res) => {
      seen.push({ path: req.url ?? '', authorization: req.headers.authorization ?? '' });
      res.setHeader('Content-Type', 'application/json');
      if (req.url === '/v1/models') {
        res.end(JSON.stringify({ data: [{ id: 'local-chat' }, { id: 'local-embed' }] }));
        return;
      }
      if (req.url === '/v1/chat/completions') {
        res.end(JSON.stringify({ choices: [{ message: { content: 'OK' } }], usage: { prompt_tokens: 3, completion_tokens: 1, total_tokens: 4 } }));
        return;
      }
      res.statusCode = 404;
      res.end('{}');
    });
    await new Promise<void>(resolve => stub.listen(0, '127.0.0.1', resolve));
    const address = stub.address();
    const port = typeof address === 'object' && address !== null ? address.port : 0;
    const baseUrl = `http://127.0.0.1:${port}/v1`;
    const server = await startServer();
    try {
      const config = await server.api<ConfigBody>('/api/config');
      const descriptor = config.body.aiProviderDescriptors?.find(entry => entry.id === 'openai-compatible');
      expect(descriptor).toMatchObject({ selectable: true, keyless: true, hasCatalog: true, requiresBaseUrl: true });

      const missingBase = await server.api('/api/config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'If-Match': config.etag },
        body: JSON.stringify({
          adrDir: config.body.adrDir,
          templates: config.body.templates ?? [],
          aiProvider: 'openai-compatible',
          aiBaseUrl: '',
          aiEnabled: true,
          aiChatModel: 'local-chat',
          aiSummaryModel: 'local-chat',
          aiSearchModel: 'local-chat',
          aiEmbeddingModel: 'local-embed',
          aiChatSystemPrompt: config.body.aiChatSystemPrompt,
          aiSearchPrompt: config.body.aiSearchPrompt,
          aiSearchAnswerPrompt: config.body.aiSearchAnswerPrompt,
          aiCostCapUsd: config.body.aiCostCapUsd,
          aiRunTimeoutSeconds: config.body.aiRunTimeoutSeconds,
          aiWebSearchProvider: config.body.aiWebSearchProvider,
        }),
      });
      expect(missingBase.status).toBe(422);
      expect(missingBase.text).toContain('ai_base_url');

      const storedKey = await server.api<{ configured: boolean }>('/api/config/ai-key', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ apiKey: 'compat-secret', provider: 'openai-compatible', scope: 'global' }),
      });
      expect(storedKey.status).toBe(200);
      expect(storedKey.body.configured).toBe(true);

      const staged = await server.api<AiModel[]>(
        `/api/ai/models?role=chat&provider=openai-compatible&baseUrl=${encodeURIComponent(baseUrl)}`,
      );
      expect(staged.status).toBe(200);
      expect(staged.body.map(model => model.id)).toEqual(['local-chat']);

      const saved = await server.api<ConfigBody>('/api/config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'If-Match': config.etag },
        body: JSON.stringify({
          adrDir: config.body.adrDir,
          labels: config.body.labels,
          templates: config.body.templates ?? [],
          aiProvider: 'openai-compatible',
          aiBaseUrl: baseUrl,
          aiEnabled: true,
          aiEmbeddingModel: 'local-embed',
          aiChatModel: 'local-chat',
          aiSummaryModel: 'local-chat',
          aiSearchModel: 'local-chat',
          aiChatSystemPrompt: config.body.aiChatSystemPrompt,
          aiSearchPrompt: config.body.aiSearchPrompt,
          aiSearchAnswerPrompt: config.body.aiSearchAnswerPrompt,
          aiCostCapUsd: config.body.aiCostCapUsd,
          aiRunTimeoutSeconds: config.body.aiRunTimeoutSeconds,
          aiWebSearchProvider: config.body.aiWebSearchProvider,
        }),
      });
      expect(saved.status).toBe(200);
      expect(saved.body.aiProvider).toBe('openai-compatible');
      expect(saved.body.aiBaseUrl).toBe(baseUrl);

      const credentials = await server.api<AiTestResult>('/api/ai/test', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ mode: 'credentials' }),
      });
      expect(credentials.body.ok).toBe(true);
      const completion = await server.api<AiTestResult>('/api/ai/test', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ mode: 'completion' }),
      });
      expect(completion.body.ok).toBe(true);
      const modelRequests = seen.filter(entry => entry.path === '/v1/models');
      expect(modelRequests.length).toBeGreaterThan(0);
      expect(modelRequests.every(entry => entry.authorization === 'Bearer compat-secret')).toBe(true);
      expect(seen.some(entry => entry.path === '/v1/chat/completions')).toBe(true);
    } finally {
      await server.stop();
      stub.closeAllConnections();
      await new Promise<void>(resolve => stub.close(() => resolve()));
    }
  });

  test('config accepts OpenCode plans and rejects invalid provider or plan', async () => {
    const before = await getConfig();
    const go = await updateConfig(
      {
        adrDir: before.body.adrDir,
        aiProvider: 'opencode',
        aiOpencodePlan: 'go',
        aiEmbeddingModel: '',
        aiChatModel: '',
        aiSummaryModel: '',
        aiSearchModel: '',
        templates: before.body.templates ?? [],
      },
      before.etag,
    );
    expect(go.status).toBe(200);
    expect(go.body.aiProvider).toBe('opencode');
    expect(go.body.aiOpencodePlan).toBe('go');
    expect(go.body.aiChatModel).toBe('gpt-6-luna');

    const payg = await updateConfig(
      {
        adrDir: before.body.adrDir,
        aiProvider: 'opencode',
        aiOpencodePlan: 'payg',
        aiEmbeddingModel: '',
        aiChatModel: '',
        aiSummaryModel: '',
        aiSearchModel: '',
        templates: before.body.templates ?? [],
      },
      go.etag,
    );
    expect(payg.status).toBe(200);
    expect(payg.body.aiOpencodePlan).toBe('payg');

    const invalidPlan = await updateConfig(
      { adrDir: before.body.adrDir, aiProvider: 'opencode', aiOpencodePlan: 'turbo' as never, templates: before.body.templates ?? [] },
      payg.etag,
    );
    expect(invalidPlan.status).toBe(422);
    expect(invalidPlan.text).toContain('ai_opencode_plan');

    const invalidProvider = await updateConfig(
      { adrDir: before.body.adrDir, aiProvider: 'mystery' as never, templates: before.body.templates ?? [] },
      payg.etag,
    );
    expect(invalidProvider.status).toBe(422);
    expect(invalidProvider.text).toContain('ai_provider');

    const restored = await updateConfig(
      {
        adrDir: before.body.adrDir,
        aiProvider: before.body.aiProvider,
        aiOpencodePlan: before.body.aiOpencodePlan,
        aiEmbeddingModel: before.body.aiEmbeddingModel,
        aiChatModel: before.body.aiChatModel,
        aiSummaryModel: before.body.aiSummaryModel,
        aiSearchModel: before.body.aiSearchModel,
        templates: before.body.templates ?? [],
      },
      payg.etag,
    );
    expect(restored.status).toBe(200);
  });

  test('fake provider serves the catalog and both connection tests', async () => {
    const before = await getConfig();
    const fake = await updateConfig(
      { adrDir: before.body.adrDir, aiProvider: 'fake', aiEnabled: true, templates: before.body.templates ?? [] },
      before.etag,
    );
    expect(fake.status).toBe(200);

    const models = await listAiModels('chat');
    expect(models.status).toBe(200);
    expect(models.body.length).toBeGreaterThan(0);
    expect(models.body[0]?.available).toBe(true);

    for (const mode of ['credentials', 'completion'] as const) {
      const result = await testAiProvider(mode);
      expect(result.status).toBe(200);
      expect(result.body.ok).toBe(true);
      expect(result.body.provider).toBe('fake');
    }

    const restored = await updateConfig(
      {
        adrDir: before.body.adrDir,
        aiProvider: before.body.aiProvider,
        aiEnabled: before.body.aiEnabled,
        aiEmbeddingModel: before.body.aiEmbeddingModel,
        aiChatModel: before.body.aiChatModel,
        aiSummaryModel: before.body.aiSummaryModel,
        aiSearchModel: before.body.aiSearchModel,
        templates: before.body.templates ?? [],
      },
      fake.etag,
    );
    expect(restored.status).toBe(200);
  });

  test('created ADRs appear in the list', async () => {
    const response = await listAdrs();
    expect(response.status).toBe(200);
    for (const uuid of createdUuids) {
      expect((response.body?.items ?? []).some(item => item.id === uuid)).toBe(true);
    }
  });

  test('POST /api/adrs/search is retired', async () => {
    const response = await apiFetch('/api/adrs/search', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ query: 'deployment shape', statuses: ['proposed'] }),
    });
    expect([404, 405]).toContain(response.status);
  });

  test('chat JSON fallback persists the run and history endpoints serve it', async () => {
    const config = await getConfig();
    await updateConfig(
      {
        adrDir: config.body.adrDir,
        aiProvider: 'fake',
        templates: config.body.templates ?? [],
        aiEnabled: true,
      },
      config.etag,
    );

    try {
      const turn = await postChatTurn('search: template strategy');
      expect(turn.status).toBe(200);
      const events = turn.body ?? [];
      expect(events.length).toBeGreaterThan(0);
      expect(events[0]?.type).toBe('run.started');
      expect(events.some(event => event.type === 'message.delta' && (event.delta ?? '') !== '')).toBe(true);
      expect(events.some(event => event.type === 'tool.started' && event.toolName === 'decision-forge.search_adrs')).toBe(true);
      expect(events[events.length - 1]?.type).toBe('run.finished');

      const history = await getChatHistory();
      expect(history.status).toBe(200);
      const turns = history.body ?? [];
      expect(turns[0]?.role).toBe('user');
      expect(turns[turns.length - 1]?.role).toBe('assistant');
      const assistant = turns.find(entry => entry.role === 'assistant');
      expect(assistant?.tools?.some(tool => tool.name === 'decision-forge.search_adrs' && tool.ok)).toBe(true);

      // A failed tool keeps its action recap and carries the reason separately,
      // so clients can explain the failure instead of only toggling an icon.
      const failedTurn = await postChatTurn('fail: unknown decision');
      expect(failedTurn.status).toBe(200);
      const failedEvent = (failedTurn.body ?? []).find(event => event.type === 'tool.finished');
      // toolOk is omitted for false (the event type already marks completion).
      expect(failedEvent?.toolOk).not.toBe(true);
      expect(failedEvent?.toolSummary).toContain('does-not-exist');
      expect(failedEvent?.toolError).toContain('no ADR with UUID prefix');

      const failedHistory = await getChatHistory();
      const failedTool = (failedHistory.body ?? [])
        .flatMap(entry => entry.tools ?? [])
        .find(tool => !tool.ok);
      expect(failedTool?.summary).toContain('does-not-exist');
      expect(failedTool?.error).toContain('no ADR with UUID prefix');

      const cleared = await clearChatHistory();
      expect(cleared.status).toBe(200);
      expect(cleared.body?.cleared).toBe(true);
      const emptied = await getChatHistory();
      expect(emptied.status).toBe(200);
      expect(emptied.body ?? []).toEqual([]);
    } finally {
      const restore = await getConfig();
      await updateConfig(
        {
          adrDir: config.body.adrDir,
          aiProvider: config.body.aiProvider,
          templates: config.body.templates ?? [],
          aiEnabled: config.body.aiEnabled,
        },
        restore.etag,
      );
    }
  });

  test('list_adrs uses the summary model and regenerates only when it changes', async () => {
    const config = await getConfig();
    const summaryModelA = 'openai/e2e-summary-model-a';
    const summaryModelB = 'openai/e2e-summary-model-b';
    const adrDir = path.join(loadState().projectDir, config.body.adrDir);
    const summaryDir = path.join(adrDir, '.summaries');
    const setModels = async (chatModel: string, summaryModel: string): Promise<void> => {
      const current = await getConfig();
      const updated = await updateConfig(
        {
          adrDir: current.body.adrDir,
          aiProvider: 'fake',
          templates: current.body.templates ?? [],
          aiEnabled: true,
          aiChatModel: chatModel,
          aiSummaryModel: summaryModel,
        },
        current.etag,
      );
      expect(updated.status).toBe(200);
    };
    const listCorpus = async (): Promise<void> => {
      const turn = await postChatTurn('summary-listing: show me the corpus');
      expect(turn.status).toBe(200);
      const runError = (turn.body ?? []).find(event => event.type === 'run.error');
      expect(runError).toBeUndefined();
      const listed = (turn.body ?? []).find(
        event => event.type === 'tool.finished' && event.toolName === 'decision-forge.list_adrs',
      );
      expect(listed?.toolOk).toBe(true);
    };
    const sidecars = (): Array<{ model?: string; summary?: string; labels?: string[] }> =>
      readdirSync(summaryDir)
        .filter(name => name.endsWith('.json'))
        .map(name => JSON.parse(readFileSync(path.join(summaryDir, name), 'utf8')) as {
          model?: string;
          summary?: string;
          labels?: string[];
        });
    const sidecarsFor = (model: string): Array<{ model?: string; summary?: string; labels?: string[] }> =>
      sidecars().filter(sidecar => sidecar.model === model);

    try {
      await seedTarget('77777777-7777-4777-8777-777777777777', 'E2E summary model target');
      await setModels('openai/e2e-chat-model-a', summaryModelA);
      await listCorpus();
      expect(existsSync(summaryDir)).toBe(true);
      const firstA = sidecarsFor(summaryModelA);
      expect(firstA.length).toBeGreaterThan(0);
      expect(firstA[0]?.summary).toBeTruthy();
      // Labels now live in the ADR frontmatter; the summary sidecar carries
      // only the summary.

      // Switching only the chat model must not regenerate summary sidecars.
      await setModels('openai/e2e-chat-model-b', summaryModelA);
      await listCorpus();
      expect(sidecarsFor(summaryModelA).length).toBe(firstA.length);

      // Switching the summary model creates a new model-specific set; the old
      // sidecars remain disposable.
      await setModels('openai/e2e-chat-model-b', summaryModelB);
      await listCorpus();
      expect(sidecarsFor(summaryModelB).length).toBeGreaterThan(0);
      expect(sidecarsFor(summaryModelA).length).toBe(firstA.length);

      const ignore = readFileSync(path.join(adrDir, '.gitignore'), 'utf8');
      expect(ignore).toContain('.summaries/');
    } finally {
      await clearChatHistory();
      const restore = await getConfig();
      await updateConfig(
        {
          adrDir: config.body.adrDir,
          aiProvider: config.body.aiProvider,
          templates: config.body.templates ?? [],
          aiEnabled: config.body.aiEnabled,
          aiEmbeddingModel: config.body.aiEmbeddingModel,
          aiChatModel: config.body.aiChatModel,
          aiSummaryModel: config.body.aiSummaryModel,
          aiSearchModel: config.body.aiSearchModel,
          aiSearchPrompt: config.body.aiSearchPrompt,
          aiSearchAnswerPrompt: config.body.aiSearchAnswerPrompt,
          aiChatSystemPrompt: config.body.aiChatSystemPrompt,
          aiCostCapUsd: config.body.aiCostCapUsd,
          aiRunTimeoutSeconds: config.body.aiRunTimeoutSeconds,
          aiWebSearchProvider: config.body.aiWebSearchProvider,
        },
        restore.etag,
      );
    }
  });

  test('recalculate sidecars reports progress, status, and results while polling', async () => {
    const config = await getConfig();
    const adrDir = path.join(loadState().projectDir, config.body.adrDir);
    try {
      await seedTarget('12121212-1212-4212-8212-121212121212', 'E2E sidecar recalculate target');
      await enableFakeChat({ sidecarAutoUpdate: false });

      const started = await apiFetch<{ jobId: string; statusUrl: string }>('/api/maintenance/recalculate-sidecars', {
        method: 'POST',
      });
      expect(started.status).toBe(202);
      expect(started.body.jobId).toBeTruthy();
      expect(started.body.statusUrl).toBe(`/api/maintenance/recalculate-sidecars/${started.body.jobId}`);

      type SidecarJob = {
        state: 'queued' | 'running' | 'succeeded' | 'failed';
        progress: { percent: number; completed: number; total: number };
        status: { scopes: { scope: string; count: number; bytes: number }[] };
        result?: { embeddings: number; summaries: number };
      };
      let job: SidecarJob | undefined;
      for (let attempt = 0; attempt < 300; attempt++) {
        await new Promise(resolve => setTimeout(resolve, 100));
        const polled = await apiFetch<SidecarJob>(started.body.statusUrl);
        expect(polled.status).toBe(200);
        job = polled.body;
        if (job.state === 'succeeded' || job.state === 'failed') {
          break;
        }
      }
      expect(job?.state).toBe('succeeded');
      expect(job?.progress.percent).toBe(100);
      expect(job?.progress.completed).toBe(job?.progress.total);
      const result = job?.result;
      expect(result?.embeddings).toBeGreaterThan(0);
      expect(result?.summaries).toBeGreaterThan(0);

      const cache = job?.status.scopes.find(scope => scope.scope === 'cache');
      expect(cache?.count).toBe((result?.embeddings ?? 0) + (result?.summaries ?? 0));
      expect(cache?.bytes).toBeGreaterThan(0);

      const embeddingFiles = readdirSync(path.join(adrDir, '.embeddings')).filter(name => name.endsWith('.json'));
      const summaryFiles = readdirSync(path.join(adrDir, '.summaries')).filter(name => name.endsWith('.json'));
      expect(embeddingFiles.length).toBe(result?.embeddings);
      expect(summaryFiles.length).toBe(result?.summaries);
    } finally {
      const restore = await getConfig();
      await updateConfig(
        {
          adrDir: config.body.adrDir,
          aiProvider: config.body.aiProvider,
          templates: config.body.templates ?? [],
          aiEnabled: config.body.aiEnabled,
          sidecarAutoUpdate: config.body.sidecarAutoUpdate,
          aiEmbeddingModel: config.body.aiEmbeddingModel,
          aiChatModel: config.body.aiChatModel,
          aiSummaryModel: config.body.aiSummaryModel,
          aiSearchModel: config.body.aiSearchModel,
          aiSearchPrompt: config.body.aiSearchPrompt,
          aiSearchAnswerPrompt: config.body.aiSearchAnswerPrompt,
          aiChatSystemPrompt: config.body.aiChatSystemPrompt,
          aiWebSearchProvider: config.body.aiWebSearchProvider,
        },
        restore.etag,
      );
    }
  });

  test('manual sidecar updates are refused while auto-update is enabled and missing mode only fills gaps', async () => {
    const config = await getConfig();
    try {
      await seedTarget('13131313-1313-4313-8313-131313131313', 'E2E sidecar missing target');
      await enableFakeChat({ sidecarAutoUpdate: true });

      const refused = await apiFetch<{ title?: string }>('/api/maintenance/recalculate-sidecars?mode=missing', {
        method: 'POST',
      });
      expect(refused.status).toBe(409);

      const current = await getConfig();
      const disabled = await updateConfig(
        {
          adrDir: current.body.adrDir,
          aiProvider: 'fake',
          templates: current.body.templates ?? [],
          aiEnabled: true,
          sidecarAutoUpdate: false,
        },
        current.etag,
      );
      expect(disabled.status).toBe(200);

      const cleared = await apiFetch<{ results: { scope: string; deleted: number }[] }>('/api/maintenance/cleanup', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ scopes: ['cache'], dryRun: false, confirm: true }),
      });
      expect(cleared.status).toBe(200);

      type SidecarJob = {
        state: 'queued' | 'running' | 'succeeded' | 'failed';
        progress: { percent: number; completed: number; total: number };
        result?: { embeddings: number; summaries: number };
      };
      const runMissing = async (): Promise<SidecarJob> => {
        const started = await apiFetch<{ jobId: string; statusUrl: string }>(
          '/api/maintenance/recalculate-sidecars?mode=missing',
          { method: 'POST' },
        );
        expect(started.status).toBe(202);
        for (let attempt = 0; attempt < 300; attempt++) {
          await new Promise(resolve => setTimeout(resolve, 100));
          const polled = await apiFetch<SidecarJob>(started.body.statusUrl);
          expect(polled.status).toBe(200);
          if (polled.body.state === 'succeeded' || polled.body.state === 'failed') {
            return polled.body;
          }
        }
        throw new Error('missing sidecar job did not finish');
      };

      const first = await runMissing();
      expect(first.state).toBe('succeeded');
      expect(first.result?.embeddings).toBeGreaterThan(0);
      expect(first.result?.summaries).toBeGreaterThan(0);

      const second = await runMissing();
      expect(second.state).toBe('succeeded');
      expect(second.result?.embeddings).toBe(0);
      expect(second.result?.summaries).toBe(0);
    } finally {
      const restore = await getConfig();
      await updateConfig(
        {
          adrDir: config.body.adrDir,
          aiProvider: config.body.aiProvider,
          templates: config.body.templates ?? [],
          aiEnabled: config.body.aiEnabled,
          sidecarAutoUpdate: config.body.sidecarAutoUpdate,
        },
        restore.etag,
      );
    }
  });

  test('auto-update refreshes sidecars after an ADR change on disk', async () => {
    const config = await getConfig();
    const adrDir = path.join(loadState().projectDir, config.body.adrDir);
    const payload = adrPayload({ title: 'E2E auto sidecar target' });
    try {
      await enableFakeChat({ sidecarAutoUpdate: true });
      const cleared = await apiFetch('/api/maintenance/cleanup', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ scopes: ['cache'], dryRun: false, confirm: true }),
      });
      expect(cleared.status).toBe(200);

      const created = await createAdr(payload);
      expect(created.status).toBe(200);

      let summaries = 0;
      let embeddings = 0;
      const deadline = Date.now() + 15_000;
      while (Date.now() < deadline) {
        summaries = existsSync(path.join(adrDir, '.summaries'))
          ? readdirSync(path.join(adrDir, '.summaries')).filter(name => name.endsWith('.json')).length
          : 0;
        embeddings = existsSync(path.join(adrDir, '.embeddings'))
          ? readdirSync(path.join(adrDir, '.embeddings')).filter(name => name.endsWith('.json')).length
          : 0;
        if (summaries > 0 && embeddings > 0) {
          break;
        }
        await new Promise(resolve => setTimeout(resolve, 200));
      }
      expect(summaries).toBeGreaterThan(0);
      expect(embeddings).toBeGreaterThan(0);
    } finally {
      const current = await getAdr(payload.id);
      if (current.status === 200) {
        await deleteAdr(payload.id, current.etag);
      }
      const restore = await getConfig();
      await updateConfig(
        {
          adrDir: config.body.adrDir,
          aiProvider: config.body.aiProvider,
          templates: config.body.templates ?? [],
          aiEnabled: config.body.aiEnabled,
          sidecarAutoUpdate: config.body.sidecarAutoUpdate,
        },
        restore.etag,
      );
    }
  });

  test('concurrent chat runs are rejected with 409 run_active', async () => {
    const config = await getConfig();
    await updateConfig(
      {
        adrDir: config.body.adrDir,
        aiProvider: 'fake',
        templates: config.body.templates ?? [],
        aiEnabled: true,
      },
      config.etag,
    );

    try {
      let markStarted: () => void = () => {};
      const started = new Promise<void>(resolve => {
        markStarted = resolve;
      });
      const pending = postChatStream(
        'slow-lock: take your time so the run stays active',
        event => {
          if (event.type === 'run.started') {
            markStarted();
          }
        },
      );
      await started;
      const activeCleanup = await apiFetch('/api/maintenance/cleanup', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ scopes: ['chat-state'], dryRun: false, confirm: true }),
      });
      expect(activeCleanup.status).toBe(409);
      const activeConfig = await getConfig();
      const savedConfig = await updateConfig(
        {
          adrDir: activeConfig.body.adrDir,
          aiProvider: 'fake',
          templates: activeConfig.body.templates ?? [],
          aiEnabled: true,
        },
        activeConfig.etag,
      );
      expect(savedConfig.status).toBe(200);
      const conflict = await postChatTurn('a second message during the active run');
      expect(conflict.status).toBe(409);
      expect((conflict.body as { code?: string }).code).toBe('run_active');

      const done = await pending;
      expect(done.at(-1)?.type).toBe('run.finished');
    } finally {
      const restore = await getConfig();
      await updateConfig(
        {
          adrDir: config.body.adrDir,
          aiProvider: config.body.aiProvider,
          templates: config.body.templates ?? [],
          aiEnabled: config.body.aiEnabled,
        },
        restore.etag,
      );
    }
  });

  test('an agent write applies immediately and records a pending change group', async () => {
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await enableFakeChat();
    try {
      const turn = await postChatTurn('edit: rework the decision body of the target ADR', { mode: 'edit' });
      expect(turn.status).toBe(200);
      expect((turn.body ?? []).some(event => event.type === 'write.proposed')).toBe(false);
      const applied = (turn.body ?? []).find(event => event.type === 'change.applied');
      expect(applied?.change?.groupId).toBeTruthy();
      expect(applied?.change?.files?.[0]?.path).toContain('e2e-chat-edit-target');

      // The file already changed: there is no second apply step.
      const current = await getAdr(EDIT_TARGET);
      expect(current.status).toBe(200);
      expect(current.body.body).toContain('WAL mode enabled');

      const list = await listChanges();
      expect(list.status).toBe(200);
      expect(typeof list.body.revision).toBe('number');
      const groups = groupsWith(list.body.groups ?? [], record => record.adrUuid === EDIT_TARGET);
      expect(groups.length).toBeGreaterThan(0);
      const record = groups[0]?.records.find(entry => entry.adrUuid === EDIT_TARGET);
      expect(record?.state).toBe('pending');
      expect(record?.revertible).not.toBe(false);
      expect(record?.blockCount ?? 0).toBeGreaterThan(0);
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
    }
  });

  test('three singular writes are listed as three one-file change groups', async () => {
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await seedTarget(SECOND_TARGET, 'E2E chat second target');
    const existing = await getAdr(THIRD_TARGET);
    if (existing.status === 200) {
      await deleteAdr(THIRD_TARGET, existing.etag);
    }
    await enableFakeChat();
    try {
      const turn = await postChatTurn('batch: retitle and link the decisions', { mode: 'edit' });
      const applied = (turn.body ?? []).filter(event => event.type === 'change.applied');
      expect(applied).toHaveLength(3);
      expect(applied.every(event => event.change?.files?.length === 1)).toBe(true);
      const groupIds = applied.map(event => event.change?.groupId);
      expect(new Set(groupIds).size).toBe(3);

      const list = await listChanges();
      const groups = (list.body.groups ?? []).filter(entry => groupIds.includes(entry.id));
      expect(groups).toHaveLength(3);
      expect(groups.every(group => group.records.length === 1)).toBe(true);
      expect(groups.map(group => group.records[0]?.operation).sort()).toEqual(['create', 'update', 'update']);
      expect(groups.every(group => group.records[0]?.state === 'pending')).toBe(true);
      expect(groups.some(group => (group.summary ?? '').includes('Retitle the storage decision'))).toBe(true);
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
      await resetTarget(SECOND_TARGET, 'E2E chat second target');
      const created = await getAdr(THIRD_TARGET);
      if (created.status === 200) {
        await deleteAdr(THIRD_TARGET, created.etag);
      }
    }
  });

  test('keep all and revert all span every change group', async () => {
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await seedTarget(SECOND_TARGET, 'E2E chat second target');
    const existing = await getAdr(THIRD_TARGET);
    if (existing.status === 200) {
      await deleteAdr(THIRD_TARGET, existing.etag);
    }
    await enableFakeChat();
    try {
      const turn = await postChatTurn('batch: retitle and link the decisions', { mode: 'edit' });
      expect((turn.body ?? []).filter(event => event.type === 'change.applied')).toHaveLength(3);

      const reverted = await revertAllChanges();
      expect(reverted.status).toBe(200);
      expect((reverted.body.reverted ?? []).length).toBeGreaterThanOrEqual(3);
      expect((await getAdr(EDIT_TARGET)).body.title).toBe('E2E chat edit target');
      expect((await getAdr(SECOND_TARGET)).body.body).not.toContain('the storage decision');
      expect((await getAdr(THIRD_TARGET)).status).toBe(404);
      expect((await listChanges()).body.groups ?? []).toEqual([]);

      const again = await postChatTurn('batch: retitle and link the decisions', { mode: 'edit' });
      expect((again.body ?? []).filter(event => event.type === 'change.applied')).toHaveLength(3);
      const kept = await keepAllChanges();
      expect(kept.status).toBe(200);
      expect((kept.body.kept ?? []).length).toBeGreaterThanOrEqual(3);
      expect((await getAdr(EDIT_TARGET)).body.title).toBe('Use SQLite for embedded analytics');
      expect((await getAdr(SECOND_TARGET)).body.body).toContain('the storage decision');
      expect((await getAdr(THIRD_TARGET)).status).toBe(200);
      expect((await listChanges()).body.groups ?? []).toEqual([]);
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
      await resetTarget(SECOND_TARGET, 'E2E chat second target');
      await deleteIfExists(THIRD_TARGET);
    }
  });

  test('keeping a change drops its undo record but leaves the content', async () => {
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await enableFakeChat();
    try {
      const turn = await postChatTurn('edit: rework the decision body of the target ADR', { mode: 'edit' });
      const record = changedRecord(turn.body);
      const kept = await keepChange(record.id);
      expect(kept.status).toBe(200);

      const current = await getAdr(EDIT_TARGET);
      expect(current.body.body).toContain('WAL mode enabled');
      const list = await listChanges();
      const listed = (list.body.groups ?? [])
        .flatMap(group => group.records)
        .find(entry => entry.id === record.id);
      // Keeping the only pending record compacts the chain and drops the
      // undo record entirely; the content stays.
      expect(listed).toBeUndefined();
      expect((await getChange(record.id)).status).toBe(404);
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
    }
  });

  test('successive writes to one file form one revertible change set', async () => {
    await seedTarget(
      NON_OVERLAP_TARGET,
      'Older newer target',
      '## Context\n\nOriginal context.\n\n## Decision\n\nOriginal decision.\n\n## Consequences\n\nOriginal consequences.',
    );
    await enableFakeChat();
    try {
      const older = await postChatTurn('older-change: update the context', { mode: 'edit' });
      const olderRecord = changedRecord(older.body);
      const newer = await postChatTurn('newer-change: append later notes', { mode: 'edit' });
      const newerRecord = changedRecord(newer.body);
      expect((await getAdr(NON_OVERLAP_TARGET)).body.body).toContain('Newer marker');

      // The second write folds into the same change set; the first ID is gone.
      expect((await revertChange(olderRecord.id)).status).toBe(404);
      const list = await listChanges();
      const records = (list.body.groups ?? []).flatMap(group => group.records);
      expect(records.filter(entry => entry.path.includes(NON_OVERLAP_TARGET))).toHaveLength(1);
      expect(records.find(entry => entry.id === newerRecord.id)?.state).toBe('pending');

      const reverted = await revertChange(newerRecord.id);
      expect(reverted.status).toBe(200);
      const current = await getAdr(NON_OVERLAP_TARGET);
      expect(current.body.body).toContain('Original context.');
      expect(current.body.body).not.toContain('Older context marker.');
      expect(current.body.body).not.toContain('Newer marker.');
      const after = await listChanges();
      expect((after.body.groups ?? []).flatMap(group => group.records).find(entry => entry.id === newerRecord.id)).toBeUndefined();
    } finally {
      await clearChatHistory();
      await resetTarget(
        NON_OVERLAP_TARGET,
        'Older newer target',
        '## Context\n\nOriginal context.\n\n## Decision\n\nOriginal decision.\n\n## Consequences\n\nOriginal consequences.',
      );
    }
  });

  test('overlapping writes fold into one aggregate change set', async () => {
    await seedTarget(
      OVERLAP_TARGET,
      'Overlap target',
      '## Context\n\nOverlap context.\n\n## Decision\n\nOriginal decision text.\n\n## Consequences\n\nOverlap consequences.',
    );
    await enableFakeChat();
    try {
      const older = await postChatTurn('overlap-older: set the first text', { mode: 'edit' });
      const olderRecord = changedRecord(older.body);
      const newer = await postChatTurn('overlap-newer: set the second text', { mode: 'edit' });
      const newerRecord = changedRecord(newer.body);

      expect((await revertChange(olderRecord.id)).status).toBe(404);
      const detail = await getChange(newerRecord.id);
      expect(detail.status).toBe(200);
      expect(detail.body.state).toBe('pending');
      expect(detail.body.blocks.length).toBeGreaterThanOrEqual(1);
      const current = await getAdr(OVERLAP_TARGET);
      expect(current.body.body).toContain('Second decision text.');

      const reverted = await revertChange(newerRecord.id);
      expect(reverted.status).toBe(200);
      expect((await getAdr(OVERLAP_TARGET)).body.body).toContain('Original decision text.');
    } finally {
      await clearChatHistory();
      await resetTarget(
        OVERLAP_TARGET,
        'Overlap target',
        '## Context\n\nOverlap context.\n\n## Decision\n\nOriginal decision text.\n\n## Consequences\n\nOverlap consequences.',
      );
    }
  });

  test('restore requires confirmation and reverts all undecided changes', async () => {
    await seedTarget(
      NON_OVERLAP_TARGET,
      'Older newer target',
      '## Context\n\nOriginal context.\n\n## Decision\n\nOriginal decision.\n\n## Consequences\n\nOriginal consequences.',
    );
    await enableFakeChat();
    try {
      await postChatTurn('older-change: update the context', { mode: 'edit' });
      const newer = await postChatTurn('newer-change: append later notes', { mode: 'edit' });
      const newerRecord = changedRecord(newer.body);

      const unconfirmed = await restoreChange(newerRecord.id, { confirm: false });
      expect([400, 409, 422]).toContain(unconfirmed.status);

      const restored = await restoreChange(newerRecord.id, { confirm: true });
      expect(restored.status).toBe(200);
      const current = await getAdr(NON_OVERLAP_TARGET);
      expect(current.body.body).toContain('Original context.');
      expect(current.body.body).toContain('Original decision.');
      expect(current.body.body).not.toContain('Newer marker.');
    } finally {
      await clearChatHistory();
      await resetTarget(
        NON_OVERLAP_TARGET,
        'Older newer target',
        '## Context\n\nOriginal context.\n\n## Decision\n\nOriginal decision.\n\n## Consequences\n\nOriginal consequences.',
      );
    }
  });

  test('reverting one block keeps the other block of the same change', async () => {
    await seedTarget(
      BLOCK_TARGET,
      'Block target',
      '## Context\n\nOriginal block context.\n\n## Decision\n\nStable decision.\n\n## Consequences\n\nOriginal block consequences.',
    );
    await enableFakeChat();
    try {
      const turn = await postChatTurn('change-blocks: change two sections', { mode: 'edit' });
      const record = changedRecord(turn.body);
      const detail = await getChange(record.id);
      expect(detail.status).toBe(200);
      expect(detail.body.blocks.length).toBeGreaterThanOrEqual(2);
      expect(detail.body.reverseDiff.length).toBeGreaterThan(0);
      const contextBlock = detail.body.blocks.find(block => block.newText.includes('Block one changed'));
      expect(contextBlock).toBeTruthy();

      const reverted = await revertBlock(record.id, contextBlock!.id);
      expect(reverted.status).toBe(200);
      const current = await getAdr(BLOCK_TARGET);
      expect(current.body.body).not.toContain('Block one changed');
      expect(current.body.body).toContain('Block two changed');

      const after = await getChange(record.id);
      expect(after.status).toBe(200);
      expect(after.body.blocks.find(block => block.id === contextBlock!.id)).toBeUndefined();
      expect(after.body.blocks.every(block => block.state === 'pending')).toBe(true);
    } finally {
      await clearChatHistory();
      await resetTarget(
        BLOCK_TARGET,
        'Block target',
        '## Context\n\nOriginal block context.\n\n## Decision\n\nStable decision.\n\n## Consequences\n\nOriginal block consequences.',
      );
    }
  });

  test('deleting an ADR returns a full-file removal that can be reverted', async () => {
    const DELETED = 'dddddddd-dddd-4ddd-8ddd-dddddddddddd';
    await seedTarget(
      DELETED,
      'Obsolete decision',
      '## Context\n\nObsolete context.\n\n## Decision\n\nObsolete decision.\n\n## Consequences\n\nObsolete consequences.',
    );
    await enableFakeChat();
    try {
      const turn = await postChatTurn('delete-adr: remove the obsolete decision', { mode: 'edit' });
      const record = changedRecord(turn.body);
      expect(record.operation).toBe('delete');
      expect((await getAdr(DELETED)).status).toBe(404);

      const detail = await getChange(record.id);
      expect(detail.status).toBe(200);
      expect(detail.body.operation).toBe('delete');
      expect(detail.body.newContent).toBe('');
      expect(detail.body.oldContent).toContain('Obsolete decision');
      expect(detail.body.diff).toContain('-# Obsolete decision');
      expect(detail.body.removed).toBeGreaterThan(0);
      expect(detail.body.added).toBe(0);

      const reverted = await revertChange(record.id);
      expect(reverted.status).toBe(200);
      const restored = await getAdr(DELETED);
      expect(restored.status).toBe(200);
      expect(restored.body.body).toContain('Obsolete context.');
      expect((await getChange(record.id)).status).toBe(404);
    } finally {
      await clearChatHistory();
      const current = await getAdr(DELETED);
      if (current.status === 200) {
        await deleteAdr(DELETED, current.etag);
      }
    }
  });

  test('a merged title adoption and the deleted successor revert together', async () => {
    const SURVIVOR = '55555555-5555-4555-8555-555555555555';
    const SUCCESSOR = '66666666-6666-4666-8666-666666666666';
    const SURVIVOR_BODY = '## Context\n\nOriginal context.\n\n## Decision\n\nOriginal decision.\n\n## Consequences\n\nOriginal consequences.';
    await seedTarget(
      SUCCESSOR,
      'Use DuckDB for embedded reporting',
      '## Context\n\nSuccessor context.\n\n## Decision\n\nSuccessor decision.\n\n## Consequences\n\nSuccessor consequences.',
    );
    const existing = await getAdr(SURVIVOR);
    if (existing.status === 200) {
      await deleteAdr(SURVIVOR, existing.etag);
    }
    const seeded = await createAdr({
      ...adrPayload({
        id: SURVIVOR,
        title: 'Use DuckDB for local reporting',
        status: 'superseded',
        body: SURVIVOR_BODY,
      }),
      supersededBy: `adr://${SUCCESSOR}/use-duckdb-for-embedded-reporting.md`,
    });
    expect(seeded.status).toBe(200);
    await enableFakeChat();
    try {
      await postChatTurn('merge-delete: merge the successor then adopt its title', { mode: 'edit' });

      const changes = await listChanges();
      const records = (changes.body.groups ?? []).flatMap(group => group.records ?? []);
      const deleteRecord = records.find(record => record.operation === 'delete' && record.adrUuid === SUCCESSOR);
      const survivorRecord = records.find(record => record.adrUuid === SURVIVOR);
      expect(deleteRecord).toBeTruthy();
      expect(survivorRecord).toBeTruthy();

      // The delete cannot be reverted alone: the survivor still uses its title.
      const deleteDetail = await getChange(deleteRecord!.id);
      expect(deleteDetail.status).toBe(200);
      expect(deleteDetail.body.state).toBe('blocked');
      expect(deleteDetail.body.blockedReason).toContain('use duckdb for embedded reporting');
      expect((await revertChange(deleteRecord!.id)).status).toBe(409);

      // The update is allowed with a warning: its pre-image points at the
      // deleted successor until the paired delete is restored.
      const survivorDetail = await getChange(survivorRecord!.id);
      expect(survivorDetail.status).toBe(200);
      expect(survivorDetail.body.state).toBe('pending');
      expect(survivorDetail.body.restoreWarning).toContain('supersededBy');

      const reverted = await revertAllChanges();
      expect(reverted.status).toBe(200);
      expect((reverted.body.reverted ?? []).length).toBe(2);

      const restoredSurvivor = await getAdr(SURVIVOR);
      expect(restoredSurvivor.status).toBe(200);
      expect(restoredSurvivor.body.title).toBe('Use DuckDB for local reporting');
      expect(restoredSurvivor.body.status).toBe('superseded');
      expect(restoredSurvivor.body.supersededBy).toContain(SUCCESSOR);

      const restoredSuccessor = await getAdr(SUCCESSOR);
      expect(restoredSuccessor.status).toBe(200);
      expect(restoredSuccessor.body.title).toBe('Use DuckDB for embedded reporting');
    } finally {
      await clearChatHistory();
      for (const id of [SURVIVOR, SUCCESSOR]) {
        const current = await getAdr(id);
        if (current.status === 200) {
          await deleteAdr(id, current.etag);
        }
      }
    }
  });

  test('a one-word edit is one grouped block', async () => {
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await enableFakeChat();
    try {
      const turn = await postChatTurn('word-change: change one word', { mode: 'edit' });
      const record = changedRecord(turn.body);
      const detail = await getChange(record.id);
      expect(detail.status).toBe(200);
      expect(detail.body.blocks).toHaveLength(1);
      expect(detail.body.blocks[0].oldText).toContain('original');
      expect(detail.body.blocks[0].newText).toContain('changed');
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
    }
  });

  test('an external file write makes the pending change stale and refuses undo', async () => {
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await enableFakeChat();
    try {
      const turn = await postChatTurn('edit: rework the decision body of the target ADR', { mode: 'edit' });
      const record = changedRecord(turn.body);
      const adrDir = path.join(loadState().projectDir, (await getConfig()).body.adrDir);
      const filename = readdirSync(adrDir).find(name => name.endsWith(`_${EDIT_TARGET}.md`));
      expect(filename).toBeTruthy();
      writeFileSync(path.join(adrDir, filename as string), `${readFileSync(path.join(adrDir, filename as string), 'utf8')}\nExternal edit.\n`);

      const detail = await getChange(record.id);
      expect(detail.status).toBe(200);
      expect(detail.body.state).toBe('stale');
      const refused = await revertChange(record.id);
      expect(refused.status).toBe(409);
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
    }
  });

  test('a manual save inside an agent block accepts it', async () => {
    await clearChatHistory();
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await enableFakeChat();
    try {
      const turn = await postChatTurn('edit: rework the decision body of the target ADR', { mode: 'edit' });
      const record = changedRecord(turn.body);
      const current = await getAdr(EDIT_TARGET);
      const manual = current.body.body.replace('WAL mode enabled', 'Manually rewritten after the agent write');
      const saved = await updateAdr(EDIT_TARGET, { ...current.body, body: manual }, current.etag);
      expect(saved.status).toBe(200);

      // The saved edit decides the edited block; the untouched context block
      // stays pending.
      const detail = await getChange(record.id);
      expect(detail.status).toBe(200);
      expect(detail.body.state).toBe('pending');
      expect(detail.body.blocks.some(block => block.newText.includes('WAL mode enabled'))).toBe(false);
      expect((await getAdr(EDIT_TARGET)).body.body).toContain('Manually rewritten after the agent write');
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
    }
  });

  test('a manual save outside an agent block rebases the chain and keeps undo', async () => {
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await enableFakeChat();
    try {
      const turn = await postChatTurn('edit: rework the decision body of the target ADR', { mode: 'edit' });
      const record = changedRecord(turn.body);
      const current = await getAdr(EDIT_TARGET);
      const manual = `${current.body.body}\n\n## Manual note\n\nAdded by the user after the agent write.`;
      const saved = await updateAdr(EDIT_TARGET, { ...current.body, body: manual }, current.etag);
      expect(saved.status).toBe(200);

      const detail = await getChange(record.id);
      expect(detail.status).toBe(200);
      expect(detail.body.stale).not.toBe(true);
      expect(detail.body.state).toBe('pending');

      const reverted = await revertChange(record.id);
      expect(reverted.status).toBe(200);
      const after = await getAdr(EDIT_TARGET);
      expect(after.body.body).not.toContain('WAL mode enabled');
      expect(after.body.body).toContain('Added by the user after the agent write.');
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
    }
  });

  test('a lint auto-fix after an agent retitle keeps the change revertible', async () => {    await seedTarget(FIXER_TARGET, 'Fixer target', '## Context\n\nFixer context.\n\n## Decision\n\nThe fixer target decision.\n\n## Consequences\n\nFixer consequences.');
    await enableFakeChat();
    try {
      const turn = await postChatTurn('retitle: rename the fixer target', { mode: 'edit' });
      const record = changedRecord(turn.body);
      expect((await getAdr(FIXER_TARGET)).body.title).toBe('Retitled by agent');
      expect((await fixLint()).status).toBe(200);

      const detail = await getChange(record.id);
      expect(detail.status).toBe(200);
      expect(detail.body.stale).not.toBe(true);
      expect(detail.body.state).toBe('pending');
      const reverted = await revertChange(record.id);
      expect(reverted.status).toBe(200);
      const current = await getAdr(FIXER_TARGET);
      expect(current.body.title).toBe('Fixer target');
      expect(current.body.body).toContain('The fixer target decision.');
    } finally {
      await clearChatHistory();
      await resetTarget(FIXER_TARGET, 'Fixer target', '## Context\n\nFixer context.\n\n## Decision\n\nThe fixer target decision.\n\n## Consequences\n\nFixer consequences.');
    }
  });

  test('reverting a supersede group restores the old ADR and removes the replacement', async () => {
    const REPLACEMENT = '88888888-8888-4888-8888-888888888888';
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    const existing = await getAdr(REPLACEMENT);
    if (existing.status === 200) {
      await deleteAdr(REPLACEMENT, existing.etag);
    }
    await enableFakeChat();
    try {
      const turn = await postChatTurn('supersede: replace the target decision', { mode: 'edit' });
      const applied = (turn.body ?? []).find(event => event.type === 'change.applied');
      const groupId = applied?.change?.groupId;
      expect(groupId).toBeTruthy();
      expect(applied?.change?.files).toHaveLength(2);

      const reverted = await revertGroup(groupId as string);
      expect(reverted.status).toBe(200);

      expect((await getAdr(EDIT_TARGET)).body.title).toBe('E2E chat edit target');
      expect((await getAdr(EDIT_TARGET)).body.status).toBe('accepted');
      expect((await getAdr(REPLACEMENT)).status).toBe(404);
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
      const replacement = await getAdr(REPLACEMENT);
      if (replacement.status === 200) {
        await deleteAdr(REPLACEMENT, replacement.etag);
      }
    }
  });

  test('update_adr un-supersedes an ADR and clears supersededBy and notes', async () => {
    const REPLACEMENT = '99999999-9999-4999-8999-999999999998';
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await seedTarget(REPLACEMENT, 'Replacement decision');
    const current = await getAdr(EDIT_TARGET);
    const marked = await updateAdr(
      EDIT_TARGET,
      {
        ...current.body,
        status: 'superseded',
        supersededBy: `replacement-decision_${REPLACEMENT}.md`,
        notes: 'old notes',
      },
      current.etag,
    );
    expect(marked.status).toBe(200);
    await enableFakeChat();
    try {
      const turn = await postChatTurn('restore-status: restore the target decision', { mode: 'edit' });
      expect(turn.status, JSON.stringify(turn.body)).toBe(200);
      const applied = (turn.body ?? []).find(event => event.type === 'change.applied');
      expect(applied?.change?.files?.[0]?.adrUuid).toBe(EDIT_TARGET);

      const updated = await getAdr(EDIT_TARGET);
      expect(updated.body.status).toBe('accepted');
      expect(updated.body.supersededBy).toBe('');
      expect(updated.body.notes).toBe('');
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
      await deleteIfExists(REPLACEMENT);
    }
  });

  test('a body update without a read is refused by the write guard', async () => {
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    const before = await getAdr(EDIT_TARGET);
    await enableFakeChat();
    try {
      const turn = await postChatTurn('write-guard: try the target', { mode: 'edit' });
      expect(turn.status, JSON.stringify(turn.body)).toBe(200);
      const finished = (turn.body ?? []).find(event =>
        event.type === 'tool.finished' && event.toolName === 'decision-forge.update_adr',
      );
      expect(finished?.toolOk).toBe(false);
      expect(finished?.toolError).toContain('re-read');
      const after = await getAdr(EDIT_TARGET);
      expect(after.body.body).toBe(before.body.body);
      expect((turn.body ?? []).some(event => event.type === 'change.applied')).toBe(false);
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
    }
  });

  test('an AI create with a label outside the project taxonomy is refused', async () => {
    const GUARDED = '77777777-7777-4777-8777-777777777777';
    await deleteIfExists(GUARDED);
    await enableFakeChat();
    try {
      const turn = await postChatTurn('label-guard: create with an undefined label', { mode: 'edit' });
      expect(turn.status, JSON.stringify(turn.body)).toBe(200);
      const finished = (turn.body ?? []).find(event =>
        event.type === 'tool.finished' && event.toolName === 'decision-forge.create_adr',
      );
      expect(finished?.toolOk).toBe(false);
      expect(finished?.toolError).toContain('unknownLabel');
      expect((await getAdr(GUARDED)).status).toBe(404);
      expect((turn.body ?? []).some(event => event.type === 'change.applied')).toBe(false);
    } finally {
      await clearChatHistory();
      await deleteIfExists(GUARDED);
    }
  });

  test('clearing the conversation settles every pending change and keeps the content', async () => {
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await enableFakeChat();
    try {
      const turn = await postChatTurn('edit: rework the decision body of the target ADR', { mode: 'edit' });
      const record = changedRecord(turn.body);
      expect((await listChanges()).body.groups ?? []).not.toEqual([]);

      const cleared = await clearChatHistory();
      expect(cleared.status).toBe(200);
      expect(cleared.body?.cleared).toBe(true);
      expect((cleared.body?.settledChanges ?? 0)).toBeGreaterThanOrEqual(1);
      expect((await listChanges()).body.groups ?? []).toEqual([]);

      // Settle does not write: the applied content stays, but undo is gone.
      expect((await getAdr(EDIT_TARGET)).body.body).toContain('WAL mode enabled');
      expect((await revertChange(record.id)).status).toBe(404);
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
    }
  });

  test('the agent can read the real CLI help', async () => {
    await enableFakeChat();
    try {
      const turn = await postChatTurn('cli-help: show the adr lint flags', { mode: 'read' });
      const tool = (turn.body ?? []).find(event => event.type === 'tool.finished' && event.toolName === 'decision-forge.cli_help');
      expect(tool?.toolOk).toBe(true);
      expect(turn.body ?? []).toContainEqual(expect.objectContaining({ type: 'message.delta' }));
      expect((turn.body ?? []).map(event => event.delta ?? '').join('')).toContain('--fix');
    } finally {
      await clearChatHistory();
    }
  });

  test('read mode registers no write tool and the content stays unchanged', async () => {
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await enableFakeChat();
    try {
      const turn = await postChatTurn('edit: rework the decision body of the target ADR', { mode: 'read' });
      expect(turn.status).toBe(200);
      expect((turn.body ?? []).some(event => event.type === 'change.applied')).toBe(false);
      const tool = (turn.body ?? []).find(event => event.type === 'tool.finished' && event.toolName === 'decision-forge.update_adr');
      expect(tool?.toolOk).not.toBe(true);
      expect((await getAdr(EDIT_TARGET)).body.body).toContain('Keep the original text.');
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
    }
  });

  test('the dirty-target guard declines the whole group when the user cancels', async () => {
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await enableFakeChat();
    try {
      let dirtyRunId = '';
      const events = await postChatStream('edit: rework the dirty target', async (event) => {
        if (event.type === 'change.dirty-target') {
          expect(event.dirtyTarget?.adrId).toBe(EDIT_TARGET);
          dirtyRunId = event.dirtyTarget?.runId ?? '';
          const decision = await postChatDecision(dirtyRunId, 'decline');
          expect(decision.status).toBe(200);
        }
      }, { mode: 'edit', adrId: EDIT_TARGET, view: 'editor', dirtyAdrId: EDIT_TARGET });

      expect(dirtyRunId).not.toBe('');
      expect(events.some(event => event.type === 'change.dirty-target')).toBe(true);
      expect(events.some(event => event.type === 'change.applied')).toBe(false);
      expect((await getAdr(EDIT_TARGET)).body.body).toContain('Keep the original text.');
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
    }
  });

  test('the dirty-target save decision refuses the call so the model can re-read', async () => {
    await seedTarget(EDIT_TARGET, 'E2E chat edit target');
    await enableFakeChat();
    try {
      const events = await postChatStream('edit: rework the dirty target', async (event) => {
        if (event.type === 'change.dirty-target') {
          const decision = await postChatDecision(event.dirtyTarget?.runId ?? '', 'save');
          expect(decision.status).toBe(200);
        }
      }, { mode: 'edit', adrId: EDIT_TARGET, view: 'editor', dirtyAdrId: EDIT_TARGET });

      expect(events.some(event => event.type === 'change.applied')).toBe(false);
      const tool = events.find(event => event.type === 'tool.finished' && event.toolName === 'decision-forge.update_adr');
      expect(tool?.toolOk).not.toBe(true);
      expect((tool?.toolError ?? '').toLowerCase()).toMatch(/re-read|retry|saved/);
      expect((await getAdr(EDIT_TARGET)).body.body).toContain('Keep the original text.');
    } finally {
      await clearChatHistory();
      await resetTarget(EDIT_TARGET, 'E2E chat edit target');
    }
  });

  test('a structured interview question can be answered mid-run and creates the ADR', async () => {
    await enableFakeChat();
    await removeInterviewAdr();
    const title = 'E2E interview decision';
    try {
      let answers = 0;
      const events = await postChatStream('interview: create an ADR', async (event) => {
        if (event.type !== 'question.asked') {
          return;
        }
        expect(event.runId).toBeTruthy();
        expect(event.questionId).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i);
        expect(event.question).toBeTruthy();
        expect(event.allowText).toBe(true);
        if (answers === 0) {
          expect(event.options).toContain('A recurring integration failure');
          const response = await postChatAnswer({
            runId: event.runId ?? '',
            questionId: event.questionId ?? '',
            selected: [event.options?.[0] ?? ''],
            text: 'Because the integration kept timing out.',
          });
          expect(response.status).toBe(200);
        } else {
          expect(event.multiple).toBe(true);
          const response = await postChatAnswer({
            runId: event.runId ?? '',
            questionId: event.questionId ?? '',
            selected: ['Reliability', 'Simplicity'],
          });
          expect(response.status).toBe(200);
        }
        answers++;
      }, { mode: 'edit' });

      expect(answers).toBe(2);
      expect(events.some(event => event.type === 'change.applied')).toBe(true);
      const listing = await listAdrs();
      const created = listing.body.items.find(item => item.title === title);
      expect(created).toBeTruthy();

      const history = await getChatHistory();
      const askTools = history.body
        .flatMap(turn => turn.tools ?? [])
        .filter(tool => tool.name === 'decision-forge.ask_user' && tool.ok);
      expect(askTools.length).toBe(2);
      expect(askTools[0]?.detail).toContain('A recurring integration failure');
      expect(askTools[0]?.detail).toContain('Because the integration kept timing out.');
      expect(askTools[1]?.detail).toContain('Selected: Reliability, Simplicity');

      if (created) {
        const current = await getAdr(created.id);
        await deleteAdr(created.id, current.etag);
      }
    } finally {
      await clearChatHistory();
    }
  });

  test('the answer endpoint refuses an unknown question or an option that was not asked', async () => {
    await enableFakeChat();
    await removeInterviewAdr();
    try {
      let answers = 0;
      const events = await postChatStream('interview: create an ADR', async (event) => {
        if (event.type !== 'question.asked') {
          return;
        }
        if (answers === 0) {
          const wrongQuestion = await postChatAnswer({
            runId: event.runId ?? '',
            questionId: 'not-the-question',
            selected: ['A recurring integration failure'],
          });
          expect(wrongQuestion.status).toBe(404);
          const unknownOption = await postChatAnswer({
            runId: event.runId ?? '',
            questionId: event.questionId ?? '',
            selected: ['Not an option'],
          });
          expect(unknownOption.status).toBe(400);
          const skipped = await postChatAnswer({
            runId: event.runId ?? '',
            questionId: event.questionId ?? '',
            skipped: true,
          });
          expect(skipped.status).toBe(200);
        } else {
          const accepted = await postChatAnswer({
            runId: event.runId ?? '',
            questionId: event.questionId ?? '',
            selected: ['Reliability'],
          });
          expect(accepted.status).toBe(200);
        }
        answers++;
      }, { mode: 'edit' });

      expect(answers).toBe(2);
      expect(events.some(event => event.type === 'change.applied')).toBe(true);
      const listing = await listAdrs();
      const created = listing.body.items.find(item => item.title === 'E2E interview decision');
      if (created) {
        const current = await getAdr(created.id);
        await deleteAdr(created.id, current.etag);
      }
    } finally {
      await clearChatHistory();
    }
  });

  test('a run continues after three singular writes and emits change.applied and ui.open events', async () => {
    await seedTarget(MULTI_ALPHA, 'Multi write alpha original', TEST_BODY);
    await seedTarget(MULTI_BETA, 'Multi write beta', TEST_BODY);
    await enableFakeChat();
    try {
      const turn = await postChatTurn('multi-write: write twice and open both surfaces', { mode: 'edit' });
      const events = turn.body ?? [];
      const applied = events.filter(event => event.type === 'change.applied');
      expect(applied.length).toBe(3);
      expect(applied.every(event => event.change?.files?.length === 1)).toBe(true);
      expect(new Set(applied.map(event => event.change?.groupId)).size).toBe(3);

      const opened = events.filter(event => event.type === 'ui.open').map(event => event.uiOpen);
      expect(opened.some(entry => entry?.target === 'changes' && entry.url === '/changes')).toBe(true);
      expect(opened.some(entry => entry?.target === 'search' && (entry.url ?? '').startsWith('/?'))).toBe(true);

      const currentAlpha = await getAdr(MULTI_ALPHA);
      expect(currentAlpha.body.body).toContain('The follow-up note.');
      const currentBeta = await getAdr(MULTI_BETA);
      expect(currentBeta.body.body).toContain('multi-write-alpha');
    } finally {
      await clearChatHistory();
      await deleteIfExists(MULTI_ALPHA);
      await deleteIfExists(MULTI_BETA);
    }
  });

  test('every UI preference round-trips through /api/ui-state and survives a new port', async () => {
    const before = await getUiState();
    expect(before.status).toBe(200);
    const desired: UiStateBody = {
      theme: 'dark',
      language: 'de',
      editorMode: 'markdown',
      editorTab: 'preview',
      chatMode: 'read',
      reviewMode: 'file',
      adrPreviewCollapsed: true,
      searchAnswerCollapsed: true,
      adrTocCollapsed: false,
    };
    try {
      const patched = await patchUiState(desired);
      expect(patched.status).toBe(200);
      expect(patched.body).toMatchObject(desired);

      // A partial PATCH changes only the supplied key.
      const partial = await patchUiState({ editorTab: 'write' });
      expect(partial.status).toBe(200);
      expect(partial.body.editorTab).toBe('write');
      expect(partial.body.theme).toBe('dark');
      expect(partial.body.chatMode).toBe('read');
      await patchUiState({ editorTab: 'preview' });

      // An invalid value is refused before it is written through.
      const invalid = await patchUiState({ theme: 'neon' as never });
      expect(invalid.status).toBe(400);
      expect((await getUiState()).body.theme).toBe('dark');

      // Same project, new dfcli process, new port: the YAML file is the truth.
      const restarted = await startServer({ projectDir: loadState().projectDir });
      try {
        const restartedState = await restarted.api<UiStateBody>('/api/ui-state');
        expect(restartedState.status).toBe(200);
        expect(restartedState.body).toMatchObject({ ...desired, editorTab: 'preview' });
      } finally {
        await restarted.stop();
      }
    } finally {
      await patchUiState(before.body);
    }
  });

  test('semantic search gates on AI, reranks with ratings, and falls back on failure', async () => {
    const server = await startServer();
    try {
      const config = await server.api<ConfigBody>('/api/config');
      expect(config.status).toBe(200);
      const seeded = [
        { id: '44444444-4444-4444-8444-444444444444', title: 'Semantic alpha storage', slug: 'semantic-alpha-storage' },
        { id: '55555555-5555-4555-8555-555555555555', title: 'Semantic beta storage', slug: 'semantic-beta-storage' },
        { id: '66666666-6666-4666-8666-666666666666', title: 'Semantic gamma storage', slug: 'semantic-gamma-storage' },
      ];
      for (const entry of seeded) {
        const created = await server.api('/api/adrs', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(adrPayload({
            id: entry.id,
            title: entry.title,
            status: 'accepted',
            labels: ['Data', 'Technology'],
            body: `## Context\n\n${entry.title}.\n\n## Decision\n\nUse SQLite with WAL mode for embedded storage.\n\n## Consequences\n\nLocal storage.`,
          })),
        });
        expect(created.status).toBe(200);
      }

      // AI off: the endpoint is unavailable.
      const disabled = await server.api<unknown>('/api/ai/search?q=storage');
      expect(disabled.status).toBe(503);

      const updated = await server.api<ConfigBody>('/api/config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'If-Match': config.etag },
        body: JSON.stringify({
          adrDir: config.body.adrDir,
          aiProvider: 'fake',
          templates: config.body.templates ?? [],
          aiEnabled: true,
          aiEmbeddingModel: config.body.aiEmbeddingModel,
          aiChatModel: config.body.aiChatModel,
          aiSummaryModel: config.body.aiSummaryModel,
          aiSearchModel: config.body.aiSearchModel ?? config.body.aiChatModel,
          aiSearchPrompt: 'e2e-rerank-prompt: order the candidates',
          aiSearchAnswerPrompt: 'e2e-answer-prompt: answer from the candidates',
          aiChatSystemPrompt: config.body.aiChatSystemPrompt,
          aiCostCapUsd: config.body.aiCostCapUsd,
          aiRunTimeoutSeconds: config.body.aiRunTimeoutSeconds,
          aiWebSearchProvider: config.body.aiWebSearchProvider,
        }),
      });
      expect(updated.status).toBe(200);

      expect((await server.api('/api/config/ai-key', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ apiKey: 'e2e-fake-key' }),
      })).status).toBe(200);

      const reranked = await server.api<{
        answer?: string;
        hits: { id: string; reference: string; title: string; labels: string[]; rating?: string }[];
        eligibleCount: number;
        statusCounts: Record<string, number>;
      }>('/api/ai/search?q=Which%20storage%20decision%20should%20we%20use%3F');
      expect(reranked.status).toBe(200);
      expect(reranked.body.hits.map(hit => hit.id)).toEqual(seeded.map(entry => entry.id).reverse());
      expect(reranked.body.hits.map(hit => hit.reference)).toEqual(
        seeded.map(entry => `adr://${entry.id}/${entry.slug}.md`).reverse(),
      );
      expect(reranked.body.hits.map(hit => hit.labels)).toEqual(seeded.map(() => ['Data', 'Technology']).reverse());
      expect(reranked.body.answer).toContain('SQLite');
      expect(reranked.body.answer).toContain('[Semantic alpha storage](adr://');
      expect(reranked.body.hits.map(hit => hit.rating)).toEqual(['high', 'medium', 'low']);
      expect(reranked.body.eligibleCount).toBe(3);
      expect(reranked.body.statusCounts.accepted).toBe(3);

      const failingConfig = await server.api<ConfigBody>('/api/config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'If-Match': updated.etag },
        body: JSON.stringify({
          adrDir: config.body.adrDir,
          aiProvider: 'fake',
          templates: config.body.templates ?? [],
          aiEnabled: true,
          aiEmbeddingModel: config.body.aiEmbeddingModel,
          aiChatModel: config.body.aiChatModel,
          aiSummaryModel: config.body.aiSummaryModel,
          aiSearchModel: config.body.aiSearchModel ?? config.body.aiChatModel,
          aiSearchPrompt: 'e2e-rerank-fail',
          aiSearchAnswerPrompt: 'e2e-answer-prompt: answer from the candidates',
          aiChatSystemPrompt: config.body.aiChatSystemPrompt,
          aiCostCapUsd: config.body.aiCostCapUsd,
          aiRunTimeoutSeconds: config.body.aiRunTimeoutSeconds,
          aiWebSearchProvider: config.body.aiWebSearchProvider,
        }),
      });
      expect(failingConfig.status).toBe(200);

      const failed = await server.api<{
        answer?: string;
        hits: { id: string; rating?: string }[];
        fallback?: boolean;
      }>('/api/ai/search?q=storage');
      expect(failed.status).toBe(200);
      expect(failed.body.fallback).toBe(true);
      expect(failed.body.answer ?? '').toBe('');
      expect(failed.body.hits).toHaveLength(3);
      expect(failed.body.hits.every(hit => hit.rating === undefined)).toBe(true);
    } finally {
      await server.stop();
    }
  });

  test('embedding outage falls back to summary search, regenerates summaries per search, and reports RFC 9457 problems', async () => {
    const server = await startServer();
    try {
      const config = await server.api<ConfigBody>('/api/config');
      expect(config.status).toBe(200);
      const seeded = [
        { id: '44444444-4444-4444-8444-444444444444', title: 'Semantic alpha storage', status: 'accepted' },
        { id: '55555555-5555-4555-8555-555555555555', title: 'Semantic beta storage', status: 'accepted' },
        { id: '66666666-6666-4666-8666-666666666666', title: 'Semantic gamma storage', status: 'accepted' },
        { id: '77777777-7777-4777-8777-777777777777', title: 'Semantic proposed storage', status: 'proposed' },
      ];
      for (const entry of seeded) {
        const created = await server.api('/api/adrs', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(adrPayload({
            id: entry.id,
            title: entry.title,
            status: entry.status,
            body: `## Context\n\n${entry.title}.\n\n## Decision\n\nUse SQLite with WAL mode for embedded storage.\n\n## Consequences\n\nLocal storage.`,
          })),
        });
        expect(created.status).toBe(200);
      }

      const updated = await server.api<ConfigBody>('/api/config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'If-Match': config.etag },
        body: JSON.stringify({
          adrDir: config.body.adrDir,
          aiProvider: 'fake',
          templates: config.body.templates ?? [],
          aiEnabled: true,
          aiEmbeddingModel: config.body.aiEmbeddingModel,
          aiChatModel: config.body.aiChatModel,
          aiSummaryModel: config.body.aiSummaryModel,
          aiSearchModel: config.body.aiSearchModel ?? config.body.aiChatModel,
          aiSearchPrompt: 'e2e-embed-rank: order the candidates',
          aiSearchAnswerPrompt: 'e2e-embed-answer: answer from the candidates',
          aiChatSystemPrompt: config.body.aiChatSystemPrompt,
          aiCostCapUsd: config.body.aiCostCapUsd,
          aiRunTimeoutSeconds: config.body.aiRunTimeoutSeconds,
          aiWebSearchProvider: config.body.aiWebSearchProvider,
        }),
      });
      expect(updated.status).toBe(200);

      const acceptedQuery = 'e2e-embed-outage Which storage decision should we use?';
      const fallback = await server.api<{
        answer?: string;
        fallback?: boolean;
        fallbackKind?: string;
        fallbackReason?: string;
        eligibleCount: number;
        statusCounts: Record<string, number>;
        hits: { id: string; rating?: string; title: string }[];
      }>(`/api/ai/search?q=${encodeURIComponent(acceptedQuery)}&status=accepted`);
      expect(fallback.status).toBe(200);
      expect(fallback.body.fallback ?? false).toBe(false);
      expect(fallback.body.fallbackKind).toBe('embeddings');
      expect(fallback.body.fallbackReason).toContain('fake embedding model failed on purpose');
      expect(fallback.body.eligibleCount).toBe(3);
      expect(fallback.body.statusCounts).toEqual({ accepted: 3, proposed: 1 });
      expect(fallback.body.hits.map(hit => hit.id)).toEqual([seeded[2].id, seeded[1].id, seeded[0].id]);
      expect(fallback.body.hits.map(hit => hit.rating)).toEqual(['high', 'medium', 'low']);
      expect(fallback.body.answer).toContain('Semantic alpha storage');
      expect(fallback.body.answer).toContain('](adr://44444444-4444-4444-8444-444444444444/');

      // Missing summaries were generated for the eligible ADRs before
      // selection; the isolated Go test asserts that ineligible ADRs are
      // skipped, since the background sidecar updater may summarize the rest
      // of the corpus concurrently.
      expect(fallback.body.hits).toHaveLength(3);

      // A new search retries embeddings; this fixture only fails the first call.
      const retried = await server.api<{
        fallback?: boolean;
        fallbackKind?: string;
        hits: { id: string; rating?: string }[];
      }>(`/api/ai/search?q=${encodeURIComponent(acceptedQuery)}&status=accepted`);
      expect(retried.status).toBe(200);
      expect(retried.body.fallbackKind ?? '').toBe('');
      expect(retried.body.fallback ?? false).toBe(false);
      expect(retried.body.hits.length).toBeGreaterThan(0);

      // Both paths failing stays a 503 with an RFC 9457 problem type.
      const broken = await fetch(`${server.baseUrl}/api/ai/search?q=${encodeURIComponent('e2e-fallback-broken storage')}`, {
        headers: { Cookie: server.cookie },
      });
      expect(broken.status).toBe(503);
      expect(broken.headers.get('content-type') ?? '').toContain('application/problem+json');
      const problem = await broken.json() as { type?: string; status?: number; detail?: string; title?: string };
      expect(problem.type).toBe('urn:decision-forge:problem:search/llm-fallback-failed');
      expect(problem.status).toBe(503);
      expect(problem.title).toBeTruthy();
      expect(problem.detail).toContain('embeddings failed');
      expect(problem.detail).toContain('summary fallback failed');
    } finally {
      await server.stop();
    }
  });
});

async function deleteIfExists(uuid: string): Promise<void> {
  const current = await getAdr(uuid);
  if (current.status === 200) {
    await deleteAdr(uuid, current.etag);
  }
}

/**
 * External-writer safety contract: CAS status codes, the list shape with
 * diagnostics, and the maintenance surface. Mirrors the governing ADR
 * "external-writer-safe corpus writes".
 */
test.describe('External-writer safety contract', () => {
  const uuids: string[] = [];

  afterAll(async () => {
    for (const uuid of uuids) {
      const current = await getAdr(uuid);
      if (current.status === 200) {
        await deleteAdr(uuid, current.etag);
      }
    }
  });

  test('list returns items, diagnostics, and a generation', async () => {
    const response = await listAdrs();
    expect(response.status).toBe(200);
    expect(Array.isArray(response.body?.items)).toBe(true);
    expect(Array.isArray(response.body?.diagnostics)).toBe(true);
    expect(typeof response.body?.generation).toBe('number');
  });

  test('PUT without If-Match is rejected with 428 and writes nothing', async () => {
    const payload = adrPayload({ title: 'ETag required check' });
    const created = await createAdr(payload);
    expect(created.status).toBe(200);
    uuids.push(payload.id);
    const before = await getAdr(payload.id);

    const response = await apiFetch(`/api/adrs/${payload.id}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ...payload, body: 'changed' }),
    });
    expect(response.status).toBe(428);

    const after = await getAdr(payload.id);
    expect(after.etag).toBe(before.etag);
    expect(after.body.body).toBe(payload.body);
  });

  test('a stale If-Match returns 412 and keeps the current bytes', async () => {
    const payload = adrPayload({ title: 'Stale ETag check' });
    const created = await createAdr(payload);
    expect(created.status).toBe(200);
    uuids.push(payload.id);
    const before = await getAdr(payload.id);

    const stale = '0'.repeat(64);
    const response = await updateAdr(payload.id, { ...payload, body: 'overwritten?' }, stale);
    expect(response.status).toBe(412);

    const after = await getAdr(payload.id);
    expect(after.etag).toBe(before.etag);
    expect(after.body.body).toBe(payload.body);
  });

  test('a duplicate UUID is a 409 and does not touch the corpus', async () => {
    const payload = adrPayload({ title: 'Duplicate UUID source' });
    const created = await createAdr(payload);
    expect(created.status).toBe(200);
    uuids.push(payload.id);

    const duplicate = await createAdr({ ...payload, title: 'Duplicate UUID copy' });
    expect(duplicate.status).toBe(409);
  });

  test('maintenance status lists the shared scopes', async () => {
    const response = await apiFetch<{ scopes: { scope: string }[] }>('/api/maintenance/status');
    expect(response.status).toBe(200);
    const scopes = (response.body.scopes ?? []).map(entry => entry.scope).sort();
    expect(scopes).toEqual(['cache', 'chat-state', 'orphans']);
  });

  test('cleanup needs confirmation for a destructive run', async () => {
    const unconfirmed = await apiFetch('/api/maintenance/cleanup', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ scopes: ['cache'], dryRun: false, confirm: false }),
    });
    expect(unconfirmed.status).toBe(409);

    const dryRun = await apiFetch('/api/maintenance/cleanup', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ scopes: ['cache'], dryRun: true, confirm: false }),
    });
    expect(dryRun.status).toBe(200);
  });

  test('cleanup rejects a cross-site origin', async () => {
    const response = await apiFetch('/api/maintenance/cleanup', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Origin: 'https://evil.example' },
      body: JSON.stringify({ scopes: ['cache'], dryRun: true }),
    });
    expect(response.status).toBe(403);
  });

  test('a title change keeps the filename, lint reports it, and the fix renames', async () => {
    const seed = adrPayload({ title: 'Fixer rename target' });
    expect((await createAdr(seed)).status).toBe(200);

    const current = await getAdr(seed.id);
    const retitled = await updateAdr(seed.id, { ...seed, title: 'Fixer renamed target' }, current.etag);
    expect(retitled.status).toBe(200);

    const config = await getConfig();
    const adrDir = path.join(loadState().projectDir, config.body.adrDir);
    expect(readdirSync(adrDir).some(name => name.startsWith('fixer-rename-target_'))).toBe(true);
    expect(readdirSync(adrDir).some(name => name.startsWith('fixer-renamed-target_'))).toBe(false);

    const lint = await getLint();
    expect(lint.status).toBe(200);
    const lintBody = lint.body as { files: { adrUuid: string; findings: { code: string; autoFixable: boolean }[] }[]; fixableCount: number };
    const file = lintBody.files.find(entry => entry.adrUuid === seed.id);
    expect(file?.findings).toEqual(
      expect.arrayContaining([expect.objectContaining({ code: 'filenameTitleMismatch', autoFixable: true })]),
    );
    expect(lintBody.fixableCount).toBeGreaterThan(0);

    const fixed = await fixLint();
    expect(fixed.status).toBe(200);
    expect(readdirSync(adrDir).some(name => name.startsWith('fixer-renamed-target_'))).toBe(true);
    expect(readdirSync(adrDir).some(name => name.startsWith('fixer-rename-target_'))).toBe(false);

    const after = await getLint();
    const afterBody = after.body as { files: { adrUuid: string }[] };
    expect(afterBody.files.some(entry => entry.adrUuid === seed.id)).toBe(false);

    const cleanup = await getAdr(seed.id);
    await deleteAdr(seed.id, cleanup.etag);
  });

  test('a web URL to a corpus ADR is stored relative and returned as adr://', async () => {
    const target = adrPayload({ title: 'Self URL target' });
    expect((await createAdr(target)).status).toBe(200);
    const foreign = 'https://other.example.com/adrs/33333333-3333-4333-8333-333333333333_foreign';
    const source = adrPayload({
      title: 'Self URL source',
      body: `See [target](http://127.0.0.1:59792/adrs/${target.id}_self-url-target) and [foreign](${foreign}).`,
    });
    try {
      const created = await createAdr(source);
      expect(created.status).toBe(200);
      expect(created.body.body).toContain(`[target](adr://${target.id}/self-url-target.md)`);
      expect(created.body.body).toContain(foreign);

      const fetched = await getAdr(source.id);
      expect(fetched.body.body).toContain(`[target](adr://${target.id}/self-url-target.md)`);

      const config = await getConfig();
      const adrDir = path.join(loadState().projectDir, config.body.adrDir);
      const filename = readdirSync(adrDir).find(name => name.endsWith(`_${source.id}.md`));
      expect(filename).toBeTruthy();
      const disk = readFileSync(path.join(adrDir, filename as string), 'utf8');
      expect(disk).toContain(`self-url-target_${target.id}.md`);
      expect(disk).not.toContain('http://127.0.0.1:59792');
      expect(disk).toContain(foreign);
    } finally {
      const current = await getAdr(source.id);
      if (current.status === 200) {
        await deleteAdr(source.id, current.etag);
      }
      const targetCurrent = await getAdr(target.id);
      if (targetCurrent.status === 200) {
        await deleteAdr(target.id, targetCurrent.etag);
      }
    }
  });

  test('lint reports a stored web ADR URL and the fix rewrites it', async () => {
    const target = adrPayload({ title: 'Lint self URL target' });
    expect((await createAdr(target)).status).toBe(200);
    const source = adrPayload({ title: 'Lint self URL source', body: 'See [target](missing-target.md).' });
    expect((await createAdr(source)).status).toBe(200);
    try {
      const config = await getConfig();
      const adrDir = path.join(loadState().projectDir, config.body.adrDir);
      const filename = readdirSync(adrDir).find(name => name.endsWith(`_${source.id}.md`));
      expect(filename).toBeTruthy();
      const filePath = path.join(adrDir, filename as string);
      const selfUrl = `http://127.0.0.1:59792/adrs/${target.id}_lint-self-url-target`;
      const seeded = readFileSync(filePath, 'utf8').replace('missing-target.md', selfUrl);
      writeFileSync(filePath, seeded);

      const lint = await getLint();
      expect(lint.status).toBe(200);
      const lintBody = lint.body as { files: { adrUuid: string; findings: { code: string; autoFixable: boolean }[] }[] };
      const file = lintBody.files.find(entry => entry.adrUuid === source.id);
      expect(file?.findings).toEqual(
        expect.arrayContaining([expect.objectContaining({ code: 'bodyLinkUsesHttpAdrUrl', autoFixable: true })]),
      );

      const fixed = await fixLint();
      expect(fixed.status).toBe(200);
      const after = readFileSync(filePath, 'utf8');
      expect(after).toContain(`lint-self-url-target_${target.id}.md`);
      expect(after).not.toContain(selfUrl);

      const clean = await getLint();
      const cleanBody = clean.body as { files: { adrUuid: string }[] };
      expect(cleanBody.files.some(entry => entry.adrUuid === source.id)).toBe(false);
    } finally {
      const current = await getAdr(source.id);
      if (current.status === 200) {
        await deleteAdr(source.id, current.etag);
      }
      const targetCurrent = await getAdr(target.id);
      if (targetCurrent.status === 200) {
        await deleteAdr(target.id, targetCurrent.etag);
      }
    }
  });

  test('a filename UUID mismatch blocks the fixer with 409', async () => {
    const config = await getConfig();
    const adrDir = path.join(loadState().projectDir, config.body.adrDir);
    const filename = 'guard-mismatch_99999999-9999-4999-8999-999999999999.md';
    const filePath = path.join(adrDir, filename);
    const copied = readFileSync(path.join(adrDir, readdirSync(adrDir).find(name => name.endsWith('.md')) as string), 'utf8');
    const copiedID = /^id:\s*["']?([0-9a-fA-F-]{36})["']?\s*$/m.exec(copied)?.[1] ?? '';
    writeFileSync(filePath, copied);
    try {
      const fixed = await fixLint();
      expect(fixed.status).toBe(409);
      expect(fixed.text).toContain('identity');
    } finally {
      // Remove the damaged file directly so the rest of the suite is unaffected.
      const { unlinkSync } = await import('node:fs');
      unlinkSync(filePath);
      // The repository trusts its invalidated in-memory snapshot; wait for the
      // watcher to apply the external removal before asserting on the corpus.
      await expect
        .poll(async () => {
          const listing = await listAdrs();
          return (listing.body?.items ?? []).filter(item => item.id === copiedID).length;
        }, { timeout: 5000 })
        .toBe(1);
    }
  });

  test('linked corpus, template, and attachment entries are refused without reading outside', async () => {
    const server = await startServer();
    const outside = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-outside-'));
    try {
      const configResponse = await server.api<ConfigBody>('/api/config');
      expect(configResponse.status).toBe(200);
      expect(configResponse.body as unknown as Record<string, unknown>).not.toHaveProperty('allowLinkedAdrDir');
      const adrDir = path.join(server.projectDir, configResponse.body.adrDir);
      const secret = 'OUTSIDE-LINK-SECRET';
      const outsideFile = path.join(outside, 'secret.md');
      writeFileSync(outsideFile, secret);

      const adrId = 'aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee';
      writeFileSync(
        path.join(adrDir, `linked-target_${adrId}.md`),
        `---\nid: ${adrId}\nstatus: accepted\ndate: 2026-01-01\n---\n\n# Linked Target\n\nBody.\n`,
      );
      mkdirSync(path.join(adrDir, 'attachments'), { recursive: true });
      linkDirectoryForLinkTest(outside, path.join(adrDir, 'attachments', adrId));
      const attachment = await server.api<Record<string, unknown>>(
        `/api/adrs/${adrId}/attachments/secret.md`,
      );
      expect(attachment.status).toBeGreaterThanOrEqual(400);
      expect(attachment.status).toBeLessThan(500);
      expect(attachment.text).not.toContain(secret);

      const linkedCorpusFile = path.join(adrDir, 'linked-entry_bbbbbbbb-cccc-4ddd-8eee-ffffffffffff.md');
      let linkedFileCreated = false;
      try {
        symlinkSync(outsideFile, linkedCorpusFile);
        linkedFileCreated = true;
      } catch (error: unknown) {
        if (process.platform !== 'win32') {
          throw error;
        }
      }
      if (linkedFileCreated) {
        const linkedRead = await server.api(`/api/adrs/bbbbbbbb-cccc-4ddd-8eee-ffffffffffff`);
        expect(linkedRead.status).toBe(404);
        expect(linkedRead.text).not.toContain(secret);
        // External filesystem changes reach the trusted snapshot through the
        // watcher; wait for the symlink diagnostic to be applied.
        await expect
          .poll(async () => {
            const response = await server.api<AdrListBody>('/api/adrs');
            return response.status === 200 && response.body.diagnostics.some(item => item.kind === 'symlink');
          }, { timeout: 5000 })
          .toBe(true);
        const listed = await server.api<AdrListBody>('/api/adrs');
        expect(listed.status).toBe(200);
        expect(listed.body.diagnostics.some(item => item.kind === 'symlink')).toBe(true);
        expect(listed.text).not.toContain(secret);
      }

      linkDirectoryForLinkTest(outside, path.join(adrDir, 'linked-templates'));
      writeFileSync(
        path.join(server.projectDir, '.decision-forge', 'config.yml'),
        'version: 1\nadr_dir: docs/adr\ntemplates:\n  - name: Default ADR template\n    path: templates/adr-template.md\n  - name: Linked template\n    path: linked-templates/secret.md\n',
      );
      const linkedConfig = await server.api('/api/config');
      expect(linkedConfig.status).toBe(422);
      expect(linkedConfig.text).not.toContain(secret);
    } finally {
      await server.stop();
      rmSync(outside, { recursive: true, force: true });
    }
  });
});
