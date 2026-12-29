import { appendFileSync, readdirSync } from 'node:fs';
import path from 'node:path';
import { expect, test } from '@playwright/test';
import { adrPayload, createAdr, deleteAdr, getAdr, getConfig, updateConfig } from '../helpers/api';
import { tDe } from '../helpers/i18n';
import { editor, gotoApp, header, searchPage, settings } from '../helpers/ui';
import { loadState } from '../helpers/runtime';

/**
 * The SPA auto-detects the browser locale (de for German, en otherwise; there
 * is no switcher). This spec pins the context to German and asserts the
 * rendered surface against the German translation file; English is asserted
 * throughout the other specs.
 */
test.use({ locale: 'de-DE' });

test.describe('German locale rendering', () => {
  test('the ADR list renders in German', async ({ page }) => {
    await gotoApp(page, '/');
    await expect(page).toHaveTitle(tDe('adr.list.pageTitle'));
    await expect(header.wordmark(page)).toHaveText('Decision Forge');
    await expect(page.getByPlaceholder(tDe('adr.list.searchPlaceholder'))).toBeVisible();
    await expect(page.getByRole('link', { name: tDe('adr.list.newAdr') }).first()).toBeVisible();
    await searchPage.openFilters(page);
    await expect(page.locator('.status-chip', { hasText: tDe('adr.status.proposed') })).toBeVisible();
    await expect(page.locator('.status-chip', { hasText: tDe('adr.status.superseded') })).toBeVisible();
  });

  test('the settings page renders in German', async ({ page }) => {
    await gotoApp(page, '/settings');
    await expect(page).toHaveTitle(tDe('settings.pageTitle'));
    await expect(page.getByTestId('settings-tab-project')).toHaveText(tDe('settings.scope.project'));
    await expect(page.getByTestId('settings-storage-project')).toContainText(tDe('settings.scope.projectStorage'));
    await expect(page.locator('#adrDir')).toBeVisible();
    await expect(page.getByRole('button', { name: tDe('settings.addTemplate') })).toBeVisible();
    await expect(page.getByRole('button', { name: tDe('settings.save') })).toBeVisible();
    await settings.openTab(page, 'personal');
    await expect(page.getByTestId('settings-tab-personal')).toHaveText(tDe('settings.scope.personal'));
    await expect(page.getByTestId('settings-storage-personal')).toContainText(tDe('settings.scope.personalStorage'));
    await settings.openTab(page, 'local');
    await expect(page.getByTestId('settings-tab-local')).toHaveText(tDe('settings.scope.local'));
    await expect(page.getByTestId('settings-storage-local')).toContainText(tDe('settings.scope.localStorage'));

    // The German summary hint wraps to two lines. Dynamic subscript sizing must
    // expand its form field so it cannot overlap the run-limit row.
    const original = await getConfig();
    try {
      await updateConfig(
        {
          adrDir: original.body.adrDir,
          aiProvider: original.body.aiProvider,
          templates: original.body.templates ?? [],
          aiEnabled: true,
          aiEmbeddingModel: original.body.aiEmbeddingModel,
          aiChatModel: original.body.aiChatModel,
          aiSummaryModel: original.body.aiSummaryModel,
          aiChatSystemPrompt: original.body.aiChatSystemPrompt,
          aiCostCapUsd: original.body.aiCostCapUsd,
          aiRunTimeoutSeconds: original.body.aiRunTimeoutSeconds,
          aiWebSearchProvider: original.body.aiWebSearchProvider,
        },
        original.etag,
      );
      await page.reload();
      await settings.openTab(page, 'personal');
      await page.locator('.advanced-panel mat-expansion-panel-header').click();
      await expect(page.locator('.advanced-panel mat-panel-title')).toHaveText(tDe('settings.advancedPanel'));
      await expect(page.locator('.key-visibility')).toHaveAttribute('aria-label', tDe('settings.showKey'));
      await expect(page.locator('mat-hint', { hasText: 'Erzeugt die zwischengespeicherten ADR-Zusammenfassungen' })).toBeVisible();
      const spacing = await page.evaluate(() => {
        const field = (selector: string): DOMRect | null =>
          document.querySelector(selector)?.closest('mat-form-field')?.getBoundingClientRect() ?? null;
        return { summary: field('#summaryModel'), costCap: field('#aiCostCapUsd'), prompt: field('#chatSystemPrompt') };
      });
      expect(spacing.summary).not.toBeNull();
      expect(spacing.costCap?.top ?? 0).toBeGreaterThanOrEqual((spacing.summary?.bottom ?? 0) - 1);
      expect(spacing.prompt?.top ?? 0).toBeGreaterThanOrEqual((spacing.costCap?.bottom ?? 0) - 1);
    } finally {
      const current = await getConfig();
      await updateConfig(
        {
          adrDir: original.body.adrDir,
          aiProvider: original.body.aiProvider,
          templates: original.body.templates ?? [],
          aiEnabled: original.body.aiEnabled,
          aiEmbeddingModel: original.body.aiEmbeddingModel,
          aiChatModel: original.body.aiChatModel,
          aiSummaryModel: original.body.aiSummaryModel,
          aiChatSystemPrompt: original.body.aiChatSystemPrompt,
          aiCostCapUsd: original.body.aiCostCapUsd,
          aiRunTimeoutSeconds: original.body.aiRunTimeoutSeconds,
          aiWebSearchProvider: original.body.aiWebSearchProvider,
        },
        current.etag,
      );
    }
  });
});

test.describe('German locale rendering', () => {
  test('the about dialog renders in German', async ({ page }) => {
    await gotoApp(page, '/');
    await page.getByTestId('header-about').click();
    const aboutDialog = page.locator('df-about-dialog');
    await expect(aboutDialog).toBeVisible();
    await expect(aboutDialog).toContainText(tDe('about.title'));
    await expect(page.getByTestId('about-tab-about')).toHaveText(tDe('about.tabs.about'));
    await expect(page.getByTestId('about-tab-third-party')).toHaveText(tDe('about.tabs.thirdParty'));
    await expect(page.getByTestId('about-panel-about')).toContainText(tDe('about.ownLicense'));
    await expect(page.getByTestId('about-license-text')).toContainText('Permission is hereby granted');
  });

  test('the settings local-data section uses the shared German scope labels', async ({ page }) => {
    await gotoApp(page, '/settings');
    await settings.openTab(page, 'local');
    const card = page.getByTestId('settings-local-data');
    await expect(card).toBeVisible();
    await expect(card).toContainText(tDe('settings.localData.title'));
    await expect(card).toContainText(tDe('settings.localData.action.cache'));
    await expect(card).toContainText(tDe('settings.localData.action.orphans'));
    await expect(card.getByTestId('settings-recalculate-cache')).toHaveText(tDe('settings.localData.recalculate'));
    await expect(card.getByTestId('settings-update-missing-sidecars')).toHaveText(tDe('settings.localData.updateMissing'));
    await expect(card.getByTestId('settings-clear-all')).toHaveText(tDe('settings.localData.clearAll'));
  });

  test('the changes and search surfaces render in German', async ({ page }) => {
    await gotoApp(page, '/changes');
    await expect(page.getByTestId('changes-page')).toBeVisible();
    await expect(page.locator('.headline')).toContainText(tDe('changes.title'));
    await expect(page.getByTestId('changes-page')).toContainText(tDe('changes.empty'));

    await gotoApp(page, '/');
    await expect(page.locator('df-adr-list')).toBeVisible();
    await expect(page.locator('.headline')).toContainText(tDe('adr.list.title'));
    await expect(page.getByTestId('search-input')).toBeVisible();
  });

  test('the conflict dialog renders in German and names the discarded version', async ({ page }) => {
    const title = 'Deutscher Konflikt';
    const payload = adrPayload({ title, date: '2026-11-18' });
    const created = await createAdr(payload);
    expect(created.status).toBe(200);

    try {
      await gotoApp(page, `/adrs/${payload.id}/edit`);
      await editor.ensureMarkdown(page);
      await expect(editor.host(page)).toContainText(title);
      await editor.typeAtEndUntilDirty(page, ' lokale Änderung');

      const adrDir = path.join(loadState().projectDir, 'docs', 'adr');
      const file = readdirSync(adrDir).find(name => name.endsWith(`_${payload.id}.md`));
      if (file === undefined) {
        throw new Error('ADR file not found');
      }
      appendFileSync(path.join(adrDir, file), '\nExterne Änderung.\n');

      // Wait for the watcher to register the external change before saving;
      // the conflict dialog names the on-disk version from the reloaded detail.
      await expect(page.getByTestId('external-change-banner')).toBeVisible({ timeout: 15_000 });

      await page.locator('button[type="submit"]').click();
      const dialog = page.locator('df-conflict-dialog');
      await expect(dialog).toBeVisible();
      await expect(dialog).toContainText(tDe('adr.form.conflictTitle'));
      await expect(dialog).toContainText(tDe('adr.form.conflictOverwrite'));
      await expect(page.getByTestId('conflict-version')).toContainText(title);
    } finally {
      const current = await getAdr(payload.id);
      if (current.status === 200) {
        await deleteAdr(payload.id, current.etag);
      }
    }
  });
});
