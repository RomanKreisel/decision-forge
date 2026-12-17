import { expect, test } from '@playwright/test';
import { loadState } from '../helpers/runtime';

test.describe('local web UI auth', () => {
  test('public endpoints stay public without a session cookie', async () => {
    const state = loadState();
    const health = await fetch(`${state.baseUrl}/api/health`);
    expect(health.status).toBe(200);
    const spec = await fetch(`${state.baseUrl}/api/openapi.json`);
    expect(spec.status).toBe(200);
  });

  test('protected endpoints require a session cookie', async () => {
    const state = loadState();
    const res = await fetch(`${state.baseUrl}/api/adrs`);
    expect(res.status).toBe(401);
    const events = await fetch(`${state.baseUrl}/api/events`);
    expect(events.status).toBe(401);
  });

  test('invalid bootstrap token is rejected', async () => {
    const state = loadState();
    const res = await fetch(`${state.baseUrl}/api/auth/bootstrap`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ token: 'definitely-not-a-valid-token' }),
    });
    expect(res.status).toBe(401);
  });

  test('bootstrap Set-Cookie carries HttpOnly, SameSite=Strict, Path=/api', async () => {
    const state = loadState();
    const token = state.bootstrapToken.replace(/^#bootstrap=/, '');
    const res = await fetch(`${state.baseUrl}/api/auth/bootstrap`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ token }),
    });
    expect(res.status).toBe(200);
    const setCookie = res.headers.get('set-cookie') ?? '';
    expect(setCookie).toContain('HttpOnly');
    expect(setCookie).toContain('SameSite=Strict');
    expect(setCookie).toContain('Path=/api');
  });

  test('unauthenticated page shows the auth-required banner', async ({ page }) => {
    const state = loadState();
    await page.goto(state.baseUrl);
    await expect(page.locator('.network-banner')).toContainText(/Authentication required/i);
  });
});