import { expect, type Locator, type Page } from '@playwright/test';
import type { ScratchServer } from './server';
import { loadState } from './runtime';
import { t } from './i18n';

const catalogMockedPages = new WeakSet<Page>();

async function mockOpenRouterCatalog(page: Page): Promise<void> {
  if (catalogMockedPages.has(page)) {
    return;
  }
  catalogMockedPages.add(page);
  await page.route('**/api/ai/models**', async route => {
    const role = new URL(route.request().url()).searchParams.get('role');
    // Deliberately put a different model first: the selects must keep the
    // configured model instead of falling back to the first catalog entry.
    const models = role === 'embedding'
      ? [
          { id: 'mongodb/voyage-4-lite', name: 'Voyage 4 Lite', contextLength: 32000, promptPricePerToken: '0.00000002', completionPricePerToken: '0' },
          { id: 'openai/text-embedding-3-small', name: 'OpenAI Text Embedding 3 Small', contextLength: 8192, promptPricePerToken: '0.00000002', completionPricePerToken: '0' },
        ]
      : [
          { id: 'openai/gpt-6-sol', name: 'OpenAI GPT-6 Sol', contextLength: 1050000, promptPricePerToken: '0.000002', completionPricePerToken: '0.00001' },
          { id: 'openai/gpt-6-luna', name: 'OpenAI GPT-6 Luna', contextLength: 1050000, promptPricePerToken: '0.0000001', completionPricePerToken: '0.0000005' },
        ];
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(models) });
  });
}

/**
 * Navigates to a SPA route and waits until the intro overlay has flown out
 * (~2.4 s after load; the overlay is first-visit-only per tab session).
 */
export async function gotoApp(page: Page, route = '/'): Promise<void> {
  const state = loadState();
  await mockOpenRouterCatalog(page);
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
  await page.goto(state.baseUrl + route);
  const overlay = page.locator('df-intro-overlay');
  // Plan G1: overlay is first-visit-only; tolerate absent or detached.
  try {
    if ((await overlay.count()) > 0) {
      await overlay.waitFor({ state: 'detached', timeout: 20_000 });
    }
  } catch {
    // ignore
  }
}

/**
 * Navigates to a route on a spec-owned server (a fresh or restarted project)
 * and waits for the intro overlay the same way `gotoApp` does.
 */
export async function gotoServer(page: Page, server: ScratchServer, route = '/'): Promise<void> {
  if (server.cookie) {
    const [name, value] = server.cookie.split('=');
    await page.context().addCookies([
      {
        name,
        value: value ?? '',
        url: server.baseUrl,
        httpOnly: true,
        sameSite: 'Strict',
      },
    ]);
  }
  await page.goto(server.baseUrl + route);
  const overlay = page.locator('df-intro-overlay');
  try {
    if ((await overlay.count()) > 0) {
      await overlay.waitFor({ state: 'detached', timeout: 20_000 });
    }
  } catch {
    // overlay is first-visit-only
  }
}

/** Locators for the persistent app header. */
export const header = {
  about: (page: Page): Locator => page.getByTestId('header-about'),
  appearance: (page: Page): Locator => page.locator('.appearance-button'),
  settings: (page: Page): Locator => page.locator('a.settings-button'),
  refresh: (page: Page): Locator => page.getByRole('button', { name: t('nav.refresh') }),
  wordmark: (page: Page): Locator => page.locator('span.wordmark'),
};

/** The active Material dialog container, if any. */
export function dialog(page: Page): Locator {
  return page.locator('mat-dialog-container');
}

/** Asserts a snackbar with the given text becomes visible (they auto-dismiss
 * and can briefly stack with a leaving one, so filter by text). */
export async function expectSnackbar(page: Page, text: string): Promise<void> {
  await expect(page.locator('mat-snack-bar-container').filter({ hasText: text }).first()).toBeVisible({ timeout: 15_000 });
}

/**
 * Removes role-member cards from the open ADR details until `remaining` are
 * left. Each removal re-renders the list asynchronously, so wait for the count
 * to drop before clicking again; a bare `count()` loop can click a stale card
 * and overshoot to zero.
 */
