import { expect, test } from '@playwright/test';
import version from '../../../version.json';
import { t } from '../helpers/i18n';
import { dialog, gotoApp, header } from '../helpers/ui';

test.describe('about dialog', () => {
  test('opens from the header and shows version, license text and third-party notices', async ({ page }) => {
    await gotoApp(page, '/');

    await header.about(page).click();
    const aboutDialog = page.locator('df-about-dialog');
    await expect(aboutDialog).toBeVisible();
    await expect(aboutDialog).toContainText(t('about.title'));
    await expect(page.getByTestId('about-version')).toHaveText(String(version.version));
    await expect(page.getByTestId('about-license')).toHaveText('MIT');
    await expect(page.getByTestId('about-source')).toHaveAttribute(
      'href',
      'https://github.com/romankreisel/decision-forge',
    );
    await expect(page.getByTestId('about-license-text')).toContainText('Permission is hereby granted');

    await page.getByTestId('about-tab-third-party').click();
    await expect(page.getByTestId('about-panel-third-party')).toBeVisible();
    await expect(page.locator('[data-component="github.com/spf13/cobra"]')).toBeVisible();
    await expect(page.locator('[data-component^="@angular/core"]')).toBeVisible();
    const totalMatch = /^(\d+) of (\d+) components$/.exec((await page.getByTestId('about-count').textContent())?.trim() ?? '');
    expect(totalMatch).not.toBeNull();
    const total = Number(totalMatch?.[2]);
    expect(total).toBeGreaterThan(100);

    // Every component is reachable through the single scrollable container.
    const list = page.getByTestId('about-components');
    const before = await list.evaluate((el) => ({ scrollTop: el.scrollTop, scrollHeight: el.scrollHeight, clientHeight: el.clientHeight }));
    expect(before.scrollHeight).toBeGreaterThan(before.clientHeight);
    await list.evaluate((el) => el.scrollTo(0, el.scrollHeight));
    expect(await list.evaluate((el) => el.scrollTop)).toBeGreaterThan(before.scrollTop);

    await page.getByTestId('about-search').fill('danielgtaylor/huma');
    await expect(page.locator('[data-component="github.com/danielgtaylor/huma/v2"]')).toBeVisible();
    await expect(page.locator('[data-component^="@angular/core"]')).toHaveCount(0);
    await expect(page.getByTestId('about-count')).toHaveText('1 of ' + String(total) + ' components');

    await page.getByTestId('about-search').fill('no-such-component');
    await expect(page.getByTestId('about-search-empty')).toBeVisible();
    await expect(page.getByTestId('about-count')).toHaveText('0 of ' + String(total) + ' components');

    await dialog(page).getByRole('button', { name: t('about.close') }).click();
    await expect(aboutDialog).toBeHidden();
  });

  test('uses one scrollbar on the About tab at small viewport heights', async ({ page }) => {
    await page.setViewportSize({ width: 1360, height: 640 });
    await gotoApp(page, '/');

    await header.about(page).click();
    await expect(page.locator('df-about-dialog')).toBeVisible();
    await expect(page.getByTestId('about-version')).toBeVisible();

    const scrollables = await page.evaluate(() => {
      const root = document.querySelector('mat-dialog-container');
      const found: string[] = [];
      if (!root) {
        return found;
      }
      const walk = (el: Element) => {
        const style = getComputedStyle(el);
        if (['auto', 'scroll'].includes(style.overflowY) && el.scrollHeight > el.clientHeight + 1) {
          found.push(el.className);
        }
        for (const child of el.children) {
          walk(child);
        }
      };
      walk(root);
      return found;
    });
    expect(scrollables).toEqual(['about-components']);

    const list = page.getByTestId('about-components');
    const before = await list.evaluate((el) => ({ scrollTop: el.scrollTop, scrollHeight: el.scrollHeight, clientHeight: el.clientHeight }));
    expect(before.scrollHeight).toBeGreaterThan(before.clientHeight);
    await list.evaluate((el) => el.scrollTo(0, el.scrollHeight));
    expect(await list.evaluate((el) => el.scrollTop)).toBeGreaterThan(before.scrollTop);
  });

  test('opens from the settings page', async ({ page }) => {
    await gotoApp(page, '/settings');

    await page.getByTestId('settings-about').click();
    const aboutDialog = page.locator('df-about-dialog');
    await expect(aboutDialog).toBeVisible();
    await expect(aboutDialog).toContainText(t('about.title'));
    await expect(page.getByTestId('about-version')).toHaveText(String(version.version));
  });
});
