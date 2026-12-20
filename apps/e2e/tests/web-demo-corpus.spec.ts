import { mkdtempSync, rmSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { expect, test } from '@playwright/test';
import type { AdrListBody } from '../helpers/api';
import { dfcliOk } from '../helpers/dfcli';
import { t } from '../helpers/i18n';
import { startServer } from '../helpers/server';
import { gotoServer, searchPage } from '../helpers/ui';

/**
 * A seeded demo project must behave like any other corpus: the API lists every
 * seeded ADR without diagnostics, the list page renders, and keyword search
 * finds a seeded title. The 50-ADR pack is large enough to exercise the list
 * without slowing the suite like the 160-ADR pack would.
 */
test.describe.serial('seeded demo corpus', () => {
  test('init --demo=livescores boots a browsable, searchable project', async ({ page }) => {
    const projectDir = mkdtempSync(path.join(os.tmpdir(), 'df-e2e-demo-'));
    dfcliOk(['init', '--demo=livescores'], { cwd: projectDir });

    const server = await startServer({ projectDir });
    try {
      const list = await server.api<AdrListBody>('/api/adrs');
      expect(list.status).toBe(200);
      expect(list.body.diagnostics).toHaveLength(0);
      expect(list.body.items).toHaveLength(50);

      await gotoServer(page, server, '/');
      await expect(searchPage.root(page)).toBeVisible();
      await searchPage.openFilters(page);

      const chip = (label: string) => page.locator('.status-chip', { hasText: label });
      await expect(chip(t('adr.status.accepted'))).toContainText('(34)');
      await expect(chip(t('adr.status.superseded'))).toContainText('(7)');
      await expect(chip(t('adr.status.rejected'))).toContainText('(4)');
      await expect(chip(t('adr.status.deprecated'))).toContainText('(3)');
      await expect(chip(t('adr.status.proposed'))).toContainText('(2)');

      // Every status is visible by default; hiding accepted leaves the rest.
      await expect(searchPage.resultRows(page)).toHaveCount(50);
      await chip(t('adr.status.accepted')).click();
      await expect(searchPage.resultRows(page)).toHaveCount(16);

      await gotoServer(page, server, '/');
      await expect(searchPage.resultRows(page)).toHaveCount(50);
      await searchPage.input(page).fill('two-second latency');
      await expect(searchPage.hit(page, 'Promise a two-second latency SLO')).toBeVisible();
      await expect(searchPage.resultRows(page)).not.toHaveCount(0);
    } finally {
      await server.stop();
      rmSync(projectDir, { recursive: true, force: true });
    }
  });
});