export async function removeRoleCards(page: Page, remaining = 0): Promise<void> {
  const cards = page.locator('.role-card');
  while ((await cards.count()) > remaining) {
    const before = await cards.count();
    await cards.last().getByRole('button', { name: t('adr.form.removeRoleMember') }).click();
    await expect(cards).toHaveCount(before - 1);
  }
}

/** Markdown source and WYSIWYG editor surfaces. */
export const editor = {
  /** CodeMirror's contenteditable source surface. */
  host: (page: Page): Locator => page.locator('[data-testid="editor-markdown"] .cm-content'),
  /** Crepe/Milkdown's contenteditable WYSIWYG surface. */
  wysiwyg: (page: Page): Locator => page.locator('[data-testid="editor-wysiwyg"] .milkdown .ProseMirror'),
  preview: (page: Page): Locator => page.locator('[data-testid="editor-preview"]'),
  viewer: (page: Page): Locator => page.locator('[data-testid="markdown-viewer"]'),

  /** Reads the full CodeMirror document, including virtualized lines. */
  async sourceValue(page: Page): Promise<string> {
    return page.evaluate(() => {
      const host = document.querySelector('[data-testid="editor-markdown"]') as
        | (HTMLElement & { __cmView?: { state: { doc: { toString(): string } } } })
        | null;
      return host?.__cmView?.state.doc.toString() ?? '';
    });
  },

  /** Replaces the whole CodeMirror document without simulating keystrokes. */
  async setSource(page: Page, value: string): Promise<void> {
    await editor.host(page).click();
    await page.evaluate(next => {
      const host = document.querySelector('[data-testid="editor-markdown"]') as
        | (HTMLElement & {
            __cmView?: {
              state: { doc: { length: number } };
              dispatch: (spec: unknown) => void;
            };
          })
        | null;
      const view = host?.__cmView;
      if (view === undefined) {
        throw new Error('CodeMirror view is not available');
      }
      view.dispatch({
        changes: { from: 0, to: view.state.doc.length, insert: next },
        // Keep the caret at the end, matching "type at the end" semantics for
        // callers that insert more content afterwards (e.g. toolbar actions).
        selection: { anchor: next.length },
      });
    }, value);
  },

  /** The app's writing-surface toggle in the ADR form (Markdown/WYSIWYG). */
  surfaceToggle: (page: Page): Locator => page.locator('.surface-toggle'),

  /**
   * Selects the app's writing surface. The editor library's own mode switch is
   * hidden, so this is the only control and it also persists the preference.
   */
  async setSurface(page: Page, surface: 'Markdown' | 'WYSIWYG'): Promise<void> {
    const toggle = editor.surfaceToggle(page);
    const target = toggle.getByRole('button', { name: surface });
    if ((await target.getAttribute('aria-pressed')) !== 'true') {
      await target.click();
    }
    const host = page.locator(
      surface === 'WYSIWYG' ? '[data-testid="editor-wysiwyg"]' : '[data-testid="editor-markdown"]',
    );
    if (surface === 'Markdown') {
      // Narrow layouts hide the source behind Write/Preview tabs. Selecting
      // the Markdown surface is not enough if the persisted tab is Preview.
      const writeTab = page.getByTestId('editor-tab-write');
      const firstVisible = await Promise.race([
        writeTab.waitFor({ state: 'visible', timeout: 5_000 }).then(() => 'tab' as const).catch(() => null),
        host.waitFor({ state: 'visible', timeout: 5_000 }).then(() => 'host' as const).catch(() => null),
      ]);
      if (firstVisible === 'tab' && (await writeTab.getAttribute('aria-selected')) !== 'true') {
        await writeTab.click();
      }
    }
    await host.waitFor({ state: 'visible' });
    // The component rebuilds the editor asynchronously after a surface switch;
    // typing into the old contenteditable is silently lost.
    await expect(host).toHaveAttribute('data-editor-ready', 'true');
  },

  /** Switches to the Markdown surface unless it is already active. */
  async ensureMarkdown(page: Page): Promise<void> {
    await editor.setSurface(page, 'Markdown');
  },

  /**
   * Focuses the editor and moves the caret to the document start or end.
   * CodeMirror focuses asynchronously, so Ctrl+Home/End can land elsewhere;
   * verify the caret position and retry instead of typing in the wrong place.
   */
  async moveCaret(page: Page, to: 'start' | 'end'): Promise<void> {
    const host = editor.host(page);
    await host.click();
    await host.evaluate(element => (element as HTMLElement).focus());
    // A click on the content surface can land before CodeMirror has installed
    // its input handlers; verify that the contenteditable really owns focus
    // before sending navigation keys.
    await expect
      .poll(() =>
        page.evaluate(() => {
          const content = document.querySelector('[data-testid="editor-markdown"] .cm-content');
          const active = document.activeElement;
          return content !== null && active !== null && (active === content || content.contains(active));
        }),
      )
      .toBe(true);
    let positioned = false;
    for (let attempt = 0; attempt < 3 && !positioned; attempt++) {
      await page.keyboard.press(to === 'start' ? 'ControlOrMeta+Home' : 'ControlOrMeta+End');
      await page.waitForTimeout(100);
      positioned = await host.evaluate((element, target) => {
        const selection = window.getSelection();
        if (selection === null || selection.rangeCount === 0) {
          return false;
        }
        const range = selection.getRangeAt(0);
        if (!element.contains(range.startContainer)) {
          return false;
        }
        const before = range.cloneRange();
        before.selectNodeContents(element);
        before.setEnd(range.startContainer, range.startOffset);
        const textBefore = before.toString();
        return target === 'start'
          ? textBefore.trim() === ''
          : textBefore.length >= (element.textContent ?? '').trimEnd().length;
      }, to);
      if (!positioned) {
        await host.evaluate(element => (element as HTMLElement).focus());
      }
    }
    if (!positioned) {
      throw new Error(`could not move the markdown caret to the document ${to}`);
    }
  },

  /**
   * Replaces the first H1 line (the ADR title) with `# <title>`.
   *
   * Writes through CodeMirror's transaction API instead of synthesising
   * keystrokes: a background ADR reload marks the form `inert` for a moment
   * (the corpus watcher fires after tests create ADRs through the API), which
   * blurs the contenteditable and silently drops pending keystrokes. The
   * transaction still goes through the same update listener, so the form
   * control, dirty tracking, and validation behave exactly as with typing.
   */
  async typeTitle(page: Page, title: string): Promise<void> {
    const lines = (await editor.sourceValue(page)).split('\n');
    lines[0] = `# ${title}`;
    await editor.setSource(page, lines.join('\n'));
    await expect.poll(() => editor.sourceValue(page), { timeout: 5000 }).toContain(title);
  },

  /** Appends text to the document through CodeMirror's transaction API. */
  async typeAtEnd(page: Page, text: string): Promise<void> {
    const suffix = text.trim();
    if (suffix === '') {
      await editor.setSource(page, `${await editor.sourceValue(page)}${text}`);
      return;
    }
    // A background corpus reload can briefly replace the editor content after
    // an API create/update; retry the append like typeAtEndUntilDirty does so a
    // dropped transaction does not leave the assertion polling stale content.
    let lastError: unknown;
    for (let attempt = 0; attempt < 3; attempt++) {
      const current = await editor.sourceValue(page);
      await editor.setSource(page, `${current}${text}`);
      try {
        await expect.poll(() => editor.sourceValue(page), { timeout: 5000 }).toContain(suffix);
        return;
      } catch (error: unknown) {
        lastError = error;
      }
    }
    throw lastError;
  },

  /**
   * Appends text and waits until the form reports unsaved changes, retrying
   * when a background corpus reload reverts the edit in between.
   */
  async typeAtEndUntilDirty(page: Page, text: string): Promise<void> {
    const form = page.locator('form.editor-shell-form');
    for (let attempt = 0; attempt < 4; attempt++) {
      await editor.setSource(page, `${await editor.sourceValue(page)}${text}`);
      try {
        await expect(form).toHaveAttribute('data-dirty', 'true', { timeout: 3000 });
        return;
      } catch {
        // A reload reverted the document; append to the restored content again.
      }
    }
    throw new Error('the editor did not keep the typed text (the form never became dirty)');
  },

  /** Shows the rendered preview on narrow layouts; wide layouts show it already. */
  async showPreview(page: Page): Promise<void> {
    await editor.ensureMarkdown(page);
    const tab = page.locator('[data-testid="editor-tab-preview"]');
    if (await tab.isVisible()) {
      await tab.click();
    }
    await expect(editor.preview(page)).toBeVisible();
  },

  /**
   * Removes the section starting at the `heading` through the end of the
   * document by editing the CodeMirror document directly. Keyboard search
   * shortcuts differ across platforms (Control+f/Control+End on Linux and
   * Windows, Cmd+f/Cmd+End on macOS) and a mismatch corrupts the document
   * instead of removing the section. Used to drop a template's placeholder
   * Relations section when present, whose `related-adr_<uuid>.md` links never
   * resolve and keep `adr lint` red.
   */
  async removeTrailingSection(page: Page, heading: string): Promise<void> {
    await editor.ensureMarkdown(page);
    const host = editor.host(page);
    await host.click();
    await page.evaluate(targetHeading => {
      const container = document.querySelector('[data-testid="editor-markdown"]') as
        | (HTMLElement & {
            __cmView?: {
              state: { doc: { length: number; toString(): string } };
              dispatch: (spec: unknown) => void;
            };
          })
        | null;
      const view = container?.__cmView;
      if (view === undefined) {
        throw new Error('CodeMirror view is not available');
      }
      const doc = view.state.doc.toString();
      const marker = `## ${targetHeading}`;
      const lines = doc.split('\n');
      let from = -1;
      let offset = 0;
      for (const line of lines) {
        if (line.trimEnd() === marker) {
          from = offset;
          break;
        }
        offset += line.length + 1;
      }
      if (from < 0) {
        // Templates without this placeholder section need no edit; the
        // trailing assertion still verifies the section is absent.
        return;
      }
      view.dispatch({
        changes: { from, to: view.state.doc.length, insert: '' },
        selection: { anchor: from },
      });
    }, heading);
    await expect(host).not.toContainText(`## ${heading}`, { timeout: 5000 });
  },
};

