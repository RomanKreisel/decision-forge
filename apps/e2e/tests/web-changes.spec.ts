import { afterAll, beforeAll, expect, test } from '@playwright/test';
import {
  adrPayload,
  clearChatHistory,
  createAdr,
  deleteAdr,
  deleteAiKey,
  getAdr,
  getChange,
  getConfig,
  listChanges,
  postChatTurn,
  setAiKey,
  updateConfig,
  type ConfigBody,
} from '../helpers/api';
import { t } from '../helpers/i18n';
import { changesPage, dialog, gotoApp } from '../helpers/ui';

/**
 * The `/changes` surface reviews writes the agent already applied: one file
 * per change set, one inline block diff per pending hunk, and keep/revert next
 * to the change. There is no apply step and no per-iteration column.
 */
test.describe.serial('web changes', () => {
  const FIRST = '11111111-1111-4111-8111-111111111111';
  const SECOND = '22222222-2222-4222-8222-222222222222';
  const CREATED = '33333333-3333-4333-8333-333333333333';
  const BLOCK_TARGET = '99999999-9999-4999-8999-999999999999';
  const NON_OVERLAP_TARGET = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa';
  let originalConfig: ConfigBody | null = null;

  beforeAll(async () => {
    originalConfig = (await getConfig()).body;
  });

  afterAll(async () => {
    await clearChatHistory();
    await deleteAiKey();
    if (originalConfig !== null) {
      const current = await getConfig();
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
        current.etag,
      );
    }
  });

  async function enableFakeChat(): Promise<void> {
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
    await setAiKey('e2e-fake-key');
  }

  async function seed(uuid: string, title: string, body: string): Promise<void> {
    const current = await getAdr(uuid);
    if (current.status === 200) {
      await deleteAdr(uuid, current.etag);
    }
    const created = await createAdr(
      adrPayload({ id: uuid, title, status: 'accepted', body }),
    );
    expect(created.status).toBe(200);
  }

  function recordIdForAdr(group: { records: { id: string; adrUuid?: string }[] }, uuid: string): string {
    const record = group.records.find(entry => entry.adrUuid === uuid);
    expect(record?.id).toBeTruthy();
    return record!.id;
  }

  test('lists one file per change set with word-highlighted block diffs', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await seed(FIRST, 'Review storage decision', '## Context\n\nReview context.\n\n## Decision\n\nReview decision.\n\n## Consequences\n\nReview consequences.');
    await seed(SECOND, 'Review API decision', '## Context\n\nAPI context.\n\n## Decision\n\nAPI decision.\n\n## Consequences\n\nAPI consequences.');
    const existing = await getAdr(CREATED);
    if (existing.status === 200) {
      await deleteAdr(CREATED, existing.etag);
    }
    try {
      const turn = await postChatTurn('reviewset: go', { mode: 'edit' });
      const applied = (turn.body ?? []).find(event => event.type === 'change.applied');
      expect(applied?.change?.groupId).toBeTruthy();
      const list = await listChanges();
      const group = (list.body.groups ?? []).find(entry => entry.id === applied?.change?.groupId);
      expect(group).toBeTruthy();
      const recordId = recordIdForAdr(group as { records: { id: string; adrUuid?: string }[] }, FIRST);

      // Deep links select the file directly; the rail lists files, not tool
      // calls or iterations.
      await gotoApp(page, `/changes?change=${recordId}`);
      await expect(changesPage.root(page)).toBeVisible();
      await expect(changesPage.files(page)).toHaveCount((list.body.groups ?? []).flatMap(entry => entry.records).length);
      await expect(changesPage.file(page, 'Review retitled storage')).toBeVisible();

      // The inline block diff shows both sides, two context lines, and the
      // changed words highlighted.
      const diff = changesPage.blockDiff(page, 0);
      await expect(diff).toBeVisible();
      await expect(diff.locator('[data-kind="change"], [data-kind="add"], [data-kind="del"]').first()).toBeVisible();
      await expect(diff.locator('.word-ins').first()).toBeVisible();
      await expect(diff.locator('.word-del').first()).toBeVisible();
      await expect(diff.locator('.context').first()).toBeVisible();

      // The whole-file toggle replaces the block diffs with the full document,
      // still highlighting removed/added words, and the choice persists.
      await page.getByTestId('changes-show-whole-file').click();
      const whole = page.getByTestId('changes-whole-file');
      await expect(whole).toContainText('retitled');
      await expect(whole.locator('.word-del').first()).toBeVisible();
      await expect(whole.locator('.word-ins').first()).toBeVisible();
      await page.reload();
      await expect(whole).toBeVisible();
      await page.getByTestId('changes-show-whole-file').click();
      await expect(diff).toBeVisible();
    } finally {
      await clearChatHistory();
      for (const uuid of [FIRST, SECOND, CREATED]) {
        const current = await getAdr(uuid);
        if (current.status === 200) {
          await deleteAdr(uuid, current.etag);
        }
      }
    }
  });

  test('keeps one block and reverts another inside the same change', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await seed(
      BLOCK_TARGET,
      'Block target',
      '## Context\n\nOriginal block context.\n\n## Decision\n\nStable decision.\n\n## Consequences\n\nOriginal block consequences.',
    );
    try {
      const turn = await postChatTurn('change-blocks: change two sections', { mode: 'edit' });
      const recordId = (turn.body ?? []).find(event => event.type === 'change.applied')?.change?.files?.[0]?.id;
      expect(recordId).toBeTruthy();
      await gotoApp(page, `/changes?change=${recordId as string}`);
      await expect(changesPage.root(page)).toBeVisible();
      await expect(changesPage.blocks(page)).toHaveCount(2);

      // Keep the first block; it leaves the set immediately.
      await changesPage.keepBlock(changesPage.block(page, 0)).click();
      await expect(changesPage.blocks(page)).toHaveCount(1);
      await expect
        .poll(async () => (await getChange(recordId as string)).body.blocks.some(block => block.state === 'kept'))
        .toBe(false);
      expect((await getAdr(BLOCK_TARGET)).body.body).toContain('Block one changed');

      // Reverting the remaining block writes the file back to the kept state;
      // the fully decided change set disappears.
      await changesPage.revertBlock(changesPage.block(page, 0)).click();
      await expect
        .poll(async () => (await getAdr(BLOCK_TARGET)).body.body)
        .not.toContain('Block two changed');
      expect((await getAdr(BLOCK_TARGET)).body.body).toContain('Block one changed');
      expect((await getChange(recordId as string)).status).toBe(404);
      await expect(changesPage.blocks(page)).toHaveCount(0);
    } finally {
      await clearChatHistory();
      const current = await getAdr(BLOCK_TARGET);
      if (current.status === 200) {
        await deleteAdr(BLOCK_TARGET, current.etag);
      }
    }
  });

  test('whole-file revert updates the group rail state', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await seed(FIRST, 'Review storage decision', '## Context\n\nReview context.\n\n## Decision\n\nReview decision.\n\n## Consequences\n\nReview consequences.');
    try {
      const turn = await postChatTurn('edit: rework the decision body of the target ADR', { mode: 'edit' });
      const recordId = (turn.body ?? []).find(event => event.type === 'change.applied')?.change?.files?.[0]?.id;
      expect(recordId).toBeTruthy();
      await gotoApp(page, `/changes?change=${recordId as string}`);
      await expect(changesPage.root(page)).toBeVisible();

      await expect(changesPage.restore(page)).toBeVisible();
      await changesPage.restore(page).click();
      await changesPage.confirm(page).click();
      await expect.poll(async () => (await getAdr(FIRST)).body.body).toContain('Review context.');
      // The fully reverted change set disappears; only the content remains.
      await expect.poll(async () => (await getChange(recordId as string)).status).toBe(404);
    } finally {
      await clearChatHistory();
      const current = await getAdr(FIRST);
      if (current.status === 200) {
        await deleteAdr(FIRST, current.etag);
      }
    }
  });

  test('revert all undecided changes restores the file and removes the change set', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await seed(
      NON_OVERLAP_TARGET,
      'Older newer target',
      '## Context\n\nOriginal context.\n\n## Decision\n\nOriginal decision.\n\n## Consequences\n\nOriginal consequences.',
    );
    try {
      let older = await postChatTurn('older-change: update the context', { mode: 'edit' });
      if (older.status === 409) {
        await new Promise(resolve => setTimeout(resolve, 500));
        older = await postChatTurn('older-change: update the context', { mode: 'edit' });
      }
      expect(older.status, JSON.stringify(older.body)).toBe(200);
      const olderId = (older.body ?? []).find(event => event.type === 'change.applied')?.change?.files?.[0]?.id;
      let newer = await postChatTurn('newer-change: append later notes', { mode: 'edit' });
      if (newer.status === 409) {
        await new Promise(resolve => setTimeout(resolve, 500));
        newer = await postChatTurn('newer-change: append later notes', { mode: 'edit' });
      }
      expect(newer.status, JSON.stringify(newer.body)).toBe(200);
      const newerId = (newer.body ?? []).find(event => event.type === 'change.applied')?.change?.files?.[0]?.id;
      expect(olderId).toBeTruthy();
      expect(newerId).toBeTruthy();
      // Both writes fold into one change set per file; the older record is gone.
      expect((await getChange(olderId as string)).status).toBe(404);

      await gotoApp(page, `/changes?change=${newerId as string}`);
      await expect(changesPage.root(page)).toBeVisible();
      await changesPage.restore(page).click();

      const confirm = dialog(page);
      await expect(confirm).toBeVisible();
      await expect(confirm).toContainText(t('changes.revertAllPendingTitle'));
      const detail = await getChange(newerId as string);
      await expect(confirm).toContainText(detail.body.path);
      await changesPage.confirm(page).click();

      await expect
        .poll(async () => (await getAdr(NON_OVERLAP_TARGET)).body.body)
        .toContain('Original context.');
      expect((await getAdr(NON_OVERLAP_TARGET)).body.body).not.toContain('Newer marker.');
      await expect(changesPage.restore(page)).toHaveCount(0);
    } finally {
      await clearChatHistory();
      const current = await getAdr(NON_OVERLAP_TARGET);
      if (current.status === 200) {
        await deleteAdr(NON_OVERLAP_TARGET, current.etag);
      }
    }
  });

  test('keeps or reverts every change across files', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await seed(FIRST, 'E2E chat edit target', '## Context\n\nOriginal storage context.\n\n## Decision\n\nOriginal storage decision.\n\n## Consequences\n\nOriginal storage consequences.');
    await seed(SECOND, 'E2E chat second target', '## Context\n\nOriginal API context.\n\n## Decision\n\nOriginal API decision.\n\n## Consequences\n\nOriginal API consequences.');
    try {
      await postChatTurn('bulk-two: retitle and link the decisions', { mode: 'edit' });
      await expect.poll(async () => ((await listChanges()).body.groups ?? []).length).toBe(2);
      await gotoApp(page, '/changes');
      await expect(changesPage.bulkBar(page)).toContainText('2');
      const maxHeight = await page.locator('.file-rail').evaluate(element => getComputedStyle(element).maxHeight);
      expect(maxHeight).toBe('none');

      await changesPage.revertAll(page).click();
      await changesPage.confirmRevertAll(page).click();
      await expect.poll(async () => ((await listChanges()).body.groups ?? []).length).toBe(0);
      await expect.poll(async () => (await getAdr(FIRST)).body.title).toBe('E2E chat edit target');
      await expect.poll(async () => (await getAdr(SECOND)).body.body).not.toContain('the storage decision');

      const again = await postChatTurn('bulk-two: retitle and link the decisions', { mode: 'edit' });
      expect(again.status).toBe(200);
      await expect.poll(async () => ((await listChanges()).body.groups ?? []).length).toBe(2);
      await gotoApp(page, '/changes');
      await expect(changesPage.bulkBar(page)).toContainText('2');
      await changesPage.keepAll(page).click();
      await changesPage.confirmKeepAll(page).click();
      await expect.poll(async () => ((await listChanges()).body.groups ?? []).length).toBe(0);
      await expect.poll(async () => (await getAdr(FIRST)).body.title).toBe('Bulk keep revert storage');
      await expect.poll(async () => (await getAdr(SECOND)).body.body).toContain('the storage decision');
    } finally {
      await clearChatHistory();
      for (const uuid of [FIRST, SECOND]) {
        const current = await getAdr(uuid);
        if (current.status === 200) {
          await deleteAdr(uuid, current.etag);
        }
      }
    }
  });

  test('deleting an ADR records a full removal and undo restores it', async ({ page }) => {
    const DELETED = 'dddddddd-dddd-4ddd-8ddd-dddddddddddd';
    await enableFakeChat();
    await clearChatHistory();
    await seed(
      DELETED,
      'Obsolete decision',
      '## Context\n\nObsolete context.\n\n## Decision\n\nObsolete decision.\n\n## Consequences\n\nObsolete consequences.',
    );
    try {
      const turn = await postChatTurn('delete-adr: remove the obsolete decision', { mode: 'edit' });
      expect(turn.status, JSON.stringify(turn.body)).toBe(200);
      const recordId = (turn.body ?? []).find(event => event.type === 'change.applied')?.change?.files?.[0]?.id;
      expect(recordId).toBeTruthy();
      expect((await getAdr(DELETED)).status).toBe(404);

      const detail = await getChange(recordId as string);
      expect(detail.body.operation).toBe('delete');
      expect(detail.body.newContent).toBe('');
      expect(detail.body.oldContent).toContain('Obsolete decision');
      expect(detail.body.diff).toContain('-# Obsolete decision');
      expect(detail.body.removed).toBeGreaterThan(0);

      await gotoApp(page, `/changes?change=${recordId as string}`);
      await expect(changesPage.root(page)).toBeVisible();
      await expect(changesPage.file(page, 'Obsolete decision')).toBeVisible();
      const diff = changesPage.blockDiff(page, 0);
      await expect(diff.locator('[data-kind="del"]').first()).toBeVisible();

      await changesPage.restore(page).click();
      await changesPage.confirm(page).click();
      await expect.poll(async () => (await getAdr(DELETED)).status).toBe(200);
      expect((await getAdr(DELETED)).body.body).toContain('Obsolete context.');
      await expect.poll(async () => (await getChange(recordId as string)).status).toBe(404);
    } finally {
      await clearChatHistory();
      const current = await getAdr(DELETED);
      if (current.status === 200) {
        await deleteAdr(DELETED, current.etag);
      }
    }
  });

  test('a title-adoption merge shows the blocked delete and revert-all restores both', async ({ page }) => {
    const SURVIVOR = '55555555-5555-4555-8555-555555555555';
    const SUCCESSOR = '66666666-6666-4666-8666-666666666666';
    const SURVIVOR_BODY = '## Context\n\nOriginal context.\n\n## Decision\n\nOriginal decision.\n\n## Consequences\n\nOriginal consequences.';
    await enableFakeChat();
    await clearChatHistory();
    await seed(
      SUCCESSOR,
      'Use DuckDB for embedded reporting',
      '## Context\n\nSuccessor context.\n\n## Decision\n\nSuccessor decision.\n\n## Consequences\n\nSuccessor consequences.',
    );
    const existing = await getAdr(SURVIVOR);
    if (existing.status === 200) {
      await deleteAdr(SURVIVOR, existing.etag);
    }
    const created = await createAdr({
      ...adrPayload({ id: SURVIVOR, title: 'Use DuckDB for local reporting', status: 'superseded', body: SURVIVOR_BODY }),
      supersededBy: `adr://${SUCCESSOR}/use-duckdb-for-embedded-reporting.md`,
    });
    expect(created.status).toBe(200);
    try {
      const turn = await postChatTurn('merge-delete: merge the successor then adopt its title', { mode: 'edit' });
      expect(turn.status, JSON.stringify(turn.body)).toBe(200);

      const list = await listChanges();
      const records = (list.body.groups ?? []).flatMap(group => group.records ?? []);
      const deleteRecord = records.find(record => record.operation === 'delete' && record.adrUuid === SUCCESSOR);
      const survivorRecord = records.find(record => record.adrUuid === SURVIVOR);
      expect(deleteRecord).toBeTruthy();
      expect(survivorRecord).toBeTruthy();

      await gotoApp(page, `/changes?change=${deleteRecord!.id}`);
      await expect(changesPage.root(page)).toBeVisible();
      await expect(page.getByTestId(`changes-file-${deleteRecord!.id}`)).toBeVisible();
      await expect(changesPage.reason(page)).toContainText('use duckdb for embedded reporting');

      await page.getByTestId(`changes-file-${survivorRecord!.id}`).click();
      await expect(changesPage.warning(page)).toContainText('supersededBy');

      await changesPage.revertAll(page).click();
      await changesPage.confirmRevertAll(page).click();
      await expect.poll(async () => (await getAdr(SUCCESSOR)).status).toBe(200);
      const restored = await getAdr(SURVIVOR);
      expect(restored.body.title).toBe('Use DuckDB for local reporting');
      expect(restored.body.status).toBe('superseded');
      await expect.poll(async () => (await getChange(deleteRecord!.id)).status).toBe(404);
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
});
