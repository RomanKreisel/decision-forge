import AxeBuilder from '@axe-core/playwright';
import { expect, test } from '@playwright/test';
import { adrPayload } from '../helpers/api';
import { startServer } from '../helpers/server';

test.describe('static site export', () => {
  test('warns, requires acknowledgment, runs a job, downloads the ZIP, and is accessible', async ({ page }) => {
    const server = await startServer({ init: true });
    try {
      const created = await server.api('/api/adrs', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(adrPayload({ status: 'accepted', title: 'Export E2E Decision' })),
      });
      expect(created.status, JSON.stringify(created.body)).toBe(200);

      const [name, value] = server.cookie.split('=');
      await page.context().addCookies([{ name, value, url: server.baseUrl }]);
      await page.goto(`${server.baseUrl}/export`);

      await expect(page.getByTestId('export-page')).toBeVisible();
      await expect(page.getByTestId('export-warning')).toContainText(/public|unauthenticated/i);
      await expect(page.getByTestId('export-ack-required')).toBeVisible();
      await expect(page.getByTestId('export-start')).toBeDisabled();

      const results = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa']).exclude('.intro-overlay').analyze();
      const serious = results.violations.filter(v => v.impact === 'serious' || v.impact === 'critical');
      expect(serious, JSON.stringify(serious, null, 2)).toEqual([]);

      // Mobile keeps the action bar sticky so Start is visible without
      // scrolling through the whole selection list.
      await page.setViewportSize({ width: 390, height: 844 });
      const actions = page.getByTestId('export-actions');
      await expect(actions).toBeVisible();
      const actionBox = await actions.boundingBox();
      const actionPosition = await actions.evaluate((element) => getComputedStyle(element).position);
      expect(actionPosition).toBe('sticky');
      expect(actionBox).not.toBeNull();
      expect(Math.round(actionBox!.y + actionBox!.height)).toBeLessThanOrEqual(844);
      await page.setViewportSize({ width: 1280, height: 900 });

      await page.getByTestId('export-ack').getByRole('checkbox').check();
      await expect(page.getByTestId('export-ack-required')).toHaveCount(0);
      await expect(page.getByTestId('export-start')).toBeEnabled();

      await page.getByTestId('export-summary-off').getByRole('radio').check();
      await page.getByTestId('export-start').click();
      await expect(page.getByTestId('export-job')).toBeVisible();
      await expect(page.getByTestId('export-download')).toBeVisible({ timeout: 60_000 });

      const [download] = await Promise.all([
        page.waitForEvent('download'),
        page.getByTestId('export-download').click(),
      ]);
      expect(download.suggestedFilename()).toBe('adr-site.zip');
    } finally {
      await server.stop();
    }
  });

  test('prepares a merged print view and opens it in a new tab', async ({ page }) => {
    const server = await startServer({ init: true });
    try {
      for (const title of ['Print Flow Alpha', 'Print Flow Beta']) {
        const created = await server.api('/api/adrs', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(adrPayload({ status: 'accepted', title })),
        });
        expect(created.status, JSON.stringify(created.body)).toBe(200);
      }

      const [name, value] = server.cookie.split('=');
      await page.context().addCookies([{ name, value, url: server.baseUrl }]);
      await page.context().addInitScript(() => {
        window.print = () => undefined;
      });
      await page.goto(`${server.baseUrl}/export`);

      await page.getByTestId('export-ack').getByRole('checkbox').check();
      await page.getByTestId('export-summary-off').getByRole('radio').check();
      await page.getByTestId('export-format-print').getByRole('radio').check();
      await expect(page.getByTestId('export-search')).toHaveCount(0);
      await expect(page.getByTestId('export-start')).toContainText('Prepare print view');

      await page.getByTestId('export-start').click();
      await expect(page.getByTestId('export-open-print')).toBeVisible({ timeout: 60_000 });

      const [popup] = await Promise.all([
        page.waitForEvent('popup'),
        page.getByTestId('export-open-print').click(),
      ]);
      await popup.waitForURL(/\/api\/export\/jobs\/.+\/print/);
      await popup.waitForLoadState('load');

      await expect(popup.locator('.df-print-cover')).toContainText('Print Flow Alpha');
      await expect(popup.locator('.df-print-cover')).toContainText('Print Flow Beta');
      const sections = popup.locator('.df-print-adr');
      await expect(sections).toHaveCount(2);
      await expect(sections.first()).toContainText('Print Flow Alpha');
      await expect(sections.nth(1)).toContainText('Print Flow Beta');
      await expect(popup.locator('[data-testid="adr-permalink"]')).toHaveCount(0);
      await expect(popup.locator('.df-toc')).toHaveCount(0);
      await expect(popup.locator('.df-footer-machine')).toHaveCount(0);
      await expect(popup.locator('.df-site-header')).toHaveCount(0);
    } finally {
      await server.stop();
    }
  });
});
