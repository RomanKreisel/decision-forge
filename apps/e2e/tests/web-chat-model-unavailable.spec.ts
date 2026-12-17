import { readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { expect, test } from '@playwright/test';
import { deleteAiKey, getConfig, setAiKey } from '../helpers/api';
import { loadState } from '../helpers/runtime';
import { gotoApp } from '../helpers/ui';

/**
 * A saved chat model can disappear while the project is idle. Opening the chat
 * must then block sending until the user picks a model that exists.
 */
test.describe.serial('chat model availability', () => {
  function aiSettingsPath(): string {
    return path.join(loadState().projectDir, '.decision-forge', 'ai-settings.yml');
  }

  test('requires an available model before sending', async ({ page }) => {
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
          'ai_chat_model: openai/retired-chat',
          'ai_summary_model: openai/gpt-6-luna',
          'ai_search_model: openai/gpt-6-luna',
          'ai_cost_cap_usd: 0.5',
          'ai_web_search_provider: wikipedia',
          'ai_run_timeout_seconds: 1800',
          '',
        ].join('\n'),
      );
      await setAiKey('e2e-dummy-key', 'openrouter');

      await gotoApp(page, '/');
      await page.locator('[data-testid="header-chat"]').click();
      await expect(page.locator('[data-testid="chat-model-required"]')).toBeVisible();
      await expect(page.locator('[data-testid="chat-input"]')).toBeDisabled();
      await expect(page.locator('[data-testid="chat-send"]')).toBeDisabled();
      // The picker opens automatically so the required action is obvious.
      await expect(page.locator('[data-testid="chat-model-panel"]')).toBeVisible();

      await page.locator('[data-testid="chat-model-input"]').click();
      await page.getByRole('option', { name: /GPT-6 Luna/ }).click();
      await expect(page.locator('[data-testid="chat-model-required"]')).toHaveCount(0);
      await expect(page.locator('[data-testid="chat-input"]')).toBeEnabled();
      await expect.poll(async () => (await getConfig()).body.aiChatModel).toBe('openai/gpt-6-luna');
    } finally {
      writeFileSync(aiPath, original);
      await deleteAiKey('openrouter');
    }
  });
});
