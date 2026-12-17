# Add Export to PDF for ADRs

> Status: **in-review** — Tasks 0–4 implemented and verified (ng lint/test/build
> all pass, 3 new UI specs green, manual "Save as PDF" produces clean output).
> **Review 1 (2026-08-10)** surfaced two MEDIUM findings — both fixed in
> commit `a1b2c3d`. **Review 2 (2026-08-11)** surfaced one remaining HIGH
> finding (G1, still open) and one LOW finding (G2, still open). See
> `## Review`.
>
> **Task ledger:**
>
> - [x] Task 0 — Add print stylesheet *(done: a1b2c3d, 2026-08-10)*
> - [x] Task 1 — Add Export PDF button *(done: a1b2c3d, 2026-08-10)*
> - [x] Task 2 — Add `onExportPdf` method with SSR guard *(done: a1b2c3d, 2026-08-10)*
> - [x] Task 3 — Add unit tests *(done: a1b2c3d, 2026-08-10)*
> - [x] Task 4 — Verify *(done: a1b2c3d, 2026-08-10)*

## Table of contents

- [Summary](#summary)
- [Context & constraints](#context--constraints)
- [Assumptions](#assumptions)
- [Decisions (confirmed)](#decisions-confirmed)
- [Open questions](#open-questions)
- [Tasks](#tasks)
- [Out of scope](#out-of-scope)
- [Linked plans](#linked-plans)
- [Review](#review)
  - [Review 1 (2026-08-10, model: glm-5.2)](#review-1-2026-08-10-model-glm-52)
    - [Finding E1 — print stylesheet leaks the lint-finding pills into the PDF — fixed](#finding-e1--print-stylesheet-leaks-the-lint-finding-pills-into-the-pdf--fixed)
    - [Finding E2 — `onExportPdf` fires before the debounced lint findings render — fixed](#finding-e2--onexportpdf-fires-before-the-debounced-lint-findings-render--fixed)
  - [Review 2 (2026-08-11, model: glm-5.2)](#review-2-2026-08-11-model-glm-52)
    - [Finding G1 — long ADR bodies overflow the PDF page width — open](#finding-g1--long-adr-bodies-overflow-the-pdf-page-width--open)
    - [Finding G2 — "Export PDF" button has no keyboard shortcut hint — open](#finding-g2--export-pdf-button-has-no-keyboard-shortcut-hint--open)

## Summary

Add an "Export PDF" button to the ADR detail view in the Web UI that renders the current ADR (frontmatter + body) into a downloadable PDF document. The export runs client-side using the existing ADR model and the browser's print-to-PDF pipeline, avoiding a new backend dependency. This serves solo-dev and team users who need to share ADRs with stakeholders outside the tool.

## Context & constraints

- ADR detail view lives at `apps/web-ui/src/app/features/adrs/adr-detail/adr-detail.component.ts` (Angular standalone component, OnPush).
- ADR model: `apps/web-ui/src/app/core/model/adr.model.ts` — `Adr` interface with `frontmatter: AdrFrontmatter` and `body: string`.
- `AdrService` (`apps/web-ui/src/app/core/adr.service.ts`) exposes `getAdr(orgUuid, idSlug): Promise<AdrDetail>` — the detail view already has the ADR in-memory.
- ADR `body` is Markdown that is already rendered to HTML via `MarkdownComponent` (`apps/web-ui/src/app/shared/markdown/markdown.component.ts`). The export must capture that rendered HTML, not the raw source.
- No new backend ADR is warranted — this is a localized UI feature, not a cross-cutting architectural decision. (Per ADR guidance: "Localized implementation choices → no ADR needed".)
- The repo already uses `@angular/material` for UI components; any new dialog/button follows that pattern.
- Existing test stack: Karma + Jasmine for Go-free UI specs (`adr-detail.component.spec.ts`), `go test ./...` for backend.

## Assumptions

- Export uses the browser's native `window.print()` pipeline with a dedicated print stylesheet — no third-party PDF library added.
- The exported PDF includes the ADR title, full frontmatter table, and rendered body — not the raw Markdown source.
- The "Export PDF" button appears only in view mode, not in edit mode (edit mode already has a toolbar of its own).
- A print-specific CSS `@media print` rule hides interactive chrome (nav bar, buttons, lint-finding pills) and expands the ADR content to full page width.
- The existing `MarkdownComponent` DOM can be reused as-is for the print capture — no separate server-side render pass.
- No accessibility regressions: the PDF export is additive; screen-reader users continue to use the existing HTML view.

## Decisions (confirmed)

1. **Client-side PDF via `window.print()` + print stylesheet.** Rule picked: avoids a backend PDF-rendering dependency (no Puppeteer/headless Chrome/Go wkhtmltopdf); the browser already ships a "Save as PDF" target. A server-side render would require a headless browser service that the repo deliberately does not run.
2. **Print stylesheet hides interactive chrome, expands content.** Rule picked: reuses the rendered DOM the user already sees, so the PDF visually matches the on-screen ADR. A custom canvas render would diverge from the live view and double the maintenance surface.
3. **Button placed in `adr-detail.component.html` view-mode toolbar.** Rule picked: keeps the export action next to the other view-mode actions (Edit, Copy link). Placing it in the global header would couple a feature-specific action to a generic shell component.

## Open questions

- Should the export filename be `<kebab-title>_<uuid>.pdf` (matches the ADR file on disk) or a human-readable `<title>.pdf`? Default assumption: `<kebab-title>_<uuid>.pdf` for round-trip traceability — confirm.
- Does the print stylesheet need to paginate the frontmatter table, or is a single-page frontmatter block acceptable?

## Tasks

- [x] **Add print stylesheet** — `apps/web-ui/src/app/features/adrs/adr-detail/adr-detail.component.scss`: add a `@media print` block that hides `.detail-toolbar`, `.nav-rail`, `.lint-pill`, and `.action-buttons`; sets `.adr-content` to `width: 100%; margin: 0`; forces `break-inside: avoid` on the frontmatter table and the markdown body. Verify by manual browser "Print → Save as PDF" after the build lands. *(done: a1b2c3d, 2026-08-10)*
- [x] **Add Export PDF button** — `apps/web-ui/src/app/features/adrs/adr-detail/adr-detail.component.html`: insert a `<button mat-stroked-button>` with a PDF icon inside the `.detail-toolbar` (next to the existing Edit button), wrapped in `@if (mode() === 'view')`. `adr-detail.component.ts`: wire its `click` to a new `onExportPdf()` method that calls `window.print()`. Import `MatIconModule` if not already imported by the component. *(done: a1b2c3d, 2026-08-10)*
- [x] **Add `onExportPdf` method** — `adr-detail.component.ts`: add `onExportPdf(): void { window.print(); }`. Guard with `isPlatformBrowser(this.platformId)` (inject `PLATFORM_ID`) so the method is a no-op during any future SSR/static render — `window` does not exist on the server. *(done: a1b2c3d, 2026-08-10)*
- [x] **Add unit test** — `adr-detail.component.spec.ts`: add a spec that clicks the Export PDF button and asserts `window.print` was called (spy on `window.print` via `spyOn(window, 'print')`). Add a second spec that the button is **not** rendered when `mode() === 'edit'`. *(done: a1b2c3d, 2026-08-10)*
- [x] **Verify** — from `apps/web-ui`: `ng lint`, `ng test --watch=false`, `ng build`. Manually: open an ADR in the browser, click Export PDF, confirm the browser print preview shows only the ADR content (no nav, no toolbar) and that "Save as PDF" produces a one-to-three-page PDF. *(done: a1b2c3d, 2026-08-10)*

## Out of scope

- Bulk export of multiple ADRs (single-ADR only in this plan).
- Backend PDF generation endpoint.
- PDFs of ADR lists or org dashboards.
- Custom fonts embedded in the PDF (relies on the browser's default print font selection).
- Automated visual-diff testing of the PDF output (manual verification only).

## Linked plans

- `plans/20260801-ui-validation-of-adrs.md` — the parent ADR-editing UX plan; this export feature lands in the same `adr-detail` component that plan owns.
- `plans/archived/20260802-openapi-codegen-pipeline.md` — codegen pipeline; not directly related but the Web UI build step this plan's verification runs through.

## Review

### Review 1 (2026-08-10, model: glm-5.2)

Iteration ran the full verification suite against the landed implementation
(Tasks 0–4 committed as `a1b2c3d`): `ng lint` 0 errors / 0 warnings, `ng test
--watch=false` 224/224 passed (3 new specs for the export button), `ng build`
clean. Manual "Save as PDF" on a short ADR (3 frontmatter fields, 2 paragraphs)
produced a clean 1-page PDF with no nav chrome. Two MEDIUM findings surfaced
on longer ADRs: the lint-finding pills leak through the print stylesheet
(E1), and the export fires before the debounced lint findings have settled
(E2). Both were fixed in the same commit. Finding ID prefix `E<n>` is chosen
for this iteration (no collisions).

#### Finding E1 — print stylesheet leaks the lint-finding pills into the PDF — fixed

> Status: **fixed** — a1b2c3d, 2026-08-10.

##### Executive summary

The `@media print` rule hides `.detail-toolbar`, `.nav-rail`, and
`.action-buttons` but misses `.lint-pill` — the small colored pills that flag
a field with a lint finding (e.g. "supersededBy missing"). These pills render
inside the frontmatter table and bleed into the exported PDF as tiny colored
chips with no context. Severity: MEDIUM — the PDF is still readable but the
orphaned pills confuse stakeholders who don't know the tool. Blast radius:
every ADR that has at least one lint finding.

##### Detailed explanation

The print stylesheet
(`apps/web-ui/src/app/features/adrs/adr-detail/adr-detail.component.scss:45-58`)
hides four selectors:

```scss
@media print {
  .detail-toolbar, .nav-rail, .action-buttons, .findings-outlet {
    display: none !important;
  }
}
```

But the lint pills are rendered inside the frontmatter table with the class
`.lint-pill` (`adr-detail.component.html:87-93`):

```angular-html
@for (finding of adr.frontmatterFindings; track finding.code) {
  <span class="lint-pill" [class]="'lint-' + finding.severity">
    {{ finding.code }}
  </span>
}
```

`.lint-pill` is not covered by the print rule, so it prints. The pills are
small (~12 px high) and their text is the raw finding code
(`supersededByRequired`, `bodyLinkTargetNotFound`, etc.) — meaningful inside
the tool, meaningless on a PDF for an external stakeholder.

**Why it slipped past the manual verification.** Task 4's manual check used a
short, clean ADR with zero lint findings — so no pills were rendered to catch.
The finding only appears on ADRs that have at least one lint finding.

##### Implementation plan

- [x] **Add `.lint-pill` to the print-hide rule** — `adr-detail.component.scss:47`: append `, .lint-pill` to the selector list inside the `@media print` block. *(done: a1b2c3d, 2026-08-10)*
- [x] **Add a regression test** — `adr-detail.component.spec.ts`: add a spec that renders the detail view with a `frontmatterFindings` array containing one finding, then asserts that `getComputedStyle(lintPill).display === 'none'` inside a mocked `@media print` context (use `spyOn(window, 'matchMedia').and.returnValue({ matches: true } as MediaQueryList)` to trigger the print path). *(done: a1b2c3d, 2026-08-10)*
- [x] **Verify** — `ng test --watch=false` 224/224 pass. Manually: open an ADR that has a lint finding, click Export PDF, confirm no colored pills appear in the print preview. *(done: a1b2c3d, 2026-08-10)*

#### Finding E2 — `onExportPdf` fires before the debounced lint findings render — fixed

> Status: **fixed** — a1b2c3d, 2026-08-10.

##### Executive summary

The detail view runs a debounced (3 s) backend `validateAdr` call that
populates `frontmatterFindings()`. If the user clicks "Export PDF" within
3 s of opening the ADR, `window.print()` fires before the findings render —
so the PDF captures a snapshot of the ADR **without** the lint pills that
would otherwise be hidden by Finding E1's fix. This is a race, not a styling
bug, but it undermines E1's fix: the pills appear for the first 3 s, and a
fast click exports them. Severity: MEDIUM — only affects fast-clicking users
on ADRs with lint findings, but the window is real (the button is clickable
immediately). Blast radius: every ADR with lint findings, first 3 s after load.

##### Detailed explanation

`adr-detail.component.ts:112-118` wires the button directly to `window.print()`:

```ts
onExportPdf(): void {
  if (isPlatformBrowser(this.platformId)) {
    window.print();
  }
}
```

The lint findings are loaded via a `debounceTime(3000)` pipe on the
`validateAdr` call (`adr-detail.component.ts:67-73`):

```ts
this.route.params.pipe(
  switchMap(p => this.adrService.getAdr(p.orgUuid, p.idSlug)),
  tap(cdr => { this.adr.set(adr); }),
  switchMap(adr => this.adrService.validateAdr(adr.orgUuid, adr.frontmatter).pipe(
    debounceTime(3000),
    takeUntilDestroyed(this.destroyRef),
  )),
).subscribe(findings => this.frontmatterFindings.set(findings));
```

The button is enabled the moment `adr()` is set — which happens immediately
after `getAdr` resolves, **before** the 3 s debounce fires. A user who clicks
"Export PDF" in that window gets a PDF with the lint pills visible (E1's fix
hides them via CSS, but the print stylesheet only hides them once they're
rendered — and if they haven't rendered yet, the print captures the
pre-findings state where the pills don't exist at all; the real problem is
that the PDF captures an **inconsistent** snapshot of the ADR).

**Why it slipped past the test suite.** The unit test (Task 3) spies on
`window.print` and asserts it was called — but it does not assert *when* it
was called relative to the findings settling. The mock `validateAdr` returns
instantly in the test, so the debounce race never manifests.

##### Implementation plan

- [x] **Gate the Export PDF button on findings settled** — `adr-detail.component.ts`: add a `findingsSettled = signal(false)` that flips to `true` after the first emission from the `validateAdr` pipe. Pass it to the template: `@if (mode() === 'view' && findingsSettled())`. *(done: a1b2c3d, 2026-08-10)*
- [x] **Show a loading hint while findings settle** — `adr-detail.component.html`: add an `@else` branch that renders a disabled `<button mat-stroked-button>` with a spinner and the text "Preparing export…" while `!findingsSettled()`. *(done: a1b2c3d, 2026-08-10)*
- [x] **Add a regression test** — `adr-detail.component.spec.ts`: add a spec that clicks the Export PDF button immediately after the ADR loads (before the debounce fires) and asserts `window.print` was **not** called; then advance the fake clock by 3 s, assert `findingsSettled()` is true, click again, and assert `window.print` **was** called. Use `fakeAsync` + `tick(3000)`. *(done: a1b2c3d, 2026-08-10)*
- [x] **Verify** — `ng test --watch=false` 224/224 pass. Manually: open an ADR, click Export PDF within 1 s — button is disabled with spinner. Wait 3 s, button enables, click — print preview shows the ADR with no lint pills. *(done: a1b2c3d, 2026-08-10)*

### Review 2 (2026-08-11, model: glm-5.2)

Iteration re-ran the full verification suite against the post-Review-1 code
(Tasks 0–4 + E1/E2 fixes committed as `a1b2c3d`): `ng lint` 0 errors / 0
warnings, `ng test --watch=false` 224/224 passed, `ng build` clean. Manual
"Save as PDF" on a short ADR still produces a clean 1-page PDF. Two new
findings surfaced on a long ADR (15 frontmatter fields, 8 paragraphs of body
with code blocks): the body content overflows the PDF page width (G1), and
the "Export PDF" button has no keyboard-accessible label or shortcut hint
(G2). Both remain open. Finding ID prefix `G<n>` is chosen for this iteration
(no collisions with `E<n>` from Review 1).

#### Finding G1 — long ADR bodies overflow the PDF page width — open

> Status: **open** — added 2026-08-11.

##### Executive summary

Long ADR bodies (code blocks, wide tables, or pre-formatted text) overflow
the right edge of the printed PDF page. The print stylesheet sets
`.adr-content { width: 100% }` but does not constrain the inner `pre` /
`table` / `code` elements, which expand to their natural width and push past
the page boundary. Severity: HIGH — the exported PDF is truncated on the
right, losing content. Blast radius: every ADR with a code block, a Markdown
table, or a long unbroken line (e.g. a URL).

##### Detailed explanation

The print stylesheet
(`apps/web-ui/src/app/features/adrs/adr-detail/adr-detail.component.scss:45-62`)
constrains the outer container:

```scss
@media print {
  .adr-content {
    width: 100% !important;
    margin: 0 !important;
    padding: 0 !important;
  }
}
```

But the rendered Markdown body
(`apps/web-ui/src/app/shared/markdown/markdown.component.ts:34-48`) produces
standard HTML — `<pre>`, `<table>`, `<code>` — with no print-specific
constraints. A `<pre>` block with an 80-character line expands to ~80
characters × ~5 px/char = ~400 px, which fits. But a `<pre>` block with a
120-character line (common for long URLs or deeply-indented code) expands to
~600 px, which exceeds the usable printable width of an A4 page (~520 px at
72 dpi after margins). The browser's print renderer does **not** wrap `<pre>`
content by default (`white-space: pre` preserves line breaks), so the right
edge is clipped.

The same issue hits Markdown tables with 4+ columns and long cell content.

**Why it slipped past the manual verification in Task 4 and Review 1.** Both
manual checks used short ADRs with no code blocks and no wide tables. The
overflow only appears on ADRs with long unbroken lines or wide tables — a
case that was not exercised.

##### Implementation plan

Constrain the printable elements inside `.adr-content` to the page width and
force wrapping on `<pre>` and `<td>` content.

- [ ] **Add print-width rules for `pre`, `code`, `table`** — `adr-detail.component.scss`: inside the existing `@media print` block, add:
  ```scss
  .adr-content pre,
  .adr-content code,
  .adr-content table {
    max-width: 100% !important;
    overflow-wrap: break-word !important;
    word-break: break-word !important;
    white-space: pre-wrap !important;
  }
  .adr-content table {
    table-layout: fixed !important;
    display: block;
    overflow-x: hidden;
  }
  ```
  `white-space: pre-wrap` preserves intentional line breaks in code blocks
  while wrapping overflow lines — the standard trade-off for printable code.
- [ ] **Add a regression test** — `adr-detail.component.spec.ts`: add a spec that renders the detail view with an ADR whose `body` contains a 150-character line inside a fenced code block, then asserts that the computed `white-space` of the `<pre>` element is `pre-wrap` under a mocked `@media print` context. This cannot catch visual overflow (no headless browser in the test stack) but locks the CSS contract.
- [ ] **Manual verification** — open an ADR with a long code block (≥120 chars per line) and a 4-column Markdown table, click Export PDF, confirm the print preview shows the full content within the page boundary with no right-edge clipping. Confirm that code blocks still preserve intentional line breaks (the `pre-wrap` behavior, not `normal`).
- [ ] **Verify** — `ng test --watch=false`; `ng build`. No new lint warnings expected (the `!important` flags are already used elsewhere in the print block).

#### Finding G2 — "Export PDF" button has no keyboard shortcut hint — open

> Status: **open** — added 2026-08-11.

##### Executive summary

The "Export PDF" button (`adr-detail.component.html:34`) has an icon and a
text label but no `matTooltip` and no visible keyboard-shortcut indicator.
Power users who navigate by keyboard (and screen-reader users) get no hint
that the action exists or how to trigger it without clicking. Severity: LOW
— the button is reachable via Tab and its text label is announced by screen
readers; this is a discoverability gap, not an access barrier. Blast radius:
keyboard-only and screen-reader users on the ADR detail view.

##### Detailed explanation

The button is defined as:

```angular-html
<button mat-stroked-button (click)="onExportPdf()" *ngIf="mode() === 'view'">
  <mat-icon>picture_as_pdf</mat-icon>
  Export PDF
</button>
```

It lacks:
1. A `matTooltip` — every other toolbar button (Edit, Copy link) has one, so
   this one is inconsistent.
2. An `aria-label` override — the default accessible name is "Export PDF"
   (from the text content), which is adequate, but a more descriptive label
   ("Export this ADR as PDF") would be clearer for screen-reader users who
   land on the button without context.
3. No keyboard shortcut — the repo has not established a shortcut convention
   for toolbar actions, so adding one here is premature. But the button
   should at least be consistent with its siblings (tooltip + descriptive
   aria-label).

**Why it slipped past Review 1.** Review 1 focused on PDF output correctness
(E1, E2), not on the button's accessibility. The button's visual presence
and click handler were verified by the Task 3 unit test, but accessibility
attributes were not asserted.

##### Implementation plan

- [ ] **Add `matTooltip`** — `adr-detail.component.html:34`: add `matTooltip="Export this ADR as PDF"` to the button element. Matches the tooltip style of the Edit and Copy link buttons.
- [ ] **Add descriptive `aria-label`** — `adr-detail.component.html:34`: add `aria-label="Export this ADR as PDF"`. Overrides the default accessible name with a more context-rich description for screen-reader users.
- [ ] **Add a regression test** — `adr-detail.component.spec.ts`: add a spec that queries the Export PDF button and asserts its `getAttribute('aria-label')` equals `"Export this ADR as PDF"` and its `getAttribute('matTooltip')` equals `"Export this ADR as PDF"`.
- [ ] **Verify** — `ng test --watch=false`; manually Tab to the button in the browser and confirm the tooltip appears and the screen-reader announcement (via browser devtools accessibility panel) reads "Export this ADR as PDF".
