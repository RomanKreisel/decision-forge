import { expect, test } from '@playwright/test';
import { adrPayload } from '../helpers/api';
import { startServer } from '../helpers/server';

const sleep = (ms: number) => new Promise(resolve => setTimeout(resolve, ms));

test.describe('export API', () => {
  test('starts a print job, opens the merged HTML, and rejects the ZIP endpoint', async () => {
    const server = await startServer({ init: true });
    try {
      for (const title of ['Print Alpha', 'Print Beta']) {
        const created = await server.api('/api/adrs', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(adrPayload({ status: 'accepted', title })),
        });
        expect(created.status, JSON.stringify(created.body)).toBe(200);
      }

      const invalid = await server.api('/api/export/site', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ format: 'pdf', summaries: 'off' }),
      });
      expect(invalid.status).toBe(400);

      const started = await server.api<{ jobId: string; statusUrl: string }>('/api/export/site', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ statuses: ['accepted'], summaries: 'off', format: 'print' }),
      });
      expect(started.status).toBe(202);

      let job: { state: string; printUrl?: string; downloadUrl?: string } = { state: 'queued' };
      const deadline = Date.now() + 60_000;
      while (Date.now() < deadline) {
        const status = await server.api<typeof job>(started.body.statusUrl);
        expect(status.status).toBe(200);
        job = status.body;
        if (job.state === 'succeeded' || job.state === 'failed') break;
        await sleep(100);
      }
      expect(job.state).toBe('succeeded');
      expect(job.printUrl).toBeTruthy();
      expect(job.downloadUrl).toBeFalsy();

      const print = await fetch(`${server.baseUrl}${job.printUrl ?? ''}`, {
        headers: { Cookie: server.cookie },
      });
      expect(print.status).toBe(200);
      expect(print.headers.get('content-type')).toBe('text/html; charset=utf-8');
      expect(print.headers.get('content-disposition')).toContain('inline');
      expect(print.headers.get('cache-control')).toBe('no-store');
      expect(print.headers.get('content-security-policy')).toContain("script-src 'none'");
      const html = await print.text();
      expect(html).toContain('Print Alpha');
      expect(html).toContain('Print Beta');
      expect(html.indexOf('Print Alpha')).toBeLessThan(html.indexOf('Print Beta'));
      expect(html).toContain('df-print-cover');
      expect(html).toContain('df-print-adr');
      expect(html).not.toContain('data-testid="adr-permalink"');
      expect(html).not.toContain('class="df-toc"');
      expect(html).not.toContain('class="df-footer-machine"');
      expect(html).not.toContain('<script');

      const zip = await fetch(
        `${server.baseUrl}${(job.printUrl ?? '').replace(/\/print$/, '/download')}`,
        { headers: { Cookie: server.cookie } },
      );
      expect(zip.status).toBe(409);
    } finally {
      await server.stop();
    }
  });

  test('plans, starts an async job, polls it, and downloads a ZIP', async () => {
    const server = await startServer({ init: true });
    try {
      const created = await server.api('/api/adrs', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(adrPayload({ status: 'accepted', title: 'Export API E2E' })),
      });
      expect(created.status).toBe(200);

      const catalog = await server.api<{ items: { title: string }[]; edges: unknown[] }>('/api/export/catalog');
      expect(catalog.status).toBe(200);
      expect(catalog.body.items.some(item => item.title === 'Export API E2E')).toBe(true);

      const plan = await server.api<{ counts: { selected: number } }>('/api/export/plan', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ statuses: ['accepted'], summaries: 'off' }),
      });
      expect(plan.status).toBe(200);
      expect(plan.body.counts.selected).toBeGreaterThan(0);

      const started = await server.api<{ jobId: string; statusUrl: string }>('/api/export/site', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ statuses: ['accepted'], summaries: 'off' }),
      });
      expect(started.status).toBe(202);

      let job: { state: string; downloadUrl?: string } = { state: 'queued' };
      const deadline = Date.now() + 60_000;
      while (Date.now() < deadline) {
        const status = await server.api<typeof job>(started.body.statusUrl);
        expect(status.status).toBe(200);
        job = status.body;
        if (job.state === 'succeeded' || job.state === 'failed') break;
        await sleep(100);
      }
      expect(job.state).toBe('succeeded');
      expect(job.downloadUrl).toBeTruthy();

      const zip = await fetch(`${server.baseUrl}${job.downloadUrl ?? ''}`, {
        headers: { Cookie: server.cookie },
      });
      expect(zip.status).toBe(200);
      expect(zip.headers.get('content-type')).toContain('application/zip');
      const bytes = new Uint8Array(await zip.arrayBuffer());
      expect(String.fromCharCode(bytes[0] ?? 0, bytes[1] ?? 0)).toBe('PK');
    } finally {
      await server.stop();
    }
  });
});
