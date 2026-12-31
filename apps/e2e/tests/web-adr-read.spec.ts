import { expect, test } from '@playwright/test';
import {
  adrPayload,
  createAdr,
  deleteAdr,
  deleteAiKey,
  getAdr,
  getConfig,
  getUiState,
  patchUiState,
  setAiKey,
  updateConfig,
} from '../helpers/api';
import { t } from '../helpers/i18n';
import { adrForm, editor, gotoApp, removeRoleCards } from '../helpers/ui';

let originalEditorMode: string | undefined;

test.beforeAll(async () => {
  originalEditorMode = (await getUiState()).body.editorMode;
  await patchUiState({ editorMode: 'wysiwyg' });
});

test.afterAll(async () => {
  await patchUiState({ editorMode: originalEditorMode ?? 'wysiwyg' });
});

/**
 * The read/edit split: the list and every link open a rendered document, and
 * metadata lives in a collapsed block there; editing is a separate route with
 * a compact bar and a right-side details drawer.
 */
test.describe('ADR read view and editor layout', () => {
  const title = 'E2E read edit split';
  const body = '## Context\n\nThe body is rendered in the read view.\n\n## Decision\n\nShip it.';

  test('the list row opens the read view, which links to the editor', async ({ page }) => {
    const created = await createAdr(
      adrPayload({
        title,
        status: 'accepted',
        date: '2026-11-01',
        notes: 'Read-view notes',
        'decision-makers': [{ name: 'Ada Lovelace', email: 'ada@example.com', stance: 'agree' }],
        body,
      }),
    );
    const id = created.body.id;

    try {
      await gotoApp(page, '/');
      await page.locator('.row-link', { hasText: title }).click();

      await expect(page).toHaveURL(new RegExp(`/adrs/${id}`));
      const detail = page.locator('.detail-page');
      await expect(detail.locator('h1')).toHaveText(title);
      await expect(detail.locator('.pill')).toHaveText(t('adr.status.accepted'));
      await expect(detail.locator('.meta-row')).toContainText('2026-11-01');
      await expect(detail.locator('.role-summary')).toContainText('Ada');
      await expect(detail.locator('[data-testid="markdown-viewer"]')).toContainText('Ship it.');

      // Notes and roles are not in the reading flow until requested.
      const metadata = detail.locator('details.metadata');
      await expect(metadata).not.toHaveAttribute('open', '');
      await metadata.locator('summary').click();
      await expect(metadata).toBeVisible();
      await expect(metadata).toContainText('Read-view notes');
      await expect(metadata).toContainText(t('adr.role.decision-makers'));
      await expect(metadata).toContainText('Ada Lovelace');
      await expect(metadata).toContainText(t('adr.stance.agree'));

      // The explicit Edit action opens the canonical edit route.
      await detail.locator('a.edit-link').click();
      await expect(page).toHaveURL(new RegExp(`/adrs/${id}_e2e-read-edit-split/edit`));
      await expect(page.getByRole('heading', { name: t('adr.form.titleEdit') })).toBeVisible();

      // Cancel returns to the read view, not the list.
      await page.getByRole('button', { name: t('adr.form.cancel') }).click();
      await expect(page).toHaveURL(new RegExp(`/adrs/${id}`));
      await expect(page.locator('.detail-page h1')).toHaveText(title);

      // The ADRs tab returns to the list.
      await page.getByTestId('header-tab-adrs').click();
      await expect(page).toHaveURL(url => new URL(url).pathname === '/');
    } finally {
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });

  test('exports only the viewed ADR as a print-ready view without leaving the page', async ({ page }) => {
    const targetTitle = 'E2E linked print target';
    const target = await createAdr(
      adrPayload({ title: targetTitle, status: 'accepted', body: '## Context\n\nLinked target body marker.' }),
    );
    const targetId = target.body.id;
    const title = 'E2E export pdf target';
    const created = await createAdr(
      adrPayload({
        title,
        status: 'accepted',
        body: `## Context\n\nSee [the target](adr://${targetId}/linked-print-target.md).\n\nThe print-ready body.`,
      }),
    );
    const id = created.body.id;

    try {
      await page.context().addInitScript(() => {
        const marker = window as unknown as { __dfPrintCalled?: boolean };
        marker.__dfPrintCalled = false;
        window.print = () => {
          marker.__dfPrintCalled = true;
        };
      });
      await gotoApp(page, `/adrs/${id}`);
      await expect(page.locator('.detail-page h1')).toHaveText(title);

      const [popup] = await Promise.all([
        page.waitForEvent('popup'),
        page.getByTestId('adr-export-pdf').click(),
      ]);
      await popup.waitForURL(/\/api\/export\/jobs\/.+\/print/);
      await popup.waitForLoadState('load');

      await expect(popup.locator('.df-print-cover')).toHaveCount(0);
      await expect(popup.locator('.df-print-adr')).toContainText(title);
      await expect(popup.locator('.df-print-adr')).toContainText('The print-ready body.');
      await expect(popup.locator('.df-print-adr')).toHaveCount(1);
      await expect(popup.locator('.df-print-document')).not.toContainText(targetTitle);
      await expect(popup.locator('.df-print-document')).not.toContainText('Linked target body marker.');
      await expect(popup.locator('[data-testid="adr-permalink"]')).toHaveCount(0);
      await expect
        .poll(() =>
          popup.evaluate(() =>
            Boolean((window as unknown as { __dfPrintCalled?: boolean }).__dfPrintCalled),
          ),
        )
        .toBe(true);
      await expect(page).toHaveURL(new RegExp(`/adrs/${id}`));
    } finally {
      for (const adrId of [id, targetId]) {
        const current = await getAdr(adrId);
        if (current.status === 200) {
          await deleteAdr(adrId, current.etag);
        }
      }
    }
  });

  test('the read view offers a collapsed table of contents', async ({ page }) => {
    const title = 'E2E read view toc';
    const body = '## Context\n\nThe context.\n\n### Constraints\n\nSome constraints.\n\n## Decision\n\nShip it.';
    const created = await createAdr(adrPayload({ title, status: 'accepted', body }));
    const id = created.body.id;
    const before = await getUiState();

    try {
      await patchUiState({ adrTocCollapsed: true });
      await gotoApp(page, `/adrs/${id}`);
      await expect(page.locator('.detail-page h1')).toHaveText(title);

      const toc = page.getByTestId('adr-toc');
      await expect(toc).toBeVisible();
      await expect(toc).not.toHaveAttribute('open', '');

      const links = toc.locator('a');
      await expect(links).toHaveCount(3);
      await expect(links.first()).toBeHidden();
      await expect(toc.locator('nav > ul > li')).toHaveCount(2);
      const nested = toc.locator('ul.df-toc-children a');
      await expect(nested).toHaveCount(1);
      await expect(nested).toHaveText('Constraints');

      await toc.locator('summary').click();
      await expect(toc).toHaveAttribute('open', '');
      const decisionLink = toc.locator('a', { hasText: 'Decision' });
      await expect(decisionLink).toBeVisible();
      await expect(toc).toHaveAttribute('open', '');
      // The viewer re-renders once after the ADR resource settles. Dispatching
      // the click avoids Playwright's actionability check against the brief
      // closed frame while still exercising the real handler.
      await decisionLink.dispatchEvent('click');
      await expect(page).toHaveURL(new RegExp(`/adrs/${id}#decision$`));

      const viewer = page.locator('[data-testid="markdown-viewer"]');
      await expect(viewer.locator('h2#context')).toHaveCount(1);
      await expect(viewer.locator('h3#constraints')).toHaveCount(1);
      await expect(viewer.locator('h2#decision')).toHaveCount(1);
      await expect(viewer.locator('h2#decision')).toBeInViewport();

      // The open state is persisted project-wide and restored on reload.
      await expect.poll(async () => (await getUiState()).body.adrTocCollapsed).toBe(false);
      await page.reload();
      await expect(page.locator('.detail-page h1')).toHaveText(title);
      await expect(page.getByTestId('adr-toc')).toHaveAttribute('open', '');
    } finally {
      await patchUiState({ adrTocCollapsed: before.body.adrTocCollapsed });
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });

  test('the loading state reserves blocks for the TOC and AI summary', async ({ page }) => {
    const title = 'E2E loading skeleton';
    const created = await createAdr(adrPayload({ title, status: 'accepted', body }));
    const id = created.body.id;

    try {
      await page.route(`**/api/adrs/${id}`, async route => {
        await new Promise(resolve => setTimeout(resolve, 1500));
        await route.continue();
      });
      await gotoApp(page, `/adrs/${id}`);

      await expect(page.getByTestId('adr-loading-toc')).toBeVisible();
      // The shared E2E project runs without AI, so only the TOC block is shown.
      await expect(page.getByTestId('adr-loading-ai')).toHaveCount(0);
      await expect(page.locator('.detail-page h1')).toHaveText(title);
      await expect(page.getByTestId('adr-loading-toc')).toHaveCount(0);
    } finally {
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });

  test('renders Mermaid diagrams in the read view and editor previews', async ({ page }) => {
    const title = 'E2E mermaid diagram';
    const body = [
      '## Decision',
      '',
      '```mermaid',
      'flowchart LR',
      '  Start[A long descriptive start label in the flow] --> Finish',
      '```',
    ].join('\n');
    const created = await createAdr(adrPayload({ title, status: 'accepted', body }));
    const id = created.body.id;

    try {
      // Read view: the fence becomes an SVG figure.
      await gotoApp(page, `/adrs/${id}`);
      const viewer = page.locator('[data-testid="markdown-viewer"]');
      const diagram = viewer.locator('.df-mermaid svg');
      await expect(diagram).toBeVisible({ timeout: 15_000 });
      await expect(viewer.locator('pre code.language-mermaid')).toHaveCount(0);

      // Mermaid measures label text with the configured font; every node box
      // must contain its rendered label. `fontFamily: 'inherit'` measured at
      // the canvas default size and clipped long labels.
      await expect
        .poll(() =>
          page.evaluate(() => {
            const root = document.querySelector<HTMLElement>('[data-testid="markdown-viewer"]');
            const nodes = [...(root?.querySelectorAll('.df-mermaid svg g.node') ?? [])];
            const tolerance = 0.5;
            return (
              nodes.length > 0 &&
              nodes.every(node => {
                const box = node.querySelector('rect')?.getBoundingClientRect();
                const labels = [...node.querySelectorAll('text')].map(label => label.getBoundingClientRect());
                if (box === undefined || labels.length === 0) {
                  return false;
                }
                return labels.every(
                  label =>
                    label.left >= box.left - tolerance &&
                    label.right <= box.right + tolerance &&
                    label.top >= box.top - tolerance &&
                    label.bottom <= box.bottom + tolerance,
                );
              })
            );
          }),
        )
        .toBe(true);

      // The SVG scales up to the diagram card's content width instead of
      // staying at Mermaid's intrinsic width. Poll current DOM because a late
      // UI-preference update can re-render the viewer and briefly detach the
      // figure between the visibility check and this measurement.
      await expect
        .poll(
          () =>
            page.evaluate(() => {
              const root = document.querySelector<HTMLElement>('[data-testid="markdown-viewer"]');
              const figure = root?.querySelector<HTMLElement>('.df-mermaid');
              const svg = figure?.querySelector('svg');
              if (root === null || figure === undefined || svg === undefined) {
                return false;
              }
              const style = getComputedStyle(figure);
              const contentWidth = figure.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
              const svgWidth = svg.getBoundingClientRect().width;
              return svgWidth > 0 && Math.abs(svgWidth - contentWidth) < 2;
            }),
          { timeout: 15_000 },
        )
        .toBe(true);

      // Source preview uses the same renderer.
      await gotoApp(page, `/adrs/${id}/edit`);
      await expect(page).toHaveURL(new RegExp(`/adrs/${id}_`));
      await editor.setSurface(page, 'Markdown');
      const previewDiagram = page.locator('[data-testid="editor-preview"] .df-mermaid svg');
      await expect(previewDiagram).toBeVisible({ timeout: 15_000 });

      // WYSIWYG shows the diagram inside the code block's preview panel.
      await editor.setSurface(page, 'WYSIWYG');
      const wysiwygDiagram = page.locator('[data-testid="editor-wysiwyg"] .preview svg');
      await expect(wysiwygDiagram).toBeVisible({ timeout: 15_000 });
    } finally {
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });

  test('a direct ADR deep link still reaches the list', async ({ page }) => {
    const created = await createAdr(adrPayload({ title: 'E2E deep link target', status: 'accepted', body }));
    const id = created.body.id;
    try {
      // A full reload on the ADR has no list history, so the fallback is /.
      await gotoApp(page, `/adrs/${id}`);
      await expect(page.locator('.detail-page h1')).toHaveText('E2E deep link target');
      await page.getByTestId('header-tab-adrs').click();
      await expect(page).toHaveURL(url => new URL(url).pathname === '/');
    } finally {
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });

  test('shows a collapsible AI preview when AI is enabled', async ({ page }) => {
    const before = await getConfig();
    const created = await createAdr(adrPayload({ title: 'E2E preview target', status: 'accepted', body }));
    const id = created.body.id;
    try {
      await updateConfig(
        {
          adrDir: before.body.adrDir,
          aiProvider: 'fake',
          aiEnabled: true,
          aiEmbeddingModel: before.body.aiEmbeddingModel,
          aiChatModel: before.body.aiChatModel,
          // A fresh project leaves the explicit summary model unset and relies
          // on provider defaults; the fake provider needs a concrete one.
          aiSummaryModel: before.body.aiSummaryModel || 'openai/gpt-6-luna',
          aiSearchModel: before.body.aiSearchModel,
          aiSearchPrompt: before.body.aiSearchPrompt,
          aiSearchAnswerPrompt: before.body.aiSearchAnswerPrompt,
          aiChatSystemPrompt: before.body.aiChatSystemPrompt,
          aiCostCapUsd: before.body.aiCostCapUsd,
          aiRunTimeoutSeconds: before.body.aiRunTimeoutSeconds,
          aiWebSearchProvider: before.body.aiWebSearchProvider,
          aiAutoKeepOldestChanges: before.body.aiAutoKeepOldestChanges,
          templates: before.body.templates ?? [],
        },
        before.etag,
      );
      await setAiKey('e2e-fake-key');

      await gotoApp(page, `/adrs/${id}`);
      const preview = page.getByTestId('adr-ai-preview');
      await expect(preview).toBeVisible({ timeout: 20_000 });
      await expect(preview).toContainText('This ADR records the team decision');

      await preview.getByTestId('ai-answer-toggle').click();
      await expect(preview.locator('.answer-body')).toHaveCount(0);
      await page.reload();
      await expect(page.getByTestId('adr-ai-preview')).toBeVisible({ timeout: 20_000 });
      await expect(page.getByTestId('adr-ai-preview').locator('.answer-body')).toHaveCount(0);
      await page.getByTestId('adr-ai-preview').getByTestId('ai-answer-toggle').click();
      await expect(page.getByTestId('adr-ai-preview').locator('.answer-body')).toBeVisible();
    } finally {
      await deleteAiKey();
      await updateConfig(
        {
          adrDir: before.body.adrDir,
          aiProvider: before.body.aiProvider,
          aiEnabled: before.body.aiEnabled,
          aiEmbeddingModel: before.body.aiEmbeddingModel,
          aiChatModel: before.body.aiChatModel,
          aiSummaryModel: before.body.aiSummaryModel,
          aiSearchModel: before.body.aiSearchModel,
          aiSearchPrompt: before.body.aiSearchPrompt,
          aiSearchAnswerPrompt: before.body.aiSearchAnswerPrompt,
          aiChatSystemPrompt: before.body.aiChatSystemPrompt,
          aiCostCapUsd: before.body.aiCostCapUsd,
          aiRunTimeoutSeconds: before.body.aiRunTimeoutSeconds,
          aiWebSearchProvider: before.body.aiWebSearchProvider,
          aiAutoKeepOldestChanges: before.body.aiAutoKeepOldestChanges,
          templates: before.body.templates ?? [],
        },
        (await getConfig()).etag,
      );
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });

  test('the details drawer is closed by default and closes with Escape and Done', async ({ page }) => {
    const created = await createAdr(adrPayload({ title, body }));
    const id = created.body.id;

    try {
      await gotoApp(page, `/adrs/${id}_e2e-read-edit-split/edit`);
      // The editor gets the full width: no permanently open metadata sidebar.
      await expect(adrForm.drawer(page)).toBeHidden();
      await expect(page.locator('[data-testid="editor-wysiwyg"]')).toBeVisible();

      await adrForm.openDetails(page);
      await expect(adrForm.drawer(page)).toContainText(t('adr.form.detailsTitle'));
      await expect(adrForm.drawer(page).locator('.role-card')).toHaveCount(1);

      await page.keyboard.press('Escape');
      await expect(adrForm.drawer(page)).toBeHidden();

      await adrForm.openDetails(page);
      await adrForm.closeDetails(page);
      await expect(adrForm.drawer(page)).toBeHidden();
    } finally {
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });

  test('the role chip shows first names, an overflow count, and 0', async ({ page }) => {
    const created = await createAdr(
      adrPayload({
        title,
        body,
        'decision-makers': [
          { name: 'Ada Lovelace', email: 'ada@example.com' },
          { name: 'Grace Hopper', email: 'grace@example.com' },
        ],
        consulted: [{ name: 'Alan Turing', email: 'alan@example.com' }],
        informed: [{ name: 'Edsger Dijkstra', email: 'edsger@example.com' }],
      }),
    );
    const id = created.body.id;

    try {
      await gotoApp(page, `/adrs/${id}_e2e-read-edit-split`);
      await expect(page.locator('.meta-row .role-summary')).toContainText('Ada, Grace, Alan +1');

      await gotoApp(page, `/adrs/${id}_e2e-read-edit-split/edit`);
      const chip = page.locator('.role-summary');
      await expect(chip).toContainText('Ada, Grace, Alan +1');

      // Removing every role member keeps the chip visible with 0.
      await adrForm.openDetails(page);
      await removeRoleCards(page);
      await adrForm.closeDetails(page);
      await expect(chip).toHaveText(/0/);
      await expect(chip).not.toContainText('+');
    } finally {
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });

  test('small screens keep the preview reachable without overlapping actions', async ({ page }) => {
    const created = await createAdr(adrPayload({ title, body }));
    const id = created.body.id;
    const before = await getUiState();

    try {
      await page.setViewportSize({ width: 864, height: 700 });
      await gotoApp(page, `/adrs/${id}_e2e-read-edit-split/edit`);
      await editor.setSurface(page, 'Markdown');

      const tabs = page.locator('.df-md-tabs');
      await expect(tabs).toBeVisible();
      // The toolbar/tab boxes are measured below; wait for the web font swap
      // and the resulting layout to settle first.
      await page.evaluate(async () => {
        await document.fonts.ready;
        await new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve())));
      });
      const previewTab = page.locator('[data-testid="editor-tab-preview"]');
      const writeTab = page.locator('[data-testid="editor-tab-write"]');
      await expect(previewTab).toBeVisible();
      await expect(writeTab).toBeVisible();

      // The narrow layout reflows while fonts and the drawer settle; retry the
      // geometry instead of sampling a transient intermediate layout.
      await expect
        .poll(
          async () => {
            const actions = await page.locator('.toolbar-actions').boundingBox();
            const tab = await tabs.boundingBox();
            if (actions === null || tab === null) {
              return false;
            }
            return actions.y + actions.height <= tab.y;
          },
          { timeout: 5000 },
        )
        .toBe(true);

      await previewTab.click();
      await expect(editor.preview(page)).toBeVisible();
      await expect(page.locator('[data-testid="editor-markdown"]')).toBeHidden();
      await expect(editor.preview(page)).toContainText('Ship it.');

      await writeTab.click();
      await expect(page.locator('[data-testid="editor-markdown"]')).toBeVisible();
      await expect(editor.preview(page)).toBeHidden();
    } finally {
      await patchUiState({ editorMode: before.body.editorMode });
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });

  test('the writing-surface toggle defaults to WYSIWYG and switches the editor', async ({ page }) => {
    const created = await createAdr(adrPayload({ title, body }));
    const id = created.body.id;
    const before = await getUiState();

    try {
      await gotoApp(page, `/adrs/${id}_e2e-read-edit-split/edit`);
      const toggle = editor.surfaceToggle(page);
      await expect(toggle.getByRole('button', { name: 'WYSIWYG' })).toHaveAttribute('aria-pressed', 'true');
      await expect(page.locator('[data-testid="editor-wysiwyg"]')).toBeVisible({ timeout: 20_000 });
      // Exactly one app-owned surface control; the library switch is gone.
      await expect(page.locator('.surface-toggle button')).toHaveCount(2);

      await editor.setSurface(page, 'Markdown');
      await expect(toggle.getByRole('button', { name: 'Markdown' })).toHaveAttribute('aria-pressed', 'true');
      await expect(editor.host(page)).toContainText('Ship it.');
    } finally {
      await patchUiState({ editorMode: before.body.editorMode });
      const current = await getAdr(id);
      if (current.status === 200) {
        await deleteAdr(id, current.etag);
      }
    }
  });
});