/** Metadata drawer and compact bar of the ADR edit view. */
export const adrForm = {
  detailsButton: (page: Page): Locator => page.locator('.details-button'),
  drawer: (page: Page): Locator => page.locator('mat-sidenav.meta-sheet'),

  /** Opens the right-side metadata drawer (details, roles, notes). */
  async openDetails(page: Page): Promise<void> {
    await adrForm.drawer(page).waitFor({ state: 'hidden' });
    await adrForm.detailsButton(page).click();
    await expect(adrForm.drawer(page)).toBeVisible();
  },

  /** Closes the metadata drawer without saving anything. */
  async closeDetails(page: Page): Promise<void> {
    await page.locator('.meta-sheet-actions button').click();
    await expect(adrForm.drawer(page)).toBeHidden();
  },
};

/** Opens a Material select and picks the option with the given text. */
export async function matSelect(page: Page, select: Locator, optionText: string): Promise<void> {
  await select.click();
  const option = page.locator('mat-option', { hasText: optionText }).first();
  await option.waitFor({ state: 'visible' });
  await option.click();
}

export const settings = {
  version: (page: Page): Locator => page.locator('.app-version'),
  tab: (page: Page, scope: 'project' | 'personal' | 'local'): Locator =>
    page.getByTestId(`settings-tab-${scope}`),
  async openTab(page: Page, scope: 'project' | 'personal' | 'local'): Promise<void> {
    const tab = settings.tab(page, scope);
    await tab.click();
    await expect(tab).toHaveAttribute('aria-selected', 'true');
    await expect(page.getByTestId(`settings-scope-${scope}`)).toBeVisible();
  },
};

