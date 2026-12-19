import { expect, test } from '@playwright/test';
import { adrPayload, type ConfigBody } from '../helpers/api';
import { t } from '../helpers/i18n';
import { startServer, type ScratchServer } from '../helpers/server';
import { gotoServer, searchPage } from '../helpers/ui';

/**
 * The main ADR view is the search view: keyword mode is always available and,
 * with AI and a key configured, an explicit AI mode runs semantic search in
 * place (Enter or the switch, never typing alone). `/search` no longer exists.
 * A dedicated throwaway project keeps the candidate set deterministic.
 */
test.describe.serial('web search', () => {
  const ALPHA = '44444444-4444-4444-8444-444444444444';
  const BETA = '55555555-5555-4555-8555-555555555555';
  const GAMMA = '66666666-6666-4666-8666-666666666666';

  async function seedCorpus(server: ScratchServer): Promise<void> {
    for (const entry of [
      { id: ALPHA, title: 'Alpha storage decision' },
      { id: BETA, title: 'Beta storage decision' },
      { id: GAMMA, title: 'Gamma storage decision' },
    ]) {
      const created = await server.api('/api/adrs', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(adrPayload({
          id: entry.id,
          title: entry.title,
          status: 'accepted',
          body: `## Context\n\n${entry.title}.\n\n## Decision\n\nUse SQLite with WAL mode for embedded storage.\n\n## Consequences\n\nLocal storage.`,
        })),
      });
      expect(created.status).toBe(200);
    }
  }

  async function setAi(
    server: ScratchServer,
    enabled: boolean,
    rerankPrompt = 'e2e-rerank-prompt: order the candidates',
  ): Promise<void> {
    const config = await server.api<ConfigBody>('/api/config');
    expect(config.status).toBe(200);
    const updated = await server.api<ConfigBody>('/api/config', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json', 'If-Match': config.etag },
      body: JSON.stringify({
        adrDir: config.body.adrDir,
        aiProvider: 'fake',
        templates: config.body.templates ?? [],
        aiEnabled: enabled,
        aiEmbeddingModel: config.body.aiEmbeddingModel,
        aiChatModel: config.body.aiChatModel,
        aiSummaryModel: config.body.aiSummaryModel,
        aiSearchModel: config.body.aiSearchModel ?? config.body.aiChatModel,
        aiSearchPrompt: rerankPrompt,
        aiSearchAnswerPrompt: 'e2e-answer-prompt: answer from the candidates',
        aiChatSystemPrompt: config.body.aiChatSystemPrompt,
        aiCostCapUsd: config.body.aiCostCapUsd,
        aiRunTimeoutSeconds: config.body.aiRunTimeoutSeconds,
        aiWebSearchProvider: config.body.aiWebSearchProvider,
      }),
    });
    expect(updated.status).toBe(200);
    if (enabled) {
      expect((await server.api('/api/config/ai-key', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ apiKey: 'e2e-fake-key' }),
      })).status).toBe(200);
    }
  }

  test('keyword search always works and AI mode stays hidden without AI', async ({ page }) => {
    const server = await startServer();
    try {
      await seedCorpus(server);
      await gotoServer(page, server, '/');
      await expect(searchPage.root(page)).toBeVisible();
      await expect(searchPage.keywordMode(page)).toHaveCount(0);
      await expect(searchPage.aiMode(page)).toHaveCount(0);

      await searchPage.input(page).fill('gamma');
      await expect(searchPage.resultRows(page)).toHaveCount(1);
      await expect(searchPage.hit(page, 'Gamma storage decision')).toBeVisible();
      await expect(searchPage.hit(page, 'Alpha storage decision')).toHaveCount(0);
    } finally {
      await server.stop();
    }
  });

  test('the main list search switches to AI in place', async ({ page }) => {
    const server = await startServer();
    try {
      await seedCorpus(server);
      await setAi(server, true);
      await gotoServer(page, server, '/');
      await searchPage.input(page).fill('Which storage decision should we use?');
      const ai = searchPage.aiMode(page);
      await expect(ai).toBeVisible();
      await expect(searchPage.keywordMode(page)).toHaveAttribute('aria-pressed', 'true');

      await ai.click();
      await expect(page).toHaveURL(/mode=semantic/);
      await expect(searchPage.aiMode(page)).toHaveAttribute('aria-pressed', 'true');
      await expect(searchPage.answer(page)).toBeVisible({ timeout: 20_000 });
      await expect(searchPage.resultRows(page)).toHaveCount(3);
    } finally {
      await server.stop();
    }
  });

  test('AI mode reranks with a grounded answer and match chips', async ({ page }) => {
    const server = await startServer();
    try {
      await seedCorpus(server);
      await setAi(server, true);
      await gotoServer(page, server, '/');
      await searchPage.aiMode(page).click();
      await expect(searchPage.aiMode(page)).toHaveAttribute('aria-pressed', 'true');

      // Typing alone does not trigger the semantic call.
      await searchPage.input(page).fill('Which storage decision should we use?');
      await page.waitForTimeout(700);
      await expect(searchPage.answer(page)).toHaveCount(0);

      await searchPage.input(page).press('Enter');
      await expect(searchPage.answer(page)).toBeVisible({ timeout: 20_000 });
      await expect(searchPage.answer(page)).toContainText('SQLite with WAL mode');
      await expect(searchPage.answer(page).locator('a[href^="/adrs/"]')).toContainText('Alpha storage decision');
      await expect(searchPage.answerGrounded(page)).toContainText(t('search.answerGrounded'));
      // The answer scrolls with the results instead of sitting above the scroll area.
      await expect(page.locator('.list-body [data-testid="search-answer"]')).toBeVisible();

      // The answer card collapses and the choice survives a reload.
      await searchPage.answer(page).getByTestId('ai-answer-toggle').click();
      await expect(searchPage.answer(page).locator('.answer-body')).toHaveCount(0);
      await page.reload();
      await expect(searchPage.answer(page)).toBeVisible({ timeout: 20_000 });
      await expect(searchPage.answer(page).locator('.answer-body')).toHaveCount(0);
      await searchPage.answer(page).getByTestId('ai-answer-toggle').click();
      await expect(searchPage.answer(page).locator('.answer-body')).toBeVisible();

      // Model order wins over cosine order, and every hit carries a
      // qualitative chip instead of a cosine percentage.
      const titles = await searchPage.resultRows(page).locator('a.row-link').allTextContents();
      expect(titles).toEqual(['Gamma storage decision', 'Beta storage decision', 'Alpha storage decision']);
      await expect(searchPage.matchChip(searchPage.hit(page, 'Gamma storage decision'), 'strong')).toBeVisible();
      await expect(searchPage.matchChip(searchPage.hit(page, 'Beta storage decision'), 'possible')).toBeVisible();
      await expect(searchPage.matchChip(searchPage.hit(page, 'Alpha storage decision'), 'weak')).toBeVisible();
      await expect(searchPage.resultRows(page)).toHaveCount(3);
      const rowText = (await searchPage.resultRows(page).allTextContents()).join(' ');
      expect(rowText).not.toContain('%');
    } finally {
      await server.stop();
    }
  });

  test('status chips show corpus counts and refilter AI results', async ({ page }) => {
    const server = await startServer();
    try {
      await seedCorpus(server);
      await setAi(server, true);
      await gotoServer(page, server, '/');
      await searchPage.aiMode(page).click();
      await searchPage.input(page).fill('Which storage decision should we use?');
      await searchPage.input(page).press('Enter');
      await expect(searchPage.resultRows(page)).toHaveCount(3, { timeout: 20_000 });

      await searchPage.openFilters(page);
      const acceptedChip = page.locator('.status-chip', { hasText: t('adr.status.accepted') });
      const proposedChip = page.locator('.status-chip', { hasText: t('adr.status.proposed') });
      await expect(acceptedChip).toContainText('(3)');
      await expect(proposedChip).toContainText('(0)');
      await expect(acceptedChip).toHaveAttribute('aria-pressed', 'true');
      // Filter chips use the same filled status palette as the list tags.
      await expect(acceptedChip).toHaveAttribute('style', /--df-pill-bg/);

      await acceptedChip.click();
      await expect(searchPage.resultRows(page)).toHaveCount(0, { timeout: 20_000 });
      await expect(searchPage.empty(page)).toBeVisible();
      await expect(acceptedChip).toContainText('(3)');

      await acceptedChip.click();
      await expect(searchPage.resultRows(page)).toHaveCount(3, { timeout: 20_000 });
      await expect(acceptedChip).toHaveAttribute('aria-pressed', 'true');

      // Clearing returns to the complete keyword list and drops the match column.
      await page.getByTestId('search-clear').click();
      await expect(page).not.toHaveURL(/mode=semantic/);
      await expect(searchPage.resultRows(page)).toHaveCount(3);
      await expect(page.locator('th', { hasText: t('search.match.column') })).toHaveCount(0);
      await expect(page.getByTestId('search-clear')).toHaveCount(0);
    } finally {
      await server.stop();
    }
  });

  test('one submit issues exactly one semantic request', async ({ page }) => {
    const server = await startServer();
    try {
      await seedCorpus(server);
      await setAi(server, true);
      await gotoServer(page, server, '/');
      let count = 0;
      await page.route('**/api/ai/search**', async route => {
        count += 1;
        await new Promise(resolve => setTimeout(resolve, 600));
        await route.continue();
      });
      await searchPage.aiMode(page).click();
      await searchPage.input(page).fill('Which storage decision should we use?');
      await searchPage.input(page).press('Enter');
      await expect(searchPage.resultRows(page)).toHaveCount(3, { timeout: 20_000 });

      await page.waitForTimeout(1_000);
      expect(count).toBe(1);
      await expect(searchPage.notice(page)).toHaveCount(0);
    } finally {
      await server.stop();
    }
  });

  test('a failed semantic search falls back to keyword results with a notice', async ({ page }) => {
    const server = await startServer();
    try {
      await seedCorpus(server);
      await setAi(server, true, 'e2e-rerank-fail');
      await gotoServer(page, server, '/?q=storage&mode=semantic');
      await expect(searchPage.root(page)).toBeVisible();
      await expect(searchPage.notice(page)).toBeVisible({ timeout: 20_000 });
      await expect(searchPage.notice(page)).toContainText(t('search.aiUnavailable'));

      await expect(searchPage.resultRows(page)).toHaveCount(3);
      await expect(searchPage.hit(page, 'Alpha storage decision')).toBeVisible();
      await expect(searchPage.answer(page)).toHaveCount(0);

      await searchPage.dismissNotice(page).click();
      await expect(searchPage.notice(page)).toHaveCount(0);
      await searchPage.keywordMode(page).click();
      await searchPage.input(page).fill('beta');
      await expect(searchPage.hit(page, 'Beta storage decision')).toBeVisible();
    } finally {
      await server.stop();
    }
  });

  test('embedding outage falls back to AI summaries, shows a notice, and retries embeddings on the next search', async ({ page }) => {
    const server = await startServer();
    try {
      await seedCorpus(server);
      await setAi(server, true);
      await gotoServer(page, server, '/');
      await searchPage.aiMode(page).click();
      const query = 'e2e-embed-outage Which storage decision should we use?';
      await searchPage.input(page).fill(query);
      const firstResponse = page.waitForResponse(response => response.url().includes('/api/ai/search') && response.request().method() === 'GET');
      await searchPage.input(page).press('Enter');
      const first = await firstResponse;
      expect(first.status()).toBe(200);
      expect((await first.json() as { fallbackKind?: string }).fallbackKind).toBe('embeddings');

      await expect(searchPage.notice(page)).toBeVisible({ timeout: 20_000 });
      await expect(searchPage.notice(page)).toContainText(t('search.aiEmbeddingFallback'));
      await expect(searchPage.resultRows(page)).toHaveCount(3);
      await expect(searchPage.answer(page)).toBeVisible();
      await expect(searchPage.hit(page, 'Gamma storage decision')).toBeVisible();
      expect((await searchPage.resultRows(page).allTextContents()).join(' ')).not.toContain('%');

      const secondResponse = page.waitForResponse(response => response.url().includes('/api/ai/search') && response.request().method() === 'GET');
      await searchPage.input(page).press('Enter');
      const second = await secondResponse;
      expect(second.status()).toBe(200);
      const secondBody = await second.json() as { fallback?: boolean; fallbackKind?: string };
      expect(secondBody.fallback ?? false).toBe(false);
      expect(secondBody.fallbackKind ?? '').toBe('');
      await expect(searchPage.notice(page)).toHaveCount(0);
      await expect(searchPage.resultRows(page)).toHaveCount(3, { timeout: 20_000 });
    } finally {
      await server.stop();
    }
  });

  test('shows a skeleton instead of the empty state while AI search runs', async ({ page }) => {
    const server = await startServer();
    try {
      await seedCorpus(server);
      await setAi(server, true);
      await gotoServer(page, server, '/');
      await page.route('**/api/ai/search**', async route => {
        await new Promise(resolve => setTimeout(resolve, 900));
        await route.continue();
      });
      await searchPage.aiMode(page).click();
      await searchPage.input(page).fill('Which storage decision should we use?');
      await searchPage.input(page).press('Enter');
      await expect(page.locator('.skeleton-rows')).toBeVisible();
      await expect(page.getByText(t('adr.list.emptyTitle'))).toHaveCount(0);
      await expect(searchPage.resultRows(page)).toHaveCount(3, { timeout: 20_000 });
    } finally {
      await server.stop();
    }
  });

  test('the search field keeps focus after the debounced keyword update', async ({ page }) => {
    const server = await startServer();
    try {
      await seedCorpus(server);
      await gotoServer(page, server, '/');
      const input = searchPage.input(page);
      await input.click();
      await input.fill('gamma');
      await expect(searchPage.resultRows(page)).toHaveCount(1);
      await expect(input).toBeFocused();
      await input.press('End');
      await input.type(' decision');
      await expect(input).toHaveValue('gamma decision');
      await page.waitForTimeout(800);
      await expect(input).toBeFocused();
    } finally {
      await server.stop();
    }
  });
});
