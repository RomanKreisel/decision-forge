import { appendFileSync, readdirSync } from 'node:fs';
import path from 'node:path';
import { expect, test, type Page } from '@playwright/test';
import { adrPayload, createAdr, deleteAdr, getAdr } from '../helpers/api';
import { t } from '../helpers/i18n';
import { adrForm, editor, gotoApp, header } from '../helpers/ui';
import { loadState } from '../helpers/runtime';

/** Creates an ADR through the API and returns its id plus the created ETag. */
async function createTestAdr(payload = adrPayload()): Promise<{ id: string; etag: string }> {
  const created = await createAdr(payload);
  expect(created.status).toBe(200);
  return { id: payload.id, etag: created.etag };
}

async function deleteTestAdr(id: string): Promise<void> {
  const current = await getAdr(id);
  if (current.status === 200) {
    await deleteAdr(id, current.etag);
  }
}

function localDate(offsetDays = 0): Date {
  const now = new Date();
  return new Date(now.getFullYear(), now.getMonth(), now.getDate() + offsetDays);
}

function isoDate(date: Date): string {
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${date.getFullYear()}-${month}-${day}`;
}

function calendarAriaLabel(date: Date): string {
  // ISO_DATE_FORMATS maps the date accessibility label to the numeric 'LL'
  // pattern, so calendar cells are announced as e.g. "11/16/2026".
  return date.toLocaleDateString('en-US');
}

async function openAdr(page: Page, id: string, title: string): Promise<void> {
  await gotoApp(page, `/adrs/${id}/edit`);
  await expect(page.getByRole('heading', { name: t('adr.form.titleEdit') })).toBeVisible();
  // The form rewrites the URL to the canonical id_slug form once the detail
  // loads; interacting before that navigation can be reverted by the reload.
  await expect(page).toHaveURL(new RegExp(`/adrs/${id}_`));
  await editor.ensureMarkdown(page);
  await expect(editor.host(page)).toContainText(title);
}

test.describe('ADR form details', () => {
  test('blocks editing while the ADR is refreshing', async ({ page }) => {
    const title = 'Refresh lock adr';
    const created = await createTestAdr(adrPayload({ title, date: isoDate(localDate()) }));

    try {
      await openAdr(page, created.id, title);

      let delayed = false;
      await page.route(`**/api/adrs/${created.id}`, async route => {
        if (route.request().method() === 'GET') {
          delayed = true;
          await new Promise(resolve => setTimeout(resolve, 2000));
        }
        await route.continue();
      });

      await header.refresh(page).click();
      await expect(page.locator('.refresh-banner')).toBeVisible();
      const form = page.locator('form.editor-shell-form');
      await expect(form).toHaveAttribute('inert', '');
      await expect(form).toHaveAttribute('aria-busy', 'true');
      await expect(page.locator('button[type="submit"]')).toBeDisabled();

      await expect(page.locator('.refresh-banner')).toHaveCount(0, { timeout: 15_000 });
      await expect(form).not.toHaveAttribute('inert', '');
      expect(delayed).toBe(true);

      await adrForm.openDetails(page);
      const notes = page.locator('mat-form-field').filter({ hasText: t('adr.form.notesLabel') }).locator('textarea');
      await notes.fill('editable again after refresh');
      await expect(notes).toHaveValue('editable again after refresh');
    } finally {
      await deleteTestAdr(created.id);
    }
  });

  test('cancelling the create form returns to the filtered list', async ({ page }) => {
    await gotoApp(page, '/?q=no-such-adr');
    await expect(page.locator('.search-input')).toHaveValue('no-such-adr');
    await page.locator('.new-adr-link').first().click();
    await expect(page.getByRole('heading', { name: t('adr.form.titleCreate') })).toBeVisible();
    await page.getByRole('button', { name: t('adr.form.cancel') }).click();
    await expect(page).toHaveURL(/q=no-such-adr/);
    await expect(page.locator('.search-input')).toHaveValue('no-such-adr');
  });

  test('does not allow selecting a future ADR date', async ({ page }) => {
    const today = localDate();
    const tomorrow = localDate(1);
    const title = 'Future date guard adr';
    const created = await createTestAdr(adrPayload({ title, date: isoDate(today) }));

    try {
      await openAdr(page, created.id, title);

      await adrForm.openDetails(page);
      const dateInput = page.locator('.adr-date-input');
      const valueBefore = await dateInput.inputValue();
      await page.getByRole('button', { name: 'Open calendar' }).click();

      if (tomorrow.getMonth() !== today.getMonth()) {
        const nextMonthButton = page.locator('.mat-calendar-next-button');
        if (await nextMonthButton.isEnabled()) {
          await nextMonthButton.click();
        } else {
          // Last day of the month with maxDate=today: next-month navigation
          // is disabled, so no future day can be reached at all.
          await expect(nextMonthButton).toBeDisabled();
          await expect(dateInput).toHaveValue(valueBefore);
          return;
        }
      }
      const futureCell = page.locator(`button.mat-calendar-body-cell[aria-label="${calendarAriaLabel(tomorrow)}"]`);
      await expect(futureCell).toHaveAttribute('aria-disabled', 'true');
      // A native click cannot activate the disabled cell; dispatching the event
      // directly proves the calendar handler also ignores it.
      await futureCell.dispatchEvent('click');
      await expect(dateInput).toHaveValue(valueBefore);
    } finally {
      await deleteTestAdr(created.id);
    }
  });

  test('surfaces a duplicate title as a validation error and blocks the save', async ({ page }) => {
    const firstTitle = 'Duplicate title source adr';
    const secondTitle = 'Duplicate title target adr';
    const first = await createTestAdr(adrPayload({ title: firstTitle }));
    const second = await createTestAdr(adrPayload({ title: secondTitle }));

    try {
      await openAdr(page, second.id, secondTitle);
      await editor.typeTitle(page, firstTitle);

      let putSeen = false;
      page.on('request', request => {
        if (request.method() === 'PUT' && request.url().includes(`/api/adrs/${second.id}`)) {
          putSeen = true;
        }
      });

      await page.locator('button[type="submit"]', { hasText: t('adr.form.save') }).click();

      await expect(page.getByRole('alert').filter({ hasText: t('adr.form.lint.duplicateTitle') })).toBeVisible({
        timeout: 15_000,
      });
      await expect(page.locator('mat-snack-bar-container').filter({ hasText: t('adr.form.validationBlocked') }).first())
        .toBeVisible({ timeout: 15_000 });
      await expect(page).toHaveURL(new RegExp(`/adrs/${second.id}`));
      expect(putSeen).toBe(false);
    } finally {
      await deleteTestAdr(second.id);
      await deleteTestAdr(first.id);
    }
  });
});

test.describe('External writer feedback', () => {
  test('a dirty editor shows the external-change banner and reloads on request', async ({ page }) => {
    const title = 'External change banner adr';
    const payload = adrPayload({ title, date: isoDate(localDate()) });
    const created = await createTestAdr(payload);

    try {
      await openAdr(page, created.id, title);

      // Make the editor dirty so the watcher must not clobber the input.
      await editor.typeAtEndUntilDirty(page, 'local unsaved change');

      // An external writer appends to the file on disk.
      const state = loadState();
      const adrDir = path.join(state.projectDir, 'docs', 'adr');
      const file = readdirSync(adrDir).find(name => name.endsWith(`_${created.id}.md`));
      if (file === undefined) {
        throw new Error('ADR file not found');
      }
      appendFileSync(path.join(adrDir, file), '\nExternal note.\n');

      await expect(page.getByTestId('external-change-banner')).toBeVisible({ timeout: 15_000 });
      await page.getByTestId('external-change-reload').click();
      await expect(page.getByTestId('external-change-banner')).toHaveCount(0);
    } finally {
      await deleteTestAdr(created.id);
    }
  });
});

test.describe('Conflict overwrite gate', () => {
  test('saving over an external change requires the typed confirmation', async ({ page }) => {
    const title = 'Typed overwrite adr';
    const payload = adrPayload({ title, date: isoDate(localDate()) });
    const created = await createTestAdr(payload);

    try {
      await openAdr(page, created.id, title);
      await editor.typeAtEndUntilDirty(page, ' local edit');

      const state = loadState();
      const adrDir = path.join(state.projectDir, 'docs', 'adr');
      const file = readdirSync(adrDir).find(name => name.endsWith(`_${created.id}.md`));
      if (file === undefined) {
        throw new Error('ADR file not found');
      }
      appendFileSync(path.join(adrDir, file), '\nExternal change.\n');

      // Wait for the watcher to register the external change before saving;
      // the conflict dialog names the on-disk version from the reloaded detail.
      await expect(page.getByTestId('external-change-banner')).toBeVisible({ timeout: 15_000 });

      // Saving with the baseline ETag detects the race instead of adopting the
      // refreshed ETag.
      await page.locator('button[type="submit"]').click();
      const dialog = page.locator('df-conflict-dialog');
      await expect(dialog).toBeVisible();
      await expect(dialog).toContainText(t('adr.form.conflictTitle'));
      await expect(page.getByTestId('conflict-version')).toContainText(title);
      const overwrite = page.getByTestId('conflict-overwrite');
      await expect(overwrite).toBeVisible();
      await expect(overwrite).toBeDisabled();
      await page.getByTestId('conflict-overwrite-input').fill('OVERWRITE');
      await expect(overwrite).toBeEnabled();
      await overwrite.click();
      await expect(page.getByTestId('conflict-overwrite')).toHaveCount(0);
    } finally {
      await deleteTestAdr(created.id);
    }
  });
});

test.describe('Content Security Policy', () => {
  test('the production policy boots the SPA and the editor without violations', async ({ page }) => {
    const violations: string[] = [];
    page.on('console', message => {
      if (/Content Security Policy|Refused to (execute|load|apply)/i.test(message.text())) {
        violations.push(message.text());
      }
    });

    const title = 'CSP boot adr';
    const payload = adrPayload({ title, date: isoDate(localDate()) });
    const created = await createTestAdr(payload);

    try {
      await openAdr(page, created.id, title);
      await editor.typeAtEnd(page, ' CSP-safe edit');
      await expect(editor.host(page)).toContainText('CSP-safe edit');
      expect(violations).toEqual([]);
    } finally {
      await deleteTestAdr(created.id);
    }
  });
});