/**
 * Applied-changes surface (`/changes`). Selectors mirror the shipped page:
 * a group rail, a file list inside the selected group, the reverse diff, the
 * resulting preview, and per-block/per-file/group actions.
 */
export const changesPage = {
  root: (page: Page): Locator => page.getByTestId('changes-page'),
  empty: (page: Page): Locator => page.getByTestId('changes-empty'),
  files: (page: Page): Locator => page.locator('[data-testid^="changes-file-"]'),
  file: (page: Page, filePath: string): Locator =>
    page.locator('[data-testid^="changes-file-"]').filter({ hasText: filePath }).first(),
  detail: (page: Page): Locator => page.getByTestId('changes-detail'),
  blocks: (page: Page): Locator => page.locator('.block-row'),
  block: (page: Page, index = 0): Locator => page.locator('.block-row').nth(index),
  blockDiff: (page: Page, index = 0): Locator => page.locator('[data-testid^="changes-block-diff-"]').nth(index),
  keepBlock: (block: Locator): Locator => block.locator('[data-testid^="changes-block-keep-"]'),
  revertBlock: (block: Locator): Locator => block.locator('[data-testid^="changes-block-revert-"]'),
  keepFile: (page: Page): Locator => page.getByTestId('changes-record-keep'),
  restore: (page: Page): Locator => page.getByTestId('changes-restore'),
  reason: (page: Page): Locator => page.getByTestId('changes-reason'),
  warning: (page: Page): Locator => page.getByTestId('changes-warning'),
  blockedBy: (page: Page): Locator => page.getByTestId('changes-blocked-by'),
  keepAll: (page: Page): Locator => page.getByTestId('changes-keep-all'),
  revertAll: (page: Page): Locator => page.getByTestId('changes-revert-all'),
  bulkBar: (page: Page): Locator => page.getByTestId('changes-bulk-actions'),
  confirm: (page: Page): Locator => dialog(page).getByRole('button', { name: t('changes.revertAllPending') }),
  confirmKeepAll: (page: Page): Locator => dialog(page).getByRole('button', { name: t('changes.keepAll') }),
  confirmRevertAll: (page: Page): Locator => dialog(page).getByRole('button', { name: t('changes.revertAll') }),
};

