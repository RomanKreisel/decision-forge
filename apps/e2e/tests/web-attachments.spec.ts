import { expect, test } from '@playwright/test';
import {
  adrPayload,
  createAdr,
  deleteAdr,
  deleteAttachmentRaw,
  getAdr,
  getAttachmentRaw,
  listAttachments,
  renameAttachmentRaw,
  replaceAttachment,
  updateAdr,
  uploadAttachment,
} from '../helpers/api';
import { adrForm, gotoApp } from '../helpers/ui';

const PNG_BASE64 =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=';

async function createTarget(title: string): Promise<string> {
  const created = await createAdr(adrPayload({ title, body: '## Context\n\nOriginal body.' }));
  return created.body.id;
}

async function setBody(id: string, body: string): Promise<void> {
  const before = await getAdr(id);
  expect(before.status).toBe(200);
  const updated = await updateAdr(id, { ...before.body, body }, before.etag);
  expect(updated.status).toBe(200);
}

test.describe('ADR attachments', () => {
  test('uploads, lists, serves, and renders an image in the owner folder', async ({ page }) => {
    const id = await createTarget('E2E attachment target');
    try {
      const upload = await uploadAttachment(id, 'Architecture Diagram.PNG', Buffer.from(PNG_BASE64, 'base64'));
      expect(upload.status).toBe(200);
      expect(upload.body.filename).toBe('architecture-diagram.png');
      expect(upload.body.path).toBe(`attachments/${id}/architecture-diagram.png`);
      expect(upload.body.ref).toBe(`adr://attachment/${id}/architecture-diagram.png`);
      expect(upload.body.inline).toBe(true);
      expect(upload.body.contentType).toBe('image/png');
      expect(upload.body.size).toBeGreaterThan(0);

      const list = await listAttachments(id);
      expect(list.status).toBe(200);
      expect(list.body.map(item => item.filename)).toContain('architecture-diagram.png');

      const raw = await getAttachmentRaw(id, upload.body.filename);
      expect(raw.status).toBe(200);
      expect(raw.headers.get('content-type')).toContain('image/png');
      expect(raw.headers.get('x-content-type-options')).toBe('nosniff');
      const etag = raw.headers.get('etag');
      expect(etag).toBeTruthy();
      const cached = await getAttachmentRaw(id, upload.body.filename, etag ?? '');
      expect(cached.status).toBe(304);

      await setBody(id, `## Context\n\n![Architecture diagram](${upload.body.path})`);
      await gotoApp(page, `/adrs/${id}_e2e-attachment-target`);
      const image = page.locator('.detail-page [data-testid="markdown-viewer"] img');
      await expect(image).toBeVisible();
      await expect.poll(async () => image.getAttribute('src')).toMatch(/^blob:/);
    } finally {
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });

  test('accepts a binary file and downloads it from a body link', async ({ page }) => {
    const id = await createTarget('E2E binary attachment');
    const pdf = Buffer.from('%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n');
    try {
      const upload = await uploadAttachment(id, 'Quarterly Report.PDF', pdf, 'application/pdf');
      expect(upload.status).toBe(200);
      expect(upload.body.filename).toBe('quarterly-report.pdf');
      expect(upload.body.contentType).toBe('application/pdf');
      expect(upload.body.inline).toBe(false);

      await setBody(id, `## Context\n\n[Report](${upload.body.path})`);
      await gotoApp(page, `/adrs/${id}_e2e-binary-attachment`);
      const link = page.locator('.detail-page [data-testid="markdown-viewer"] a[data-attachment]');
      await expect(link).toBeVisible();
      const downloadPromise = page.waitForEvent('download');
      await link.click();
      const download = await downloadPromise;
      expect(download.suggestedFilename()).toBe('quarterly-report.pdf');
    } finally {
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });

  test('replaces the bytes and deletes the file', async () => {
    const id = await createTarget('E2E replace and delete');
    try {
      const upload = await uploadAttachment(id, 'diagram.png', Buffer.from(PNG_BASE64, 'base64'));
      expect(upload.status).toBe(200);
      const replacement = Buffer.concat([Buffer.from(PNG_BASE64, 'base64'), Buffer.from([0])]);
      const replaced = await replaceAttachment(id, upload.body.filename, replacement, 'image/png');
      expect(replaced.status).toBe(200);
      expect(replaced.body.filename).toBe(upload.body.filename);
      expect(replaced.body.hash).not.toBe(upload.body.hash);

      const removed = await deleteAttachmentRaw(id, upload.body.filename);
      expect(removed.status).toBe(204);
      expect((await listAttachments(id)).body).toEqual([]);
      expect((await getAttachmentRaw(id, upload.body.filename)).status).toBe(404);
    } finally {
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });

  test('rejects attachment rename and omits the rename control', async ({ page }) => {
    const id = await createTarget('E2E rename attachment');
    try {
      const upload = await uploadAttachment(id, 'old.png', Buffer.from(PNG_BASE64, 'base64'));
      expect(upload.status).toBe(200);
      await setBody(id, `## Context\n\n![Diagram](${upload.body.path})`);

      const renamed = await renameAttachmentRaw(id, upload.body.filename);
      expect(renamed.status).toBe(405);

      const after = await getAdr(id);
      expect(after.status).toBe(200);
      expect(after.body.body).toContain(upload.body.ref);
      expect((await getAttachmentRaw(id, upload.body.filename)).status).toBe(200);

      await gotoApp(page, `/adrs/${id}/edit`);
      await adrForm.openDetails(page);
      await expect(page.locator(`[data-testid="attachment-delete-${upload.body.filename}"]`)).toBeVisible();
      await expect(page.locator(`[data-testid="attachment-rename-${upload.body.filename}"]`)).toHaveCount(0);
    } finally {
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });
});
