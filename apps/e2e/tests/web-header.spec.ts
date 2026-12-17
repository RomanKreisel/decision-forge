import { expect, test } from '@playwright/test';
import { gotoApp } from '../helpers/ui';

test.describe('tabbed app header', () => {
  test('tabs show the active surface and the ADRs tab restores the list query', async ({ page }) => {
    await gotoApp(page, '/?q=PostgreSQL');
    const adrs = page.getByTestId('header-tab-adrs');
    const changes = page.getByTestId('header-changes');
    const lint = page.getByTestId('header-lint');
    const settings = page.getByTestId('header-settings');

    await expect(adrs).toHaveAttribute('aria-current', 'page');
    await expect(changes).not.toHaveAttribute('aria-current', 'page');
    await expect(adrs).toHaveText(/ADRs/);

    // The page label sits left of the tabs, and there is no header back button.
    const order = await page.evaluate(() => {
      const toolbar = document.querySelector('mat-toolbar.df-app-header') as HTMLElement;
      const headline = toolbar.querySelector('.headline') as HTMLElement;
      const nav = toolbar.querySelector('nav.app-nav') as HTMLElement;
      return { headline: [...toolbar.children].indexOf(headline), nav: [...toolbar.children].indexOf(nav) };
    });
    expect(order.headline).toBeGreaterThanOrEqual(0);
    expect(order.headline).toBeLessThan(order.nav);
    await expect(page.locator('.back-button')).toHaveCount(0);
    await expect(page.locator('.brand-divider')).toHaveCount(1);
    await expect(page.locator('.actions-divider')).toHaveCount(1);

    await changes.click();
    await expect(page).toHaveURL(/\/changes/);
    await expect(changes).toHaveAttribute('aria-current', 'page');
    await expect(adrs).not.toHaveAttribute('aria-current', 'page');

    await lint.click();
    await expect(page).toHaveURL(/\/lint/);
    await expect(lint).toHaveAttribute('aria-current', 'page');

    await settings.click();
    await expect(page).toHaveURL(/\/settings/);
    await expect(settings).toHaveAttribute('aria-current', 'page');

    // The ADRs tab is the same remembered list target as the brand/back action.
    await adrs.click();
    await expect(page).toHaveURL(/q=PostgreSQL/);
    await expect(adrs).toHaveAttribute('aria-current', 'page');
  });

  test('the header fits a 360px viewport and keeps accessible tab names', async ({ page }) => {
    await page.setViewportSize({ width: 360, height: 800 });
    await gotoApp(page, '/');

    const layout = await page.locator('.df-app-header').evaluate((header) => ({
      scrollWidth: header.scrollWidth,
      clientWidth: header.clientWidth,
    }));
    expect(layout.scrollWidth).toBeLessThanOrEqual(layout.clientWidth + 1);

    // The wrapped rows stay inside the header box instead of hanging over the
    // page below it (a fixed toolbar height used to clip the action icons).
    const headerBox = await page.locator('.df-app-header').boundingBox();
    const actionsBox = await page.locator('.df-app-header .actions').boundingBox();
    const navBox = await page.locator('.df-app-header .app-nav').boundingBox();
    expect(headerBox).not.toBeNull();
    for (const box of [actionsBox, navBox]) {
      expect(box).not.toBeNull();
      expect(box!.y).toBeGreaterThanOrEqual(headerBox!.y);
      expect(box!.y + box!.height).toBeLessThanOrEqual(headerBox!.y + headerBox!.height + 1);
    }
    await expect(page.getByTestId('header-settings')).toBeVisible();
    await expect(page.locator('.df-app-header .actions')).toBeVisible();

    for (const [testId, label] of [
      ['header-tab-adrs', 'ADRs'],
      ['header-changes', 'Changes'],
      ['header-lint', 'Lint'],
      ['header-settings', 'Settings'],
    ] as const) {
      const tab = page.getByTestId(testId);
      await expect(tab).toHaveAttribute('aria-label', new RegExp(label));
      await expect(tab.locator('.tab-label')).toBeHidden();
    }
  });

  test('narrow tabs become icon-only with tooltips while the active tab keeps its label', async ({
    page,
  }) => {
    await page.setViewportSize({ width: 864, height: 800 });
    await gotoApp(page, '/');

    const adrs = page.getByTestId('header-tab-adrs');
    const exportTab = page.getByTestId('header-export');
    const settings = page.getByTestId('header-settings');

    // Only the active tab keeps its label; inactive tabs are icons only.
    await expect(adrs.locator('.tab-label')).toBeVisible();
    await expect(exportTab.locator('.tab-label')).toBeHidden();

    // Icon-only tabs still describe themselves on hover.
    await exportTab.hover();
    await expect(page.locator('.mat-mdc-tooltip')).toHaveText('Export');

    // The label follows the active route without overflowing the header.
    await settings.click();
    await expect(page).toHaveURL(/\/settings/);
    await expect(settings.locator('.tab-label')).toBeVisible();
    await expect(adrs.locator('.tab-label')).toBeHidden();
    const layout = await page.locator('.df-app-header').evaluate((header) => ({
      scrollWidth: header.scrollWidth,
      clientWidth: header.clientWidth,
    }));
    expect(layout.scrollWidth).toBeLessThanOrEqual(layout.clientWidth + 1);
  });
});
