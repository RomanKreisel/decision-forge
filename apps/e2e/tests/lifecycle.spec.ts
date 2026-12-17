import { expect, test, type Page } from '@playwright/test';
import { startSessionServer } from '../helpers/session-server';

/**
 * The lifecycle contract of `dfcli web`: the server opens the UI and keeps
 * serving until the user stops it (Q on stdin, Ctrl+C/SIGTERM, or a lifecycle
 * shutdown request). Closing browser tabs — or never opening one — must not
 * end the process. Each test owns an isolated server on a fresh throwaway
 * project; the shared fixture server serves the main E2E project.
 */

/** Opens a server page and waits for the app shell (header + intro overlay gone). */
async function openSession(page: Page, url: string): Promise<void> {
  await page.goto(url);
  const overlay = page.locator('df-intro-overlay');
  try {
    if ((await overlay.count()) > 0) {
      await overlay.waitFor({ state: 'detached', timeout: 20_000 });
    }
  } catch {
    // The overlay is first-visit-only; tolerate absent or detached.
  }
  await expect(page.locator('a.brand')).toBeVisible();
}

async function sleep(ms: number): Promise<void> {
  await new Promise(resolve => setTimeout(resolve, ms));
}

test.describe('dfcli web lifetime', () => {
  test('keeps running after the last UI tab closes', async ({ page }) => {
    const server = await startSessionServer();
    try {
      // No auto-close, so the banner must not advertise a reopen window.
      expect(server.getOutput()).not.toContain('Reopen within');

      await openSession(page, server.bootstrapURL);
      server.assertRunning();
      await page.close();

      // Wait longer than the retired grace period would have needed.
      await sleep(4_000);
      server.assertRunning();
      expect((await fetch(`${server.baseUrl}/api/health`)).ok).toBe(true);
    } finally {
      server.terminate();
      await server.waitForExit(10_000);
    }
  });

  test('keeps running when no UI tab ever connects', async () => {
    const server = await startSessionServer();
    try {
      // Wait longer than the retired startup timeout would have needed.
      await sleep(4_000);
      server.assertRunning();
      expect((await fetch(`${server.baseUrl}/api/health`)).ok).toBe(true);
    } finally {
      server.terminate();
      await server.waitForExit(10_000);
    }
  });

  // Regression for the retired auto-close fallback: a tab that was open and
  // authenticated used to be killed after the grace period whenever its SSE
  // event stream never connected. It must now stay served until asked to stop.
  test('keeps an authenticated tab alive when the event stream never connects', async ({ page, context }) => {
    const server = await startSessionServer();
    try {
      await context.route('**/api/events', route => route.abort());
      await openSession(page, server.bootstrapURL);

      await sleep(4_000);
      server.assertRunning();
      expect(server.getOutput()).not.toContain('Shutting down');

      // Closing the tab no longer ends the process either.
      await page.close();
      await sleep(3_000);
      server.assertRunning();
    } finally {
      server.terminate();
      await server.waitForExit(10_000);
    }
  });

  test('shuts down gracefully when Q is sent on stdin', async () => {
    const server = await startSessionServer();
    try {
      server.sendCommand('Q');
      await server.waitForExit(10_000);
      expect(server.getOutput()).toContain('Shutting down (Q)');
    } finally {
      server.terminate();
    }
  });

  // The backend notifies open tabs through the SSE shutdown event before it
  // drains. The SPA keeps the passive banner (no dialog, no window.close).
  test('shows the passive shutdown banner when the backend stops', async ({ page }) => {
    const server = await startSessionServer();
    try {
      await openSession(page, server.bootstrapURL);
      // The app initializer authenticates and opens the event stream before the
      // shell renders; give the stream a moment to attach.
      await sleep(1_000);

      server.sendCommand('Q');

      const banner = page.getByTestId('shutdown-banner');
      await expect(banner).toBeVisible({ timeout: 10_000 });
      await expect(banner).toContainText('server has been shut down');
      await expect(page.locator('.df-app-shell')).toHaveAttribute('inert', '');
      await server.waitForExit(10_000);
    } finally {
      server.terminate();
    }
  });

  // Regression for terminals that kill the process without delivering a
  // graceful console event: no SSE shutdown arrives, so the SPA must infer the
  // stopped backend from the dropped stream plus a failed session probe.
  test('shows the passive shutdown banner when the backend dies abruptly', async ({ page }) => {
    const server = await startSessionServer();
    try {
      await openSession(page, server.bootstrapURL);
      await sleep(1_000);

      server.child.kill();
      await server.waitForExit(10_000);

      const banner = page.getByTestId('shutdown-banner');
      await expect(banner).toBeVisible({ timeout: 10_000 });
      await expect(banner).toContainText('server has been shut down');
    } finally {
      server.terminate();
    }
  });

  // Regression for browsers that still hold the old Path=/ df_session cookie
  // alongside the current Path=/api cookie. Huma's cookie parser keeps the last
  // duplicate, so the session probe used to 401 and the SSE stream never opened.
  test('authenticates with a legacy Path=/ df_session cookie', async ({ page, context }) => {
    const server = await startSessionServer();
    try {
      await context.addCookies([
        {
          name: 'df_session',
          value: 'stale-legacy-cookie',
          domain: '127.0.0.1',
          path: '/',
          httpOnly: true,
          sameSite: 'Strict',
        },
      ]);

      await openSession(page, server.bootstrapURL);
      await expect(page.locator('.network-banner')).toHaveCount(0);

      // The bootstrap response must expire the legacy cookie while keeping the
      // new Path=/api cookie.
      const cookies = await context.cookies(server.baseUrl);
      expect(cookies.filter(c => c.name === 'df_session' && c.path === '/')).toHaveLength(0);
      const apiCookies = await context.cookies(`${server.baseUrl}/api/auth/session`);
      expect(apiCookies.some(c => c.name === 'df_session' && c.path === '/api')).toBe(true);

      // A connected SSE stream is what makes the passive banner appear.
      await sleep(1_000);
      server.sendCommand('Q');
      const banner = page.getByTestId('shutdown-banner');
      await expect(banner).toBeVisible({ timeout: 10_000 });
      await expect(banner).toContainText('server has been shut down');
      await expect(page.locator('.df-app-shell')).toHaveAttribute('inert', '');
      await server.waitForExit(10_000);
    } finally {
      server.terminate();
    }
  });
});
