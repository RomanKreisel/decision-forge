import { expect, test } from '@playwright/test';
import { clearChatHistory, deleteAiKey, getConfig, setAiKey, updateConfig } from '../helpers/api';
import { tDe } from '../helpers/i18n';
import { gotoApp } from '../helpers/ui';

/**
 * The new-chat welcome must render in the user's language. The SPA detects the
 * language from the browser locale, so this focused spec pins German and
 * checks the greeting plus a capability line against the German catalog.
 */
test.use({ locale: 'de-DE' });

test('the new-chat welcome is German', async ({ page }) => {
  const original = await getConfig();
  try {
    await updateConfig(
      {
        adrDir: original.body.adrDir,
        aiProvider: 'fake',
        templates: original.body.templates ?? [],
        aiEnabled: true,
      },
      original.etag,
    );
    await setAiKey('e2e-fake-key');
    await clearChatHistory();

    await gotoApp(page, '/');
    await page.locator('[data-testid="header-chat"]').click();

    const intro = page.locator('[data-testid="chat-intro"]');
    await expect(intro).toBeVisible();
    await expect(intro).toContainText(tDe('chat.intro.greeting'));
    await expect(intro).toContainText(tDe('chat.intro.search'));
    await expect(intro.locator('.intro-skills li')).toHaveCount(4);

    // The composer exposes the read/edit mode in German and never claims a
    // write waits for confirmation.
    const drawer = page.locator('[data-testid="chat-drawer"]');
    await expect(drawer.getByTestId('chat-mode-read').locator('mat-icon')).toHaveText('visibility');
    await expect(drawer.getByTestId('chat-mode-read')).toHaveAttribute('aria-label', tDe('chat.mode.readHint'));
    await expect(drawer.getByTestId('chat-mode-edit').locator('mat-icon')).toHaveText('edit');
    await expect(drawer.getByTestId('chat-mode-edit')).toHaveAttribute('aria-label', tDe('chat.mode.editHint'));
    await expect(intro).not.toContainText(/vor dem Schreiben|bestätigen/i);
  } finally {
    await deleteAiKey();
    const current = await getConfig();
    await updateConfig(
      {
        adrDir: current.body.adrDir,
        aiProvider: original.body.aiProvider,
        templates: current.body.templates ?? [],
        aiEnabled: original.body.aiEnabled,
      },
      current.etag,
    );
  }
});