/** `/search` keyword and semantic search surface. */
export const searchPage = {
  root: (page: Page): Locator => page.locator('df-adr-list'),
  input: (page: Page): Locator => page.getByTestId('search-input'),
  searchSubmit: (page: Page): Locator => page.getByTestId('search-submit'),
  filterToggle: (page: Page): Locator => page.getByTestId('filter-toggle'),
  filterPanel: (page: Page): Locator => page.getByTestId('filter-panel'),
  keywordMode: (page: Page): Locator => page.getByTestId('list-search-mode-keyword'),
  aiMode: (page: Page): Locator => page.getByTestId('list-search-mode-ai'),
  /** The filter panel is collapsed by default; open it before using its chips. */
  openFilters: async (page: Page): Promise<void> => {
    const toggle = page.getByTestId('filter-toggle');
    if ((await toggle.getAttribute('aria-expanded')) !== 'true') {
      await toggle.click();
    }
  },
  labelFilter: (page: Page, label: string): Locator => page.locator('.label-filter-chip', { hasText: label }),
  allLabels: (page: Page): Locator => page.locator('.label-filter-chip.all-labels'),
  answer: (page: Page): Locator => page.getByTestId('search-answer'),
  answerGrounded: (page: Page): Locator => page.getByTestId('search-answer').locator('.answer-grounded'),
  notice: (page: Page): Locator => page.getByTestId('search-notice'),
  dismissNotice: (page: Page): Locator => page.getByTestId('search-notice-dismiss'),
  empty: (page: Page): Locator => page.getByTestId('search-empty'),
  resultRows: (page: Page): Locator => page.locator('.adr-row'),
  hit: (page: Page, title: string): Locator => page.locator('.adr-row').filter({ hasText: title }),
  matchChip: (row: Locator, kind: 'strong' | 'possible' | 'weak'): Locator =>
    row.locator(kind === 'strong' ? '.match-high' : kind === 'possible' ? '.match-medium' : '.match-low'),
};