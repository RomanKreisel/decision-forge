import { readdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { expect, test } from '@playwright/test';
import { adrPayload, createAdr, deleteAdr, getAdr, getConfig } from '../helpers/api';
import { t } from '../helpers/i18n';
import { loadState } from '../helpers/runtime';
import { adrForm, gotoApp } from '../helpers/ui';

/**
 * A draft that violates the API request schema (for example an unknown status
 * written by an external editor) is rejected with 422 before lint findings can
 * be computed. The form must explain the offending field instead of showing a
 * generic "failed to save" message.
 */
test.describe('ADR form validation feedback', () => {
  test('a blocked new ADR save opens the details drawer on the hidden finding', async ({ page }) => {
    await gotoApp(page, '/adrs/new');
    await expect(page.locator('.surface-toggle button').first()).toBeVisible();
    await expect(page.locator('.ProseMirror:visible, .cm-content:visible').first()).toBeVisible({ timeout: 15_000 });

    await page.locator('button[type="submit"]', { hasText: t('adr.form.save') }).click();

    await expect(page.locator('mat-sidenav.meta-sheet')).toBeVisible({ timeout: 15_000 });
    const required = page.locator('.meta-sheet .lint-error').filter({
      hasText: t('adr.form.lint.decisionMakersRequired'),
    });
    await expect(required).toBeVisible();
    await expect(required).toBeFocused();
    await expect(page.getByTestId('details-error-count')).toBeVisible();
    await expect(page.getByTestId('form-validation-summary')).toBeVisible();
  });
});

test.describe('ADR form schema rejection', () => {
  test('a schema-invalid draft explains the rejected field', async ({ page }) => {
    const title = 'Schema rejection draft';
    const seed = adrPayload({ title });
    const created = await createAdr(seed);
    expect(created.status).toBe(200);

    const config = await getConfig();
    const adrDir = path.join(loadState().projectDir, config.body.adrDir);
    const fileName = readdirSync(adrDir).find(name => name.endsWith(`${seed.id}.md`));
    if (fileName === undefined) {
      throw new Error('draft ADR file was not found');
    }
    const filePath = path.join(adrDir, fileName);
    const content = readFileSync(filePath, 'utf8').replace('status: proposed', 'status: not-a-status');
    writeFileSync(filePath, content);

    try {
      await gotoApp(page, `/adrs/${seed.id}/edit`);
      await expect(page.getByRole('heading', { name: t('adr.form.titleEdit') })).toBeVisible();

      // Editing marks the form dirty, so the debounced validation runs and
      // surfaces the schema detail instead of staying silent.
      await adrForm.openDetails(page);
      const notes = page.locator('mat-form-field').filter({ hasText: t('adr.form.notesLabel') }).locator('textarea');
      // A background reload can revert the field; retry until the app reports
      // the edit as dirty instead of waiting for validation that never runs.
      const form = page.locator('form.editor-shell-form');
      for (let attempt = 0; attempt < 3; attempt++) {
        await notes.fill('touched to trigger validation');
        if ((await form.getAttribute('data-dirty')) === 'true') {
          break;
        }
        await page.waitForTimeout(300);
      }
      await expect(form).toHaveAttribute('data-dirty', 'true');
      await adrForm.closeDetails(page);
      const schemaMessage = page.getByRole('alert').filter({ hasText: t('adr.form.schemaRejected') });
      await expect(schemaMessage).toContainText(t('adr.form.schemaRejected'));
      await expect(schemaMessage).toContainText('status', { timeout: 15_000 });

      // Saving hits the same 422 and must keep the explanation visible.
      await page.locator('button[type="submit"]', { hasText: t('adr.form.save') }).click();
      const snackbar = page.locator('mat-snack-bar-container').filter({ hasText: t('adr.form.schemaRejected') });
      await expect(snackbar.first()).toBeVisible({ timeout: 15_000 });
      await expect(page).toHaveURL(new RegExp(`/adrs/${seed.id}`));
      await expect(schemaMessage).toBeVisible();
    } finally {
      const current = await getAdr(seed.id);
      if (current.status === 200) {
        await deleteAdr(seed.id, current.etag);
      }
    }
  });
});
