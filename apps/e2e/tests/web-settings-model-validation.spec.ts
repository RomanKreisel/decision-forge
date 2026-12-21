import { readFileSync, writeFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { deleteAiKey, getConfig, setAiKey } from '../helpers/api';
import { t } from '../helpers/i18n';
import { loadState, userSettingsPath } from '../helpers/runtime';
import { expectSnackbar, gotoApp, matSelect, settings } from '../helpers/ui';

/**
 * The Settings page must not persist a model that the selected provider no
 * longer serves. The browser catalog is mocked (see ui.ts), so a saved model
 * outside that catalog is deterministically "retired" for this test.
 */
test.describe.serial('settings model availability', () => {
  function aiSettingsPath(): string {
    return userSettingsPath(loadState().projectDir, 'ai-settings.yml');
  }

  function localAISettings(provider: string, chatModel: string, summaryModel: string): string {
    return [
      'version: 1',
      `ai_provider: ${provider}`,
      'ai_opencode_plan: go',
      'ai_enabled: true',
      'ai_embedding_model: openai/text-embedding-3-small',
      `ai_chat_model: ${chatModel}`,
      `ai_summary_model: ${summaryModel}`,
      'ai_search_model: openai/gpt-6-luna',
      'ai_cost_cap_usd: 0.5',
      'ai_web_search_provider: wikipedia',
      'ai_run_timeout_seconds: 1800',
      '',
    ].join('\n');
  }

  test('loads the new provider catalog before saving a switch', async ({ page }) => {
    await getConfig();
    const aiPath = aiSettingsPath();
    const original = readFileSync(aiPath, 'utf8');
    try {
      writeFileSync(aiPath, localAISettings('opencode', 'gpt-6-luna', 'gpt-6-luna'));
      await setAiKey('e2e-dummy-key', 'opencode');
      await setAiKey('e2e-dummy-key', 'openrouter');

      await gotoApp(page, '/settings');
      await settings.openTab(page, 'personal');
      await expect(page.locator('#aiProvider')).toContainText('OpenCode');

      const stagedProviders: string[] = [];
      await page.route('**/api/ai/models**', async route => {
        const url = new URL(route.request().url());
        const provider = url.searchParams.get('provider');
        if (provider) {
          stagedProviders.push(provider);
        }
        const role = url.searchParams.get('role');
        const models = role === 'embedding'
          ? [{ id: 'openai/text-embedding-3-small', name: 'OpenAI Embedding Small', contextLength: 8192, promptPricePerToken: '0', completionPricePerToken: '0' }]
          : [{ id: 'openai/gpt-6-luna', name: 'OpenAI GPT-6 Luna', contextLength: 1000, promptPricePerToken: '0', completionPricePerToken: '0' }];
        await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(models) });
      });

      await matSelect(page, page.locator('#aiProvider'), 'OpenRouter');
      await expect(page.locator('#aiProvider')).toContainText('OpenRouter');
      await expect.poll(() => stagedProviders).toContain('openrouter');
      expect(stagedProviders).not.toContain('opencode');

      // The rewritten defaults are checked against the new catalog, so the
      // switch can be saved instead of leaving the form stuck.
      await page.locator('.settings-save').click();
      await expectSnackbar(page, t('settings.saved'));
      expect((await getConfig()).body.aiProvider).toBe('openrouter');
    } finally {
      writeFileSync(aiPath, original);
      await deleteAiKey('opencode');
      await deleteAiKey('openrouter');
    }
  });

  test('blocks saving and reveals a retired model in the advanced panel', async ({ page }) => {
    await getConfig(); // ensures the local AI settings file exists
    const aiPath = aiSettingsPath();
    const original = readFileSync(aiPath, 'utf8');
    try {
      writeFileSync(
        aiPath,
        [
          'version: 1',
          'ai_provider: openrouter',
          'ai_opencode_plan: go',
          'ai_enabled: true',
          'ai_embedding_model: openai/text-embedding-3-small',
          'ai_chat_model: openai/gpt-6-luna',
          'ai_summary_model: openai/retired-summary',
          'ai_search_model: openai/gpt-6-luna',
          'ai_cost_cap_usd: 0.5',
          'ai_web_search_provider: wikipedia',
          'ai_run_timeout_seconds: 1800',
          '',
        ].join('\n'),
      );
      await setAiKey('e2e-dummy-key', 'openrouter');

      await gotoApp(page, '/settings');
      await settings.openTab(page, 'personal');
      await expect(page.locator('#aiProvider')).toContainText('OpenRouter');

      // Make the form dirty with a valid personal field; the model error is
      // discovered on save, not while the advanced panel is still collapsed.
      await page.locator('.watcher-enabled-toggle').getByRole('switch').click();
      await expect(page.locator('.advanced-panel')).not.toHaveClass(/mat-expanded/);
      await page.locator('.settings-save').click();

      await expectSnackbar(page, t('settings.modelSelectionBlocked'));
      await expect(page.locator('.advanced-panel')).toHaveClass(/mat-expanded/);
      await expect(page.locator('#summaryModel').locator('xpath=ancestor::mat-form-field')).toHaveClass(/model-invalid/);
      await expect(page.locator('#summaryModel').locator('xpath=ancestor::mat-form-field')).toContainText(
        t('settings.modelNotInCatalog'),
      );
      // The invalid selection was never written.
      expect((await getConfig()).body.aiSummaryModel).toBe('openai/retired-summary');
    } finally {
      writeFileSync(aiPath, original);
      await deleteAiKey('openrouter');
    }
  });
});
