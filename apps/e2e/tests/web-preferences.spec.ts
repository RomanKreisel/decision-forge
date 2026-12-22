import { expect, test, type Page } from '@playwright/test';
import { adrPayload, createAdr, deleteAdr, getAdr, getUiState, patchUiState } from '../helpers/api';
import { t } from '../helpers/i18n';
import { loadState } from '../helpers/runtime';
import { startServer } from '../helpers/server';
import { editor, gotoApp, gotoServer, header } from '../helpers/ui';

test.describe('Web UI preferences and accessibility', () => {
  /** Opens the shared app without waiting for the intro overlay to leave. */
  async function openWithIntro(page: Page): Promise<void> {
    const state = loadState();
    if (state.sessionCookie) {
      const [name, value] = state.sessionCookie.split('=');
      await page.context().addCookies([
        {
          name,
          value: value ?? '',
          url: state.baseUrl,
          httpOnly: true,
          sameSite: 'Strict',
        },
      ]);
    }
    await page.goto(state.baseUrl + '/');
  }

  test('intro is shown once per tab session with the slowed fly-out', async ({ page }) => {
    // The suite runs with reduced motion so every other navigation skips the
    // intro; this test exercises the real overlay. Delay the settings load so
    // the overlay cannot fly out before the assertion inspects it.
    await page.emulateMedia({ reducedMotion: 'no-preference' });
    await page.route('**/assets/settings.json', async (route) => {
      await new Promise((resolve) => setTimeout(resolve, 1_500));
      await route.continue();
    });
    await openWithIntro(page);

    // The custom element is an inline host with only a fixed child, so assert
    // on the visual layer rather than the host box.
    const overlay = page.locator('.intro-overlay');
    await expect(overlay).toBeVisible();

    const transitionDuration = await page
      .locator('.intro-content')
      .evaluate((element) => getComputedStyle(element).transitionDuration);
    expect(transitionDuration.split(',')[0]?.trim()).toBe('2.08s');

    await expect(overlay).toHaveCount(0, { timeout: 5_000 });
    expect(await page.evaluate(() => sessionStorage.getItem('df.intro.seen'))).toBe('1');

    // A reload is the same tab session, so the intro must not replay. Wait for
    // the shell first: counting before Angular renders would pass trivially.
    await page.reload();
    await expect(page.locator('a.brand')).toBeVisible();
    await expect(page.locator('.intro-overlay')).toHaveCount(0);
  });

  test('intro is skipped on deep links and dismissed by click', async ({ page }) => {
    await page.emulateMedia({ reducedMotion: 'no-preference' });
    await page.route('**/assets/settings.json', async (route) => {
      await new Promise((resolve) => setTimeout(resolve, 1_500));
      await route.continue();
    });
    await openWithIntro(page);
    const overlay = page.locator('.intro-overlay');
    await expect(overlay).toBeVisible();
    await overlay.click();
    await expect(page.locator('df-intro-overlay')).toHaveCount(0);
    expect(await page.evaluate(() => sessionStorage.getItem('df.intro.seen'))).toBe('1');

    // A new tab session landing directly on a deep link must not show the intro.
    await page.evaluate(() => sessionStorage.removeItem('df.intro.seen'));
    const state = loadState();
    await page.goto(state.baseUrl + '/settings');
    await expect(page.locator('a.brand')).toBeVisible();
    await expect(page.locator('.intro-overlay')).toHaveCount(0);
    expect(await page.evaluate(() => sessionStorage.getItem('df.intro.seen'))).toBe('1');
  });

  test('skip link moves focus to main content', async ({ page }) => {
    await gotoApp(page, '/');
    // Wait for the initial route-change focus handler to run before focusing
    // the skip link; otherwise a delayed NavigationEnd can move focus back to
    // main content right after skip.focus().
    await expect(page.locator('#main-content')).toBeFocused();
    const skip = page.locator('a.df-skip-link');
    await expect(skip).toHaveAttribute('href', '#main-content');
    await skip.focus();
    await expect(skip).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(page.locator('#main-content')).toBeFocused();
  });

  test('appearance menu can switch theme and language', async ({ page }) => {
    const before = await getUiState();
    try {
      await gotoApp(page, '/');
      await header.appearance(page).click();
      await page.getByRole('menuitem', { name: /Dark|Dunkel/ }).click();
      await expect.poll(async () => (await getUiState()).body.theme).toBe('dark');
      await expect
        .poll(async () => page.evaluate(() => document.documentElement.getAttribute('data-df-theme')))
        .toBe('dark');
      await header.appearance(page).click();
      await page.getByRole('menuitem', { name: /Deutsch|German/ }).click();
      await expect(page.locator('html')).toHaveAttribute('lang', 'de');
      await expect.poll(async () => (await getUiState()).body.language).toBe('de');
    } finally {
      await patchUiState({ theme: before.body.theme, language: before.body.language });
    }
  });

  test('every UI preference is stored in /api/ui-state and survives a new server port', async ({ page }) => {
    const before = await getUiState();
    const restarted = await startServer({ projectDir: loadState().projectDir });
    try {
      const desired = {
        theme: 'dark' as const,
        language: 'de' as const,
        editorMode: 'markdown' as const,
        editorTab: 'preview' as const,
        chatMode: 'read' as const,
        reviewMode: 'file' as const,
        adrPreviewCollapsed: true as const,
        searchAnswerCollapsed: true as const,
        adrTocCollapsed: false as const,
      };
      const patched = await patchUiState(desired);
      expect(patched.status).toBe(200);
      expect(patched.body).toMatchObject(desired);

      // Same project, new dfcli process, new origin: no localStorage can carry
      // the preference, so the YAML-backed API must.
      const restartedState = await restarted.api<typeof desired>('/api/ui-state');
      expect(restartedState.status).toBe(200);
      expect(restartedState.body).toMatchObject(desired);

      await gotoServer(page, restarted, '/');
      await expect(page.locator('html')).toHaveAttribute('lang', 'de');
      await expect
        .poll(async () => page.evaluate(() => document.documentElement.getAttribute('data-df-theme')))
        .toBe('dark');
    } finally {
      await patchUiState(before.body);
      await restarted.stop();
    }
  });

  test('a fresh bootstrap fragment loads preferences without the defaults warning', async ({ page }) => {
    // Regression: Angular runs app initializers concurrently, so GET
    // /api/ui-state used to race the one-time cookie exchange, answer 401, and
    // always show "UI preferences could not be loaded. Using the defaults."
    const server = await startServer({ deferBootstrap: true });
    try {
      const uiState = page.waitForResponse(response => new URL(response.url()).pathname === '/api/ui-state');
      const bootstrapped = page.waitForResponse(response => new URL(response.url()).pathname === '/api/auth/bootstrap');
      await page.goto(`${server.baseUrl}/#bootstrap=${server.bootstrapToken ?? ''}`);

      expect((await bootstrapped).status()).toBe(200);
      expect((await uiState).status()).toBe(200);

      await expect(page.locator('df-adr-list')).toBeVisible();
      const warning = t('errors.uiState.loadFailed');
      await expect(page.getByText(warning)).toHaveCount(0);
      // The toast lives for four seconds; re-check while it would still be up.
      await page.waitForTimeout(1_000);
      await expect(page.getByText(warning)).toHaveCount(0);
    } finally {
      await server.stop();
    }
  });

  test('remembers the Markdown/WYSIWYG writing surface across reloads', async ({ page }) => {
    const before = await getUiState();
    const created = await createAdr(adrPayload({ title: 'E2E editor surface preference' }));
    const uuid = created.body?.id ?? '';
    try {
      // Settings must not offer a second surface control: the editor owns it.
      await gotoApp(page, '/settings');
      await expect(page.locator('form.settings')).toBeVisible();
      await expect(page.locator('.editor-surface-toggle')).toHaveCount(0);

      await patchUiState({ editorMode: 'wysiwyg' });
      await gotoApp(page, `/adrs/${uuid}/edit`);
      await expect(page.locator('[data-testid="editor-wysiwyg"]')).toBeVisible({ timeout: 20_000 });

      await editor.setSurface(page, 'Markdown');
      await expect.poll(async () => (await getUiState()).body.editorMode).toBe('markdown');
      await expect(page.locator('[data-testid="editor-markdown"]')).toBeVisible({ timeout: 20_000 });

      await page.reload();
      await expect(page.locator('[data-testid="editor-markdown"]')).toBeVisible({ timeout: 20_000 });
      await expect(page.locator('.surface-toggle').getByRole('button', { name: 'Markdown' })).toHaveAttribute('aria-pressed', 'true');

      await editor.setSurface(page, 'WYSIWYG');
      await expect.poll(async () => (await getUiState()).body.editorMode).toBe('wysiwyg');
      await page.reload();
      await expect(page.locator('[data-testid="editor-wysiwyg"]')).toBeVisible({ timeout: 20_000 });
      await expect(page.locator('.surface-toggle').getByRole('button', { name: 'WYSIWYG' })).toHaveAttribute('aria-pressed', 'true');
    } finally {
      await patchUiState({ editorMode: before.body.editorMode });
      const current = await getAdr(uuid);
      if (current.status === 200) {
        await deleteAdr(uuid, current.etag);
      }
    }
  });

  test('remembers the Write/Preview editor tab across reloads', async ({ page }) => {
    const before = await getUiState();
    const created = await createAdr(adrPayload({ title: 'E2E editor tab preference' }));
    const uuid = created.body?.id ?? '';
    try {
      await patchUiState({ editorTab: 'write' });
      await page.setViewportSize({ width: 1000, height: 800 });
      await gotoApp(page, `/adrs/${uuid}/edit`);
      await editor.ensureMarkdown(page);
      const previewTab = page.locator('[data-testid="editor-tab-preview"]');
      await expect(previewTab).toBeVisible();

      await previewTab.click();
      await expect(previewTab).toHaveAttribute('aria-selected', 'true');
      await expect.poll(async () => (await getUiState()).body.editorTab).toBe('preview');

      await page.reload();
      await expect(page.locator('[data-testid="editor-tab-preview"]')).toHaveAttribute('aria-selected', 'true', { timeout: 20_000 });
    } finally {
      await patchUiState({ editorTab: before.body.editorTab });
      const current = await getAdr(uuid);
      if (current.status === 200) {
        await deleteAdr(uuid, current.etag);
      }
    }
  });

  test('settings keeps wrapping hints clear of the next field', async ({ page }) => {
    await page.setViewportSize({ width: 480, height: 900 });
    await gotoApp(page, '/settings');
    await expect(page.locator('form.settings')).toBeVisible();

    const adrField = page.locator('mat-form-field').filter({ has: page.locator('#adrDir') });
    const attachmentField = page.locator('mat-form-field').filter({ has: page.locator('#attachmentMaxSize') });
    const hintBox = await adrField.locator('mat-hint').boundingBox();
    const attachmentBox = await attachmentField.boundingBox();
    expect(hintBox).not.toBeNull();
    expect(attachmentBox).not.toBeNull();
    // A fixed subscript height clipped a wrapping hint and let the next
    // field's outline label draw over it. The hint must end above the next
    // field's top edge.
    expect(hintBox!.y + hintBox!.height).toBeLessThanOrEqual(attachmentBox!.y);
  });
});
