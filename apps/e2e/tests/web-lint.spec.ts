import { readFileSync, readdirSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { expect, test } from '@playwright/test';
import {
  adrPayload,
  createAdr,
  deleteAdr,
  getAdr,
  getConfig,
  listAttachments,
  updateAdr,
  uploadAttachment,
} from '../helpers/api';
import { gotoApp } from '../helpers/ui';
import { loadState } from '../helpers/runtime';
import { t } from '../helpers/i18n';

test.describe('Corpus lint surface', () => {
  test('the header badge opens /lint and Fix linting renames the file', async ({ page }) => {
    const config = await getConfig();
    const adrDir = path.join(loadState().projectDir, config.body.adrDir);
    const seed = adrPayload({ title: 'Badge rename target' });
    expect((await createAdr(seed)).status).toBe(200);

    const current = await getAdr(seed.id);
    expect((await updateAdr(seed.id, { ...seed, title: 'Badge renamed target' }, current.etag)).status).toBe(200);
    expect(readdirSync(adrDir).some(name => name.startsWith('badge-rename-target_'))).toBe(true);

    await gotoApp(page, '/');
    const badge = page.getByTestId('header-lint-badge');
    await expect(badge).toBeVisible();
    await expect(badge).toContainText('1');
    await page.getByTestId('header-lint').click();

    await expect(page.getByTestId('lint-page')).toBeVisible();
    await expect(page.locator('.headline')).toContainText(t('lint.title'));
    await expect(page.getByTestId('lint-summary')).toContainText('1');
    await expect(page.getByTestId('lint-fix')).toBeEnabled();
    await page.getByTestId('lint-fix').click();
    await expect(page.getByTestId('lint-fix-report')).toBeVisible();

    expect(readdirSync(adrDir).some(name => name.startsWith('badge-renamed-target_'))).toBe(true);
    expect(readdirSync(adrDir).some(name => name.startsWith('badge-rename-target_'))).toBe(false);

    const cleanup = await getAdr(seed.id);
    await deleteAdr(seed.id, cleanup.etag);
  });

  test('a stored web URL to a corpus ADR is a fixable warning', async ({ page }) => {
    const target = adrPayload({ title: 'Web lint self URL target' });
    expect((await createAdr(target)).status).toBe(200);
    const source = adrPayload({ title: 'Web lint self URL source', body: 'See [target](missing-target.md).' });
    expect((await createAdr(source)).status).toBe(200);

    const config = await getConfig();
    const adrDir = path.join(loadState().projectDir, config.body.adrDir);
    const filename = readdirSync(adrDir).find(name => name.endsWith(`_${source.id}.md`));
    expect(filename).toBeTruthy();
    const filePath = path.join(adrDir, filename as string);
    const selfUrl = `http://127.0.0.1:59792/adrs/${target.id}_web-lint-self-url-target`;
    writeFileSync(filePath, readFileSync(filePath, 'utf8').replace('missing-target.md', selfUrl));

    try {
      await gotoApp(page, '/');
      const badge = page.getByTestId('header-lint-badge');
      await expect(badge).toBeVisible();
      await page.getByTestId('header-lint').click();

      await expect(page.getByTestId('lint-page')).toBeVisible();
      const fileRow = page.getByTestId(`lint-file-${path.basename(filePath)}`);
      await expect(fileRow).toContainText('bodyLinkUsesHttpAdrUrl');
      await expect(fileRow).toContainText(t('lint.autoFixable'));
      await expect(page.getByTestId('lint-fix')).toBeEnabled();

      await page.getByTestId('lint-fix').click();
      await expect(page.getByTestId('lint-fix-report')).toBeVisible();
      const repaired = readFileSync(filePath, 'utf8');
      expect(repaired).toContain(`web-lint-self-url-target_${target.id}.md`);
      expect(repaired).not.toContain(selfUrl);
      await expect(page.getByTestId(`lint-file-${path.basename(filePath)}`)).toHaveCount(0);
    } finally {
      const current = await getAdr(source.id);
      if (current.status === 200) {
        await deleteAdr(source.id, current.etag);
      }
      const targetCurrent = await getAdr(target.id);
      if (targetCurrent.status === 200) {
        await deleteAdr(target.id, targetCurrent.etag);
      }
    }
  });

  test('an unreferenced attachment is an error with a delete action', async ({ page }) => {
    const seed = adrPayload({ title: 'Unreferenced attachment target' });
    expect((await createAdr(seed)).status).toBe(200);
    const png = Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=',
      'base64',
    );
    const upload = await uploadAttachment(seed.id, 'orphan.png', png);
    expect(upload.status).toBe(200);
    expect(upload.body.path).toBe(`attachments/${seed.id}/orphan.png`);

    try {
      await gotoApp(page, '/');
      await page.getByTestId('header-lint').click();
      await expect(page.getByTestId('lint-page')).toBeVisible();
      const unreferenced = page.locator('.lint-file').filter({ hasText: 'attachmentUnreferenced' });
      await expect(unreferenced).toHaveCount(1);
      const deleteButton = unreferenced.locator('[data-testid^="lint-delete-"]');
      await expect(deleteButton).toBeVisible();

      await deleteButton.click();
      await page.getByRole('dialog').getByRole('button', { name: t('lint.deleteAttachment') }).click();
      await expect(page.locator('.lint-file').filter({ hasText: 'attachmentUnreferenced' })).toHaveCount(0);
      expect((await listAttachments(seed.id)).body).toEqual([]);
    } finally {
      const current = await getAdr(seed.id);
      if (current.status === 200) {
        await deleteAdr(seed.id, current.etag);
      }
    }
  });

});
