import { expect, test } from '@playwright/test';
import { t } from '../helpers/i18n';
import { gotoApp } from '../helpers/ui';

/**
 * When a fetch fails at the network level, the shell shows the unreachable
 * banner and every affected view renders its own error state instead of
 * freezing; both clear once the backend answers again.
 */
test.describe('network-unreachable banner', () => {
  test('the banner appears on aborted API calls and clears after recovery', async ({ page }) => {
    await page.route('**/api/**', route => route.abort());
    await gotoApp(page, '/');

    await expect(page.locator('.network-banner')).toHaveAttribute('role', 'alert');
    await expect(page.locator('.network-banner')).toHaveText(t('errors.network.unreachable'));
    // The list must surface the resource error instead of freezing.
    await expect(page.locator('.error-banner')).toContainText(t('adr.list.loadFailed'));
    await expect(page.getByRole('button', { name: t('adr.list.retry') })).toBeVisible();

    // The settings page must render its own error state as well.
    await gotoApp(page, '/settings');
    await expect(page.locator('.error-state')).toContainText(t('settings.loadError'));

    await page.unroute('**/api/**');
    await gotoApp(page, '/');
    await expect(page.locator('.network-banner')).toHaveCount(0);
    await expect(page.locator('.empty-state, table')).toBeVisible();
  });
});
