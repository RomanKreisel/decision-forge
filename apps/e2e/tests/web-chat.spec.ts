import { afterAll, beforeAll, expect, test } from '@playwright/test';
import {
  adrPayload,
  clearChatHistory,
  createAdr,
  deleteAdr,
  deleteAiKey,
  getAdr,
  getConfig,
  listAdrs,
  listChanges,
  revertGroup,
  setAiKey,
  updateAdr,
  updateConfig,
  type ConfigBody,
} from '../helpers/api';
import { t } from '../helpers/i18n';
import { dialog, editor, gotoApp } from '../helpers/ui';

/**
 * Web chat journey against the scripted fake provider (offline, deterministic).
 * The drawer is a global slide-over; every step restores the state it changed
 * so the shared project stays usable by the other specs.
 */
test.describe.serial('web chat', () => {
  const EDIT_TARGET_ID = '11111111-1111-4111-8111-111111111111';
  let originalConfig: ConfigBody | null = null;

  async function seedEditTarget(): Promise<void> {
    const current = await getAdr(EDIT_TARGET_ID);
    if (current.status === 200) {
      await deleteAdr(EDIT_TARGET_ID, current.etag);
    }
    const created = await createAdr(
      adrPayload({
        id: EDIT_TARGET_ID,
        status: 'accepted',
        title: 'E2E chat edit target',
        body: '## Context\n\nOriginal context.\n\n## Decision\n\nKeep the original text.',
      }),
    );
    expect(created.status).toBe(200);
  }

  beforeAll(async () => {
    originalConfig = (await getConfig()).body;
  });

  afterAll(async () => {
    // Clearing the conversation also clears the applied-changes journal; every
    // ADR change is reverted or restored inside the spec.
    await clearChatHistory();
    await removeInterviewADR();
    const target = await getAdr(EDIT_TARGET_ID);
    if (target.status === 200) {
      await deleteAdr(EDIT_TARGET_ID, target.etag);
    }
    await deleteAiKey();
    if (originalConfig !== null) {
      const current = await getConfig();
      await updateConfig(
        {
          adrDir: originalConfig.adrDir,
          aiProvider: originalConfig.aiProvider,
          aiKeyScope: originalConfig.aiKeyScope,
          templates: originalConfig.templates ?? [],
          aiEnabled: originalConfig.aiEnabled,
        },
        current.etag,
      );
    }
  });

  /** Enables the scripted fake provider and stores a key so the UI gate opens. */
  async function enableFakeChat(): Promise<void> {
    const config = await getConfig();
    await updateConfig(
      {
        adrDir: config.body.adrDir,
        aiProvider: 'fake',
        templates: config.body.templates ?? [],
        aiEnabled: true,
      },
      config.etag,
    );
    await setAiKey('e2e-fake-key');
  }

  async function removeInterviewADR(): Promise<void> {
    const listing = await listAdrs();
    for (const item of listing.body.items.filter(entry => entry.title === 'E2E interview decision')) {
      const current = await getAdr(item.id);
      await deleteAdr(item.id, current.etag);
    }
  }

  async function openDrawer(page: import('@playwright/test').Page): Promise<void> {
    await page.locator('[data-testid="header-chat"]').click();
    await expect(page.locator('[data-testid="chat-drawer"]')).toBeVisible();
  }

  async function send(page: import('@playwright/test').Page, message: string): Promise<void> {
    await page.locator('[data-testid="chat-input"]').fill(message);
    await page.locator('[data-testid="chat-send"]').click();
  }

  test('hides the assistant toggle while project AI is disabled', async ({ page }) => {
    await gotoApp(page, '/');
    await expect(page.locator('[data-testid="header-chat"]')).toHaveCount(0);
  });

  test('the top bar exposes an assistant toggle while AI is enabled', async ({ page }) => {
    await enableFakeChat();
    await gotoApp(page, '/');
    const toggle = page.locator('[data-testid="header-chat"]');
    const drawer = page.locator('[data-testid="chat-drawer"]');
    await expect(toggle).toBeVisible();
    await expect(toggle).toHaveAttribute('aria-pressed', 'false');
    await expect(toggle.locator('mat-icon')).toHaveText('auto_awesome');

    await toggle.click();
    await expect(drawer).toBeVisible();
    // The top bar owns the toggle; the drawer names the assistant in its heading.
    await expect(drawer.locator('.drawer-header h2')).toHaveText(t('chat.title'));
    await expect(toggle).toHaveAttribute('aria-pressed', 'true');

    await toggle.click();
    await expect(drawer).toHaveCount(0);
    await expect(toggle).toHaveAttribute('aria-pressed', 'false');
  });

  test('the drawer can be popped out into a window and docked back', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await gotoApp(page, '/');
    await expect(page.locator('[data-testid="header-chat"]')).toBeVisible();
    await openDrawer(page);

    // Open, it docks beside the main surface below the top bar, with no scrim:
    // the rest of the app stays interactive in the reduced width.
    const docked = await page.evaluate(() => {
      const drawer = document.querySelector('[data-testid="chat-drawer"]');
      const main = document.querySelector('#main-content');
      const header = document.querySelector('.df-app-header');
      if (drawer === null || main === null || header === null) {
        return null;
      }
      const drawerRect = drawer.getBoundingClientRect();
      const mainRect = main.getBoundingClientRect();
      const headerRect = header.getBoundingClientRect();
      return {
        scrim: document.querySelector('.scrim') !== null,
        drawerLeft: drawerRect.left,
        drawerTop: drawerRect.top,
        drawerRight: drawerRect.right,
        drawerBottom: drawerRect.bottom,
        mainRight: mainRect.right,
        headerBottom: headerRect.bottom,
        viewportWidth: window.innerWidth,
        viewportHeight: window.innerHeight,
      };
    });
    expect(docked).not.toBeNull();
    expect(docked?.scrim).toBe(false);
    expect(docked?.drawerTop ?? 0).toBeGreaterThanOrEqual((docked?.headerBottom ?? 0) + 4);
    expect(docked?.drawerLeft ?? 0).toBeGreaterThanOrEqual((docked?.mainRight ?? 0) + 4);
    expect(docked?.drawerRight ?? 0).toBeLessThanOrEqual((docked?.viewportWidth ?? 0) - 4);
    expect(docked?.drawerBottom ?? 0).toBeLessThanOrEqual((docked?.viewportHeight ?? 0) - 4);

    // Top-bar actions remain reachable while the drawer is open; leave the
    // main window on Settings so the popup has a non-list host context.
    await page.locator('.brand').click();
    await expect(page).toHaveURL(new RegExp('/$'));
    await expect(page.locator('[data-testid="chat-drawer"]')).toBeVisible();
    await page.locator('a.settings-button').click();
    await expect(page).toHaveURL(/\/settings/);
    await expect(page.locator('[data-testid="chat-drawer"]')).toBeVisible();

    const toggle = page.locator('[data-testid="header-chat"]');
    const popupPromise = page.waitForEvent('popup');
    await page.locator('[data-testid="chat-popout"]').click();
    const popup = await popupPromise;
    await popup.waitForLoadState('load');
    await expect(popup).toHaveURL(/\/chat-window\?host=/);
    const popupDrawer = popup.locator('[data-testid="chat-drawer"]');
    await expect(popupDrawer).toBeVisible();
    await expect(popup.locator('[data-testid="chat-popout"]')).toHaveCount(0);
    await expect(popup.locator('[data-testid="chat-dock"]')).toBeVisible();
    await expect(popup.locator('.df-app-header')).toHaveCount(0);
    await expect(page.locator('[data-testid="chat-drawer"]')).toHaveCount(0);
    await expect(toggle).toHaveAttribute('aria-pressed', 'true');
    await expect(toggle).toHaveAttribute('aria-label', t('nav.chatWindow'));

    const capturedContexts: unknown[] = [];
    await popup.route('**/api/ai/chat', async route => {
      const body = route.request().postDataJSON() as { context?: unknown };
      capturedContexts.push(body.context);
      await route.fallback();
    });

    // Chat links still open the ADR in the main window while the popup stays.
    await popup.locator('[data-testid="chat-input"]').fill('adrlink');
    await popup.locator('[data-testid="chat-send"]').click();
    const answer = popup.locator('[data-testid="chat-turn-assistant"]');
    await expect(answer).toBeVisible({ timeout: 20_000 });
    expect(capturedContexts.at(-1)).toEqual({ view: 'settings' });
    await answer.locator(`a[href="/adrs/${EDIT_TARGET_ID}"]`).first().click();
    await expect(page).toHaveURL(new RegExp(`/adrs/${EDIT_TARGET_ID}`));
    await expect(popupDrawer).toBeVisible();

    // Docking is blocked while the popup has a run in flight, with a tooltip
    // explaining why; once the run settles the dock button works again.
    await popup.locator('[data-testid="chat-input"]').fill('slow: wait before docking');
    await popup.locator('[data-testid="chat-send"]').click();
    await expect(popup.locator('[data-testid="chat-streaming"]')).toBeVisible({ timeout: 20_000 });
    const dock = popup.locator('[data-testid="chat-dock"]');
    const close = popup.locator('.close-drawer');
    await expect(dock).toHaveAttribute('aria-disabled', 'true');
    await expect(dock).toHaveAttribute('aria-label', t('chat.dockBusy'));
    await expect(close).toHaveAttribute('aria-disabled', 'true');
    await expect(close).toHaveAttribute('aria-label', t('chat.closeBusy'));
    await expect(popup.locator('[data-testid="chat-streaming"]')).toHaveCount(0, { timeout: 20_000 });
    await expect(dock).not.toHaveAttribute('aria-disabled', 'true');
    const closed = popup.waitForEvent('close');
    await dock.click();
    await closed;

    await expect(page.locator('[data-testid="chat-drawer"]')).toBeVisible();
    await expect(toggle).toHaveAttribute('aria-pressed', 'true');
    await expect(toggle).toHaveAttribute('aria-label', t('nav.chat'));
    await expect(page.locator('[data-testid="chat-turn-assistant"]').last()).toContainText('The slow run finished');
    await clearChatHistory();
  });

  test('blocks popping out while a response is running', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await gotoApp(page, '/');
    await openDrawer(page);

    await send(page, 'slow: keep the drawer docked while running');
    await expect(page.locator('[data-testid="chat-streaming"]')).toBeVisible({ timeout: 20_000 });
    const popout = page.locator('[data-testid="chat-popout"]');
    await expect(popout).toHaveAttribute('aria-disabled', 'true');
    await expect(popout).toHaveAttribute('aria-label', t('chat.popoutBusy'));
    await expect(page.locator('[data-testid="chat-streaming"]')).toHaveCount(0, { timeout: 20_000 });
    await expect(popout).not.toHaveAttribute('aria-disabled', 'true');
    await expect(popout).toHaveAttribute('aria-label', t('chat.popout'));
    await clearChatHistory();
  });

  test('lets the user change the chat model from the drawer and persists it project-wide', async ({ page }) => {
    await enableFakeChat();
    const original = await getConfig();
    const originalModel = original.body.aiChatModel;
    const nextModel = 'openai/e2e-chat-model-picker';
    try {
      await gotoApp(page, '/');
      await openDrawer(page);

      // The header model chip opens a picker seeded with the configured model.
      await page.locator('[data-testid="chat-model-button"]').click();
      const input = page.locator('[data-testid="chat-model-input"]');
      await expect(input).toBeVisible();
      await expect(input).toHaveValue(originalModel);

      // Manual IDs stay possible without a provider catalog (the fake provider
      // has none), and applying closes the panel and updates the header.
      await input.fill(nextModel);
      await page.locator('[data-testid="chat-model-apply"]').click();
      await expect(page.locator('[data-testid="chat-model-panel"]')).toHaveCount(0);
      await expect(page.locator('[data-testid="chat-model"]')).toHaveText(nextModel);

      // The choice is project-wide config, not drawer-local state.
      await expect.poll(async () => (await getConfig()).body.aiChatModel).toBe(nextModel);
      // Changing the chat model must not change the ADR-summary model.
      expect((await getConfig()).body.aiSummaryModel).toBe(original.body.aiSummaryModel);
      await page.reload();
      await openDrawer(page);
      await expect(page.locator('[data-testid="chat-model"]')).toHaveText(nextModel);
    } finally {
      // Restore the model for the rest of the serial suite.
      const current = await getConfig();
      await updateConfig(
        {
          adrDir: current.body.adrDir,
          aiProvider: current.body.aiProvider,
          templates: current.body.templates ?? [],
          aiEnabled: current.body.aiEnabled,
          aiEmbeddingModel: current.body.aiEmbeddingModel,
          aiChatModel: originalModel,
          aiSummaryModel: current.body.aiSummaryModel,
          aiChatSystemPrompt: current.body.aiChatSystemPrompt,
          aiWebSearchProvider: current.body.aiWebSearchProvider,
        },
        current.etag,
      );
    }
  });

  test('an adr:// link in an answer opens the ADR read view', async ({ page }) => {
    // The scripted answer links the fixed edit-target UUID (both as markdown
    // link and bare reference); clicking it must navigate to the read view
    // while the drawer stays open.
    await enableFakeChat();
    await gotoApp(page, '/');
    await openDrawer(page);

    await send(page, 'adrlink');
    const answer = page.locator('[data-testid="chat-turn-assistant"]');
    await expect(answer).toBeVisible();
    // Non-ASCII content must survive streaming: answers are chunked into
    // deltas and each delta is JSON-encoded on its own, so a rune split across
    // chunks would surface as replacement characters (regression: the em dash
    // rendered as three U+FFFD).
    await expect(answer).toContainText('—');
    // The renderer rewrites adr:// references to the app's read route (the
    // TOAST UI sanitizer strips unknown-scheme hrefs); the click is
    // intercepted and routed through the SPA. The fixtures use the canonical
    // `adr://<uuid>/<slug>.md` shape that tools and ADR bodies emit — a bare
    // `adr://<uuid>`-only matcher missed real model answers.
    const markdownLink = answer.locator(`a[href="/adrs/${EDIT_TARGET_ID}"]`).first();
    await expect(markdownLink).toBeVisible();
    await expect(markdownLink).toHaveText('AI as a gated capability');

    // The bare canonical reference in running text is a link too.
    const bareLink = answer
      .locator(`a[href="/adrs/${EDIT_TARGET_ID}"]`)
      .filter({ hasText: `adr://${EDIT_TARGET_ID}/ai-as-an-optional-feature.md` });
    await expect(bareLink).toBeVisible();

    await markdownLink.click();
    await expect(page).toHaveURL(new RegExp(`/adrs/${EDIT_TARGET_ID}`));
    await expect(page.locator('[data-testid="chat-drawer"]')).toBeVisible();

    // The bare reference opens the same ADR (shared click handling).
    await bareLink.click();
    await expect(page).toHaveURL(new RegExp(`/adrs/${EDIT_TARGET_ID}`));

    // The conversation persists server-side; drop these turns so the next
    // test starts with an empty transcript.
    await clearChatHistory();
  });

  test('chat text can be selected and copied with the keyboard', async ({ page }) => {
    await enableFakeChat();
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await gotoApp(page, '/');
    await openDrawer(page);

    await send(page, 'adrlink');
    await expect(page.locator('[data-testid="chat-turn-assistant"]')).toBeVisible();
    // Let the run finish: the final history reload must not swap the bubble
    // while the pointer is dragging a selection.
    await expect(page.locator('[data-testid="chat-streaming"]')).toHaveCount(0);

    // No copy buttons anywhere: selection + Ctrl+C is the only copy path.
    await expect(page.locator('[data-testid="chat-copy"]')).toHaveCount(0);

    async function dragSelect(locator: import('@playwright/test').Locator): Promise<void> {
      const box = await locator.evaluate((element) => {
        const range = document.createRange();
        range.selectNodeContents(element);
        const rect = range.getBoundingClientRect();
        return { x: rect.x, y: rect.y, width: rect.width, height: rect.height };
      });
      await page.mouse.move(box.x + box.width + 8, box.y + box.height / 2);
      await page.mouse.down();
      await page.mouse.move(box.x - 4, box.y + box.height / 2, { steps: 10 });
      await page.mouse.up();
    }

    // Own message.
    await dragSelect(page.locator('[data-testid="chat-turn-user"] .bubble').first());
    await expect.poll(() => page.evaluate(() => window.getSelection()?.toString() ?? '')).toBe('adrlink');
    // Regression: the selection colours equalled the bubble colours, so the
    // selection existed but was invisible.
    const selectionStyles = await page.evaluate(() => {
      const bubble = document.querySelector('[data-testid="chat-turn-user"] .bubble');
      if (bubble === null) {
        return null;
      }
      const picked = getComputedStyle(bubble, '::selection');
      return { selected: picked.backgroundColor, surface: getComputedStyle(bubble).backgroundColor };
    });
    expect(selectionStyles).not.toBeNull();
    expect(selectionStyles?.selected).not.toBe(selectionStyles?.surface);
    await page.keyboard.press('ControlOrMeta+c');
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe('adrlink');

    // Assistant answer (inside the markdown viewer).
    await dragSelect(page.locator('[data-testid="chat-turn-assistant"] .chat-markdown-host p').first());
    const answerSelection = await page.evaluate(() => window.getSelection()?.toString() ?? '');
    expect(answerSelection.length).toBeGreaterThan(0);
    await page.keyboard.press('ControlOrMeta+c');
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(answerSelection);

    await clearChatHistory();
  });

  test('a selection survives streaming updates inside the answer', async ({ page }) => {
    await enableFakeChat();
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    await gotoApp(page, '/');
    await openDrawer(page);

    await send(page, 'slow: please take your time');
    const streamingText = page.locator('[data-testid="chat-streaming"] .chat-markdown-host p').first();
    await expect(streamingText).toBeVisible({ timeout: 20_000 });
    await expect(streamingText).toContainText('Taking my time');

    // Select part of the streaming answer, then let more deltas arrive: the
    // renderer must pause instead of replacing the selected nodes.
    const box = await streamingText.evaluate((element) => {
      const range = document.createRange();
      range.selectNodeContents(element);
      const rect = range.getBoundingClientRect();
      return { x: rect.x, y: rect.y, width: rect.width, height: rect.height };
    });
    await page.mouse.move(box.x + box.width + 4, box.y + box.height / 2);
    await page.mouse.down();
    await page.mouse.move(box.x - 2, box.y + box.height / 2, { steps: 8 });
    await page.mouse.up();
    const selected = await page.evaluate(() => window.getSelection()?.toString() ?? '');
    expect(selected).toContain('Taking my time');

    await page.waitForTimeout(1800); // at least two streaming steps
    await expect.poll(() => page.evaluate(() => window.getSelection()?.toString() ?? '')).toBe(selected);
    await page.keyboard.press('ControlOrMeta+c');
    await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(selected);

    // Collapsing the selection flushes the deferred content; the run then
    // completes and the persisted turn carries the final answer.
    await page.locator('[data-testid="chat-input"]').click();
    await expect(page.locator('[data-testid="chat-streaming"]')).toHaveCount(0, { timeout: 20_000 });
    await expect(page.locator('[data-testid="chat-turn-assistant"]').last()).toContainText('The slow run finished');
    await clearChatHistory();
  });

  test('keeps the composer focused after sending a message', async ({ page }) => {
    await enableFakeChat();
    await gotoApp(page, '/');
    await openDrawer(page);

    const input = page.locator('[data-testid="chat-input"]');
    await input.click();
    await input.fill('adrlink');
    await page.keyboard.press('Enter');
    await expect(input).toHaveValue('');

    // Regression: disabling the textarea while the answer streams moved focus
    // to the body, so the user had to click back in for every follow-up.
    await expect(input).toBeFocused();
    await expect(input).toBeEnabled();
    await expect(page.locator('[data-testid="chat-turn-assistant"]')).toBeVisible();
    await expect(page.locator('[data-testid="chat-streaming"]')).toHaveCount(0, { timeout: 20000 });
    await expect(input).toBeFocused();

    // Typing a follow-up works without clicking the field again.
    await page.keyboard.type('follow-up');
    await expect(input).toHaveValue('follow-up');

    await clearChatHistory();
  });

  test('keeps focus after clicking send and drains a queued Ctrl+Enter message', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await gotoApp(page, '/');
    await openDrawer(page);

    const input = page.locator('[data-testid="chat-input"]');
    await input.fill('slow');
    await page.getByTestId('chat-send').click();
    await expect(input).toBeFocused();
    await expect(page.getByTestId('chat-streaming')).toBeVisible();

    await input.fill('calc: queued follow-up');
    await page.keyboard.press('Control+Enter');
    await expect(page.getByTestId('chat-queue-item')).toHaveCount(1);
    await expect(page.getByTestId('chat-queue')).toContainText('calc: queued follow-up');
    await expect(input).toBeFocused();
    await expect(input).toHaveValue('');
    await expect(page.locator('.composer-hint')).toContainText('Ctrl+Enter');

    // The slow run finishes, then the queued message becomes the next user turn.
    await expect(page.locator('[data-testid="chat-turn-user"]').last()).toContainText('calc: queued follow-up', { timeout: 30_000 });
    await expect(page.getByTestId('chat-queue')).toHaveCount(0);
    await expect(page.getByTestId('chat-streaming')).toHaveCount(0, { timeout: 20_000 });

    await clearChatHistory();
  });

  test('explains a historical run that hit the retired tool-call limit', async ({ page }) => {
    await enableFakeChat();
    // Transcripts persisted before the per-run tool-call budget was removed
    // still carry a tool_limit error on their assistant turn. The SPA keeps a
    // dedicated message for it even though the backend no longer emits the code.
    await page.route('**/api/ai/chat', async (route) => {
      const body = [
        'event: run.started',
        'data: {"type":"run.started","model":"fake-model"}',
        '',
        'event: run.error',
        'data: {"type":"run.error","error":{"code":"tool_limit","message":"run exceeded the limit of 20 tool calls"}}',
        '',
        '',
      ].join('\n');
      await route.fulfill({ status: 200, headers: { 'Content-Type': 'text/event-stream' }, body });
    });
    await gotoApp(page, '/');
    await openDrawer(page);
    await send(page, 'a very broad question');
    const turn = page.locator('[data-testid="chat-turn-assistant"]').last();
    await expect(turn).toContainText(t('errors.chat.toolLimit'));
    await page.unroute('**/api/ai/chat');
    await clearChatHistory();
  });

  test('explains a run whose working context filled and points at a follow-up', async ({ page }) => {
    await enableFakeChat();
    // The backend keeps applied changes when the working context fills, so a
    // follow-up message continues in a fresh context; the old "start a new
    // conversation" advice was wrong.
    await page.route('**/api/ai/chat', async (route) => {
      const body = [
        'event: run.started',
        'data: {"type":"run.started","model":"fake-model"}',
        '',
        'event: run.error',
        'data: {"type":"run.error","error":{"code":"context_budget","message":"working context is full (302510 characters after compaction); applied changes are kept; send a follow-up message to continue with a fresh working context"}}',
        '',
        '',
      ].join('\n');
      await route.fulfill({ status: 200, headers: { 'Content-Type': 'text/event-stream' }, body });
    });
    await gotoApp(page, '/');
    await openDrawer(page);
    await send(page, 'a very large batch');
    const turn = page.locator('[data-testid="chat-turn-assistant"]').last();
    await expect(turn).toContainText(t('errors.chat.contextBudget'));
    await expect(turn).toContainText('send a follow-up message');
    await expect(turn).not.toContainText('start a new conversation');
    await page.unroute('**/api/ai/chat');
    await clearChatHistory();
  });

  test('docks the drawer beside the ADR list without covering its sticky header', async ({ page }) => {
    // Regression: Material's StickyStyler gives sticky header cells an inline
    // z-index of 100 and the old modal drawer overlapped them. The docked
    // layout keeps the list and the table header entirely left of the drawer.
    await enableFakeChat();
    // The list only overflows (and Material only applies sticky classes) with
    // enough rows; the fresh project starts empty.
    const seeded: Array<{ uuid: string; etag: string }> = [];
    for (let index = 0; index < 14; index += 1) {
      const created = await createAdr(adrPayload({ title: `E2E stacking filler ${String(index)}` }));
      expect(created.status).toBe(200);
      seeded.push({ uuid: created.body.id, etag: created.etag });
    }
    await gotoApp(page, '/');
    await expect(page.locator('[data-testid="header-chat"]')).toBeVisible();
    // Wait for the seeded rows before measuring: a list that is still loading
    // has no sticky header yet, and the geometry probe would return null.
    await expect(page.locator('.list-body')).toContainText('E2E stacking filler 13');
    await openDrawer(page);

    // Scroll the list so Material applies the sticky header state before the
    // geometry assertions. Seed writes can arrive as a debounced corpus.changed
    // SSE event after the page opens, briefly reloading the list into a
    // skeleton; keep probing until the table, sticky header, and drawer are all
    // present at the same time rather than measuring mid-refresh.
    const probeLayout = () => page.evaluate(() => {
      const listBody = document.querySelector('.list-body');
      if (listBody !== null) {
        listBody.scrollTop = listBody.scrollHeight;
      }
      const drawer = document.querySelector('[data-testid="chat-drawer"]');
      const sticky = document.querySelector('th.mat-mdc-table-sticky');
      const composer = document.querySelector('[data-testid="chat-drawer"] .composer');
      const messageList = document.querySelector('[data-testid="chat-drawer"] .message-list');
      if (drawer === null || sticky === null || composer === null || messageList === null || listBody === null) {
        return null;
      }
      return {
        drawerLeft: drawer.getBoundingClientRect().left,
        headerRight: sticky.getBoundingClientRect().right,
        drawerBottom: drawer.getBoundingClientRect().bottom,
        composerBottom: composer.getBoundingClientRect().bottom,
        viewportHeight: window.innerHeight,
        documentHeight: document.documentElement.scrollHeight,
        messageOverflow: getComputedStyle(messageList).overflowY,
        listScrolls: listBody.scrollHeight > listBody.clientHeight,
        scrim: document.querySelector('.scrim') !== null,
      };
    });
    let layout: Awaited<ReturnType<typeof probeLayout>> = null;
    await expect.poll(async () => {
      layout = await probeLayout();
      return layout !== null;
    }, { timeout: 10_000 }).toBe(true);
    expect(layout).not.toBeNull();
    expect(layout?.scrim).toBe(false);
    expect(layout?.headerRight ?? 0).toBeLessThanOrEqual((layout?.drawerLeft ?? 0) + 1);
    // Regression: with a long ADR list the document grew to the list's height,
    // so the chat composer ended up at the very bottom of the page. Only the
    // list may scroll; the drawer and composer stay inside the viewport, and
    // the transcript has its own scroll container.
    expect(layout?.documentHeight ?? 0).toBeLessThanOrEqual((layout?.viewportHeight ?? 0) + 1);
    expect(layout?.drawerBottom ?? 0).toBeLessThanOrEqual((layout?.viewportHeight ?? 0) + 1);
    expect(layout?.composerBottom ?? 0).toBeLessThanOrEqual((layout?.viewportHeight ?? 0) + 1);
    expect(layout?.listScrolls).toBe(true);
    expect(layout?.messageOverflow).toBe('auto');

    for (const { uuid, etag } of seeded) {
      await deleteAdr(uuid, etag);
    }
  });

  test('keeps the settings save bar inside the content pane with the drawer open', async ({ page }) => {
    await enableFakeChat();
    await gotoApp(page, '/settings');
    await expect(page.locator('.floating-save')).toBeVisible();
    await openDrawer(page);
    await expect(page.locator('[data-testid="chat-drawer"]')).toBeVisible();

    // The shell's chat-open class and the drawer render in the same update,
    // but style/layout can settle a tick later on slower runners. Poll the
    // geometry instead of sampling once right after the drawer becomes visible.
    await expect
      .poll(async () => {
        const rects = await page.evaluate(() => {
          const save = document.querySelector('.floating-save')?.getBoundingClientRect();
          const drawer = document.querySelector('[data-testid="chat-drawer"]')?.getBoundingClientRect();
          return {
            saveRight: save?.right ?? Number.POSITIVE_INFINITY,
            drawerLeft: drawer?.left ?? 0,
          };
        });
        return rects.saveRight <= rects.drawerLeft + 1;
      })
      .toBe(true);
  });

  test('opens the drawer and streams a tool-answer turn', async ({ page }) => {
    await enableFakeChat();
    const seeded = await createAdr(
      adrPayload({
        id: EDIT_TARGET_ID,
        status: 'accepted',
        title: 'E2E chat edit target',
        body: '## Context\n\nOriginal context.\n\n## Decision\n\nKeep the original text.',
      }),
    );
    expect(seeded.status).toBe(200);
    // A draft in the same corpus: RAG defaults to accepted decisions, so this
    // row must not appear in the default search results.
    const draft = await createAdr(
      adrPayload({
        title: 'E2E chat draft target',
        status: 'proposed',
        body: '## Context\n\nDraft context.\n\n## Decision\n\nA draft decision.',
      }),
    );
    expect(draft.status).toBe(200);

    await gotoApp(page, '/');
    await expect(page.locator('[data-testid="header-chat"]')).toBeVisible();
    await openDrawer(page);

    // The search script answers through the retrieval tool; its results are
    // rendered as a clickable list under the tool chip. The query matches the
    // "## Decision" heading, so every accepted ADR in the corpus is a hit.
    await send(page, 'search: relevant decisions');
    await expect(page.locator('[data-testid="chat-turn-user"]')).toHaveCount(1);
    await expect(page.locator('[data-testid="chat-turn-assistant"]')).toBeVisible();

    // The tool call starts collapsed; expanding reveals the chip and results.
    const group = page.getByTestId('chat-tool-group-toggle').first();
    await expect(group).toContainText('1 tool call');
    await group.click();
    const chip = page.locator('[data-testid="chat-tool-chip"]').first();
    await expect(chip).toContainText(t('chat.tool.searchAdrs'));
    await expect(chip).not.toContainText('decision-forge.');

    await page.locator('[data-testid="chat-tool-chip"] .chip-button').first().click();
    await expect(page.locator('[data-testid="chat-tool-results"] li').first()).toBeVisible();
    await expect(page.locator('[data-testid="chat-tool-results"]')).toContainText('E2E chat edit target');
    await expect(page.locator('[data-testid="chat-tool-results"]')).not.toContainText('E2E chat draft target');
    // The header reports prompt size against the model window.
    await expect(page.getByTestId('chat-context-usage')).toContainText('%');

    // Result rows that point at an ADR are links (regression: the list was
    // plain text, so the ADR behind a search hit was unreachable).
    const resultLink = page.locator('[data-testid="chat-tool-result-link"]').first();
    await expect(resultLink).toBeVisible();

    // Dark mode readability: the TOAST UI viewer stylesheet hardcodes #222
    // text; in dark bubbles that is unreadable. The chat viewer must follow
    // the app's theme tokens instead.
    await page.emulateMedia({ colorScheme: 'dark' });
    const markdownColor = await page
      .locator('[data-testid="chat-turn-assistant"] .chat-markdown-host p')
      .first()
      .evaluate((element) => getComputedStyle(element).color);
    expect(markdownColor).not.toBe('rgb(34, 34, 34)');
    await page.emulateMedia({ colorScheme: 'light' });

    // The conversation persists server-side; reopening the drawer restores it.
    await page.locator('.close-drawer').click();
    await expect(page.locator('[data-testid="chat-drawer"]')).toHaveCount(0);
    await openDrawer(page);
    await expect(page.locator('[data-testid="chat-turn-user"]')).toHaveCount(1);
    await expect(page.locator('[data-testid="chat-turn-assistant"]')).toBeVisible();

    // A search hit opens its ADR read view (drawer stays open).
    await page.getByTestId('chat-tool-group-toggle').first().click();
    await page.locator('[data-testid="chat-tool-chip"] .chip-button').first().click();
    await page.locator('[data-testid="chat-tool-result-link"]', { hasText: 'E2E chat edit target' }).click();
    await expect(page).toHaveURL(new RegExp(`/adrs/${EDIT_TARGET_ID}`));
    await expect(page.locator('[data-testid="chat-drawer"]')).toBeVisible();

    // Drop the draft so later specs see the same corpus as before.
    await deleteAdr(draft.body.id, draft.etag);
  });

  test('evaluates arithmetic through the calculate tool', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await gotoApp(page, '/');
    await openDrawer(page);

    // Regression: the parser rejected `+` and `-` at the top level, so plain
    // sums failed in the chat. The script calls the tool with both broken
    // shapes; the chips carry the expression and its result, which is the
    // tool's own evaluation, not the scripted final text.
    await send(page, 'calc: add the two estimates');
    await expect(page.locator('[data-testid="chat-streaming"]')).toHaveCount(0, { timeout: 15_000 });

    // Consecutive calls collapse into one group; expanding it reveals the
    // individual chips and their result recaps.
    const group = page.getByTestId('chat-tool-group-toggle');
    await expect(group).toContainText(t('chat.tool.group', { count: 2 }));
    await expect(page.getByTestId('chat-tool-group-timer')).toContainText('s');
    await group.click();
    const chips = page.locator('[data-testid="chat-tool-chip"]');
    await expect(chips).toHaveCount(2);
    await expect(chips.first()).not.toHaveClass(/failed/);
    await expect(chips.first()).toContainText(t('chat.tool.calculate'));
    await expect(chips.first()).toContainText('18000 + 14000');
    await expect(chips.nth(1)).toContainText('5 * 3 - 2');
    const timers = page.getByTestId('chat-tool-timer');
    await expect(timers).toHaveCount(2);
    await expect(timers.first()).toContainText('s');

    // The transcript stores the result recap, so reopening the conversation
    // shows what the tool actually returned for each expression. The group
    // starts collapsed again after the reload.
    await page.reload();
    await openDrawer(page);
    await expect(group).toContainText(t('chat.tool.group', { count: 2 }));
    await expect(page.getByTestId('chat-tool-group-timer')).toContainText('s');
    await group.click();
    const persisted = page.locator('[data-testid="chat-tool-chip"]');
    await expect(persisted).toHaveCount(2);
    await expect(persisted.first()).toContainText('18000 + 14000 = 32000');
    await expect(persisted.nth(1)).toContainText('5 * 3 - 2 = 13');
    await expect(page.getByTestId('chat-tool-timer')).toHaveCount(2);

    await clearChatHistory();
  });

  test('keeps tool calls between the text parts that surrounded them', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await seedEditTarget();
    await gotoApp(page, '/');
    await openDrawer(page);

    // Regression: the transcript stored text and tools separately, so every
    // chip rendered above the whole answer. The scripted run streams text,
    // runs one tool, then streams more text.
    await send(page, 'ordered-parts: show the timeline');
    await expect(page.locator('[data-testid="chat-streaming"]')).toHaveCount(0, { timeout: 20_000 });

    const orderOf = (turn: import('@playwright/test').Locator) => turn.evaluate((element) => {
      const entries: string[] = [];
      for (const child of Array.from(element.children)) {
        if (
          child.matches('[data-testid="chat-tool-group"]')
          || child.querySelector('[data-testid="chat-tool-group-toggle"]') !== null
          || child.matches('[data-testid="chat-tool-chip"]')
          || child.querySelector('[data-testid="chat-tool-chip"]') !== null
        ) {
          entries.push('tool');
          continue;
        }
        const text = child.querySelector('.chat-markdown-host')?.textContent?.trim() ?? '';
        if (text.startsWith('Before the tool')) {
          entries.push('before');
        } else if (text !== '') {
          entries.push('after');
        }
      }
      return entries;
    });

    const live = page.locator('[data-testid="chat-turn-assistant"]').last();
    await page.getByTestId('chat-tool-group-toggle').last().click();
    await expect(live.locator('[data-testid="chat-tool-chip"]')).toHaveCount(1);
    expect(await orderOf(live)).toEqual(['before', 'tool', 'after']);
    await expect(live).toContainText('Before the tool.');
    await expect(live).toContainText('After the tool.');
    await expect(live).toContainText('Timeline complete.');

    // The timeline is persisted, so reopening the conversation keeps the order.
    await page.reload();
    await openDrawer(page);
    const reloaded = page.locator('[data-testid="chat-turn-assistant"]').last();
    await expect(reloaded).toBeVisible();
    await page.getByTestId('chat-tool-group-toggle').last().click();
    await expect(reloaded.locator('[data-testid="chat-tool-chip"]')).toHaveCount(1);
    expect(await orderOf(reloaded)).toEqual(['before', 'tool', 'after']);

    await clearChatHistory();
  });

  test('shows why a tool failed, while streaming and after a reload', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await gotoApp(page, '/');
    await openDrawer(page);

    // The fail script looks up a missing ADR. It pauses between events, so
    // the failed chip is observable before the final answer replaces it.
    await send(page, 'fail: unknown decision');

    const liveChip = page.locator('[data-testid="chat-streaming"] [data-testid="chat-tool-chip"]').first();
    await expect(liveChip).toHaveClass(/failed/);
    await expect(liveChip.locator('mat-icon').first()).toHaveText('error_outline');
    // The chip keeps its action label; the failure detail lives behind the chip
    // inside a bordered panel, not as free-floating red text.
    await expect(liveChip).toContainText(t('chat.tool.readAdr'));
    await expect(page.locator('[data-testid="chat-streaming"] [data-testid="chat-tool-error"]')).toHaveCount(0);
    await liveChip.locator('.chip-button').click();
    await expect(page.locator('[data-testid="chat-streaming"] [data-testid="chat-tool-error"]')).toContainText(
      'no ADR with UUID prefix',
    );

    // The persisted turn keeps both fields, so closing and reopening the
    // drawer (history reload) still explains the failure.
    await expect(page.locator('[data-testid="chat-streaming"]')).toHaveCount(0, { timeout: 15_000 });
    const failedChip = page.locator('[data-testid="chat-tool-chip"].failed').first();
    await expect(failedChip).toBeVisible();
    await expect(page.locator('[data-testid="chat-tool-error"]')).toHaveCount(0);
    await failedChip.locator('.chip-button').click();
    await expect(page.locator('[data-testid="chat-tool-error"]')).toContainText('no ADR with UUID prefix');

    await page.locator('.close-drawer').click();
    await openDrawer(page);
    const reloadedChip = page.locator('[data-testid="chat-tool-chip"].failed').first();
    await expect(reloadedChip).toBeVisible();
    await expect(page.locator('[data-testid="chat-tool-error"]')).toHaveCount(0);
    await reloadedChip.locator('.chip-button').click();
    await expect(page.locator('[data-testid="chat-tool-error"]')).toContainText('no ADR with UUID prefix');

    await clearChatHistory();
  });

  test('shows the typing indicator while streaming and supports cancelling', async ({ page }) => {
    await gotoApp(page, '/');
    await openDrawer(page);

    // The slow script sleeps between steps, so the typing dots stay visible.
    await send(page, 'slow: take your time answering');
    await expect(page.locator('[data-testid="chat-typing"]')).toBeVisible();
    // While the answer streams, the animated dots remain at the end of the
    // visible text (regression: they vanished with the first delta).
    await expect(page.locator('[data-testid="chat-streaming"] .chat-markdown-host')).toContainText('Taking my time', { timeout: 20_000 });
    await expect(page.locator('[data-testid="chat-typing"]')).toBeVisible();

    await page.locator('[data-testid="chat-cancel"]').click();
    await expect(page.locator('[data-testid="chat-streaming"]')).toHaveCount(0);
    await expect(page.locator('[data-testid="chat-typing"]')).toHaveCount(0);
    await expect(page.locator('[data-testid="chat-run-notice"]')).toContainText(t('errors.chat.cancelled'));

    // The partial assistant turn is persisted with the cancelled mark.
    await expect(page.locator('[data-testid="chat-turn-assistant"]').last()).toBeVisible();
    await expect(page.locator('[data-testid="chat-input"]')).toBeEnabled();
  });

  test('applies a change immediately without duplicating change actions in chat', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await gotoApp(page, '/');
    await openDrawer(page);

    await send(page, 'edit: rework the decision body of the target ADR');
    // The write already happened: there is no proposal or second apply gesture.
    await expect.poll(async () => (await getAdr(EDIT_TARGET_ID)).body.body).toContain('WAL mode enabled');

    // The conversation no longer renders change cards or the applied-changes
    // panel; the Changes tab is the single review surface.
    await expect(page.locator('[data-testid="chat-change-card"]')).toHaveCount(0);
    await expect(page.getByTestId('chat-changes-toggle')).toHaveCount(0);
    await expect(page.locator('[data-testid="chat-changes-panel"]')).toHaveCount(0);

    // The applied change is still in the journal and visible on /changes.
    const group = (await listChanges()).body.groups.find(entry =>
      entry.records.some(record => record.adrUuid === EDIT_TARGET_ID),
    );
    expect(group).toBeTruthy();
    await gotoApp(page, '/changes');
    await expect(page.getByTestId('changes-page')).toBeVisible();
    await expect(page.locator('[data-testid^="changes-state-"]').first()).toBeVisible();

    // Restore the ADR for the serial suite through the same journal API.
    const reverted = await revertGroup(group!.id);
    expect(reverted.status).toBe(200);
    await expect.poll(async () => (await getAdr(EDIT_TARGET_ID)).body.body).toContain('Keep the original text.');
  });

  test('read mode hides write actions and refuses the scripted write', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await gotoApp(page, '/');
    await openDrawer(page);

    const readMode = page.getByTestId('chat-mode-read');
    const editMode = page.getByTestId('chat-mode-edit');
    await expect(editMode).toBeVisible();
    await readMode.click();
    await expect(readMode).toHaveAttribute('aria-pressed', 'true');

    await send(page, 'edit: try to change the target in read mode');
    await expect(page.locator('[data-testid="chat-turn-assistant"]').last()).toBeVisible({ timeout: 20_000 });
    await expect(page.locator('[data-testid="chat-streaming"]')).toHaveCount(0, { timeout: 20_000 });
    await expect(page.locator('[data-testid="chat-change-card"]')).toHaveCount(0);
    await expect.poll(async () => (await getAdr(EDIT_TARGET_ID)).body.body).toContain('Keep the original text.');

    // Edit mode restores the write tools for the next run.
    await editMode.click();
    await expect(editMode).toHaveAttribute('aria-pressed', 'true');
  });

  test('the dirty-target dialog protects the open ADR and can save-and-retry', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await seedEditTarget();
    await gotoApp(page, `/adrs/${EDIT_TARGET_ID}_e2e-chat-edit-target/edit`);
    await editor.ensureMarkdown(page);
    await expect(editor.host(page)).toBeVisible();
    await expect(editor.host(page)).toContainText('Keep the original text.', { timeout: 20_000 });
    await editor.typeAtEndUntilDirty(page, '\nUnsaved local note');
    await openDrawer(page);

    await send(page, 'edit: rework the decision body of the target ADR');
    const dirtyDialog = dialog(page);
    await expect(dirtyDialog).toBeVisible({ timeout: 20_000 });
    await expect(dirtyDialog).toContainText('E2E chat edit target');

    // The whole editor shell is inert while the write tool is running, not
    // just the save button.
    await expect(page.locator('form.editor-shell-form')).toHaveAttribute('inert', '');
    await expect(page.getByTestId('editor-agent-writing')).toBeVisible();
    await expect(page.getByTestId('chat-agent-writing')).toBeVisible();

    await dirtyDialog.getByTestId('dirty-target-cancel').click();
    await expect(dirtyDialog).toHaveCount(0);
    await expect(page.locator('[data-testid="chat-streaming"]')).toHaveCount(0, { timeout: 20_000 });
    await expect.poll(async () => (await getAdr(EDIT_TARGET_ID)).body.body).toContain('Keep the original text.');
    await expect(page.locator('[data-testid="chat-change-card"]')).toHaveCount(0);

    // Saving the open ADR and retrying leaves the change refused until the
    // model re-reads; no group is written against the stale editor content.
    await send(page, 'edit: retry the dirty target change');
    const retryDialog = dialog(page);
    await expect(retryDialog).toBeVisible({ timeout: 20_000 });
    await retryDialog.getByTestId('dirty-target-save').click();
    // Let the retry settle: expanding a chip while the run is still streaming
    // can lose the expansion when the persisted turn replaces the live one.
    await expect(page.locator('[data-testid="chat-streaming"]')).toHaveCount(0, { timeout: 20_000 });
    // Scope to the retry's answer: the cancelled first attempt may also have
    // rendered a tool error in the transcript. The failure detail lives behind
    // the chip in this branch's grouped tool-call UI.
    const retryAnswer = page.locator('[data-testid="chat-turn-assistant"]').last();
    const failedWrite = retryAnswer.locator('[data-testid="chat-tool-chip"].failed').first();
    await expect(failedWrite).toBeVisible({ timeout: 20_000 });
    await failedWrite.locator('.chip-button').click();
    await expect(retryAnswer.locator('[data-testid="chat-tool-error"]')).toContainText(/re-read|retry|saved/i);
    await expect.poll(async () => (await getAdr(EDIT_TARGET_ID)).body.body).toContain('Keep the original text.');
  });

  test('the interview asks inline questions and creates the ADR from the answers', async ({ page }) => {
    await enableFakeChat();
    await removeInterviewADR();
    await clearChatHistory();
    await gotoApp(page, '/');
    await openDrawer(page);

    await send(page, 'interview: create an ADR for the E2E suite');

    const card = page.getByTestId('chat-ask-user');
    await expect(card).toBeVisible({ timeout: 20_000 });
    await expect(page.getByTestId('chat-ask-user-question')).toContainText('What problem does this decision address?');
    await expect(page.getByTestId('chat-ask-user-text')).toBeVisible();

    await page.getByTestId('chat-ask-user-option-0').click();
    await page.getByTestId('chat-ask-user-text').fill('The integration kept timing out.');

    // The draft is app state, not card-local state: closing and reopening the
    // drawer keeps the selected option and typed text.
    await page.locator('.close-drawer').click();
    await expect(page.getByTestId('chat-drawer')).toHaveCount(0);
    await openDrawer(page);
    await expect(card).toBeVisible();
    await expect(page.getByTestId('chat-ask-user-text')).toHaveValue('The integration kept timing out.');
    await expect(page.getByTestId('chat-ask-user-option-0').locator('input')).toBeChecked();

    await page.getByTestId('chat-ask-user-submit').click();

    await expect(card).toBeVisible({ timeout: 20_000 });
    await expect(page.getByTestId('chat-ask-user-question')).toContainText('Which qualities matter most?');
    await expect(page.getByTestId('chat-ask-user-checkboxes')).toBeVisible();
    await page.getByTestId('chat-ask-user-option-0').click();
    await page.getByTestId('chat-ask-user-option-1').click();
    await page.getByTestId('chat-ask-user-submit').click();

    await expect(card).toHaveCount(0, { timeout: 20_000 });
    await expect(page.locator('[data-testid="chat-turn-assistant"]').last()).toContainText('created the ADR from the interview answers');

    const listing = await listAdrs();
    const created = listing.body.items.find(item => item.title === 'E2E interview decision');
    expect(created).toBeTruthy();
    const current = await getAdr(created!.id);
    expect(current.body.body).toContain('The E2E interview captured this context.');

    await deleteAdr(created!.id, current.etag);
    await clearChatHistory();
  });

  test('skipping an interview question leaves the section out and continues', async ({ page }) => {
    await enableFakeChat();
    await removeInterviewADR();
    await clearChatHistory();
    await gotoApp(page, '/');
    await openDrawer(page);

    await send(page, 'interview: create an ADR and skip the optional questions');
    await expect(page.getByTestId('chat-ask-user')).toBeVisible({ timeout: 20_000 });
    await page.getByTestId('chat-ask-user-skip').click();

    await expect(page.getByTestId('chat-ask-user')).toBeVisible({ timeout: 20_000 });
    await expect(page.getByTestId('chat-ask-user-question')).toContainText('Which qualities matter most?');
    await page.getByTestId('chat-ask-user-skip').click();

    await expect(page.getByTestId('chat-ask-user')).toHaveCount(0, { timeout: 20_000 });
    await expect(page.locator('[data-testid="chat-turn-assistant"]').last()).toContainText('created the ADR from the interview answers');

    const listing = await listAdrs();
    const created = listing.body.items.find(item => item.title === 'E2E interview decision');
    if (created) {
      const current = await getAdr(created.id);
      await deleteAdr(created.id, current.etag);
    }
    await clearChatHistory();
  });

  test('an agent write refreshes the open ADR editor', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await seedEditTarget();
    await gotoApp(page, `/adrs/${EDIT_TARGET_ID}_e2e-chat-edit-target/edit`);
    await editor.ensureMarkdown(page);
    await expect(editor.host(page)).toBeVisible();
    await openDrawer(page);

    await send(page, 'edit: rework the decision body of the target ADR');
    // The editor behind the drawer reloads the changed ADR from disk.
    await expect(editor.host(page)).toContainText('WAL mode enabled', { timeout: 20_000 });
    await expect(page.locator('[data-testid="chat-change-card"]')).toHaveCount(0);

    // Restore the ADR for the serial suite through the change journal.
    const group = (await listChanges()).body.groups.find(entry =>
      entry.records.some(record => record.adrUuid === EDIT_TARGET_ID),
    );
    expect(group).toBeTruthy();
    const reverted = await revertGroup(group!.id);
    expect(reverted.status).toBe(200);
    await expect.poll(async () => (await getAdr(EDIT_TARGET_ID)).body.body).toContain('Keep the original text.');
    await clearChatHistory();
  });

  test('clearing the conversation settles pending changes and names the count', async ({ page }) => {
    await enableFakeChat();
    await clearChatHistory();
    await seedEditTarget();
    await gotoApp(page, '/');
    await openDrawer(page);

    await send(page, 'edit: rework the decision body of the target ADR');
    // Wait for the scripted run to finish applying its write before polling the journal.
    await expect(page.locator('[data-testid="chat-turn-assistant"]').last()).toBeVisible({ timeout: 20_000 });
    await expect(page.locator('[data-testid="chat-streaming"]')).toHaveCount(0, { timeout: 20_000 });
    await expect.poll(async () => (await listChanges()).body?.groups?.length ?? 0, { timeout: 15_000 }).toBeGreaterThan(0);
    await expect(page.locator('[data-testid="chat-change-card"]')).toHaveCount(0);
    await expect(page.getByTestId('chat-changes-toggle')).toHaveCount(0);

    await page.locator('.clear-chat').click();
    await expect(dialog(page)).toContainText(t('chat.change.clearKeepsConfirm', { count: 1 }));
    await dialog(page).getByRole('button', { name: t('chat.clear') }).click();

    await expect(page.locator('[data-testid="chat-turn-user"]')).toHaveCount(0);
    await expect(page.locator('[data-testid="chat-turn-assistant"]')).toHaveCount(0);
    await expect.poll(async () => (await listChanges()).body.groups ?? []).toEqual([]);
    // The applied content stays; only the undo records are gone.
    expect((await getAdr(EDIT_TARGET_ID)).body.body).toContain('WAL mode enabled');

    // Restore the ADR for the rest of the serial suite.
    const current = await getAdr(EDIT_TARGET_ID);
    await updateAdr(
      EDIT_TARGET_ID,
      {
        ...current.body,
        body: '## Context\n\nOriginal context.\n\n## Decision\n\nKeep the original text.',
      },
      current.etag,
    );
  });

  test('shows a localized welcome with what the assistant can do for a new chat', async ({ page }) => {
    // The previous test cleared the transcript, so this is a "new chat".
    await gotoApp(page, '/');
    await openDrawer(page);

    const intro = page.locator('[data-testid="chat-intro"]');
    await expect(intro).toBeVisible();
    await expect(intro).toContainText(t('chat.intro.greeting'));
    await expect(intro.locator('.intro-skills li')).toHaveCount(4);
    await expect(intro).toContainText(t('chat.intro.search'));

    // The welcome belongs to the empty state only.
    await send(page, 'adrlink');
    await expect(intro).toHaveCount(0);
    await clearChatHistory();
  });

  test('chat requests carry the current view, the open ADR, and the run mode', async ({ page }) => {
    const captured: ({ adrId?: string; view?: string; mode?: string; dirtyAdrId?: string } | undefined)[] = [];
    await page.route('**/api/ai/chat', async route => {
      const body = route.request().postDataJSON() as {
        message: string;
        mode?: string;
        dirtyAdrId?: string;
        context?: { adrId?: string; view?: string; mode?: string; dirtyAdrId?: string };
      };
      // The run context is the API field; tolerate a client that also sends
      // mode/dirtyAdrId at the top level so the assertion tracks the contract
      // rather than one serialization detail.
      captured.push({
        ...(body.context ?? {}),
        ...(body.mode === undefined ? {} : { mode: body.mode }),
        ...(body.dirtyAdrId === undefined ? {} : { dirtyAdrId: body.dirtyAdrId }),
      });
      await route.fallback();
    });

    await gotoApp(page, `/adrs/${EDIT_TARGET_ID}_e2e-chat-edit-target/edit`);
    await openDrawer(page);

    // Every run knows the surface, the open ADR, and the active mode (not just
    // the first one). A clean editor sends no dirtyAdrId.
    await send(page, 'plain question about this record');
    await expect(page.locator('[data-testid="chat-turn-assistant"]').last()).toBeVisible();
    expect(captured.at(-1)).toMatchObject({ view: 'editor', adrId: EDIT_TARGET_ID, mode: 'edit' });
    expect(captured.at(-1)?.dirtyAdrId).toBeUndefined();

    await send(page, 'and a follow-up');
    await expect(page.locator('[data-testid="chat-turn-assistant"]').last()).toBeVisible();
    expect(captured.at(-1)).toMatchObject({ view: 'editor', adrId: EDIT_TARGET_ID, mode: 'edit' });

    // On the list the view changes; no ADR is attached.
    await gotoApp(page, '/');
    await openDrawer(page);
    await send(page, 'question from the list');
    await expect(page.locator('[data-testid="chat-turn-assistant"]').last()).toBeVisible();
    expect(captured.at(-1)).toMatchObject({ view: 'list', mode: 'edit' });
    expect(captured.at(-1)?.adrId).toBeUndefined();

    // The read view is its own surface with the open ADR.
    await gotoApp(page, `/adrs/${EDIT_TARGET_ID}`);
    await openDrawer(page);
    await send(page, 'question from the read view');
    await expect(page.locator('[data-testid="chat-turn-assistant"]').last()).toBeVisible();
    expect(captured.at(-1)).toMatchObject({ view: 'reader', adrId: EDIT_TARGET_ID, mode: 'edit' });

    await page.unroute('**/api/ai/chat');
    await clearChatHistory();
  });

  test('closes the drawer with the Escape key and reopens via the topbar toggle', async ({ page }) => {
    await gotoApp(page, '/');
    await openDrawer(page);
    // Escape is the drawer's keyboard close path.
    await page.keyboard.press('Escape');
    await expect(page.locator('[data-testid="chat-drawer"]')).toHaveCount(0);
    // Reopening via the toggle re-registers the capture-phase Escape handler.
    await openDrawer(page);
    await expect(page.locator('[data-testid="chat-drawer"]')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.locator('[data-testid="chat-drawer"]')).toHaveCount(0);
  });
});
