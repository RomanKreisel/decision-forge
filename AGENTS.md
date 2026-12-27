# Agent Instructions

This repository is DecisionForge: a Go CLI/local API plus an Angular SPA for
Architecture Decision Records.

When working on architecture or behavior, read `docs/adr/llms.txt` first. It lists the current accepted architecture decisions and the records they reference. Only accepted ADRs are binding; follow their links for details.

## Technology references

Use the official docs before guessing at APIs or conventions. Where a project
publishes an `llms.txt`, start with it:

- Angular — https://raw.githubusercontent.com/angular/angular/main/adev/src/llms.txt
  (index of guide links). Official agent skills: https://github.com/angular/skills
- Mermaid — https://mermaid.js.org/llms.txt
- Milkdown — https://milkdown.dev/llms.txt
- Vitest — https://vitest.dev/llms.txt
- Transloco — https://jsverse.gitbook.io/transloco/llms.txt
- Prettier — https://prettier.io/llms.txt
- Node.js — https://nodejs.org/llms.txt

These have no official `llms.txt`; use the official docs:

- Angular Material / CDK — https://material.angular.dev
- Go — `go doc <pkg>` and https://go.dev/doc/
- TypeScript — https://www.typescriptlang.org/docs/
- Playwright — https://playwright.dev/docs/
- CodeMirror — https://codemirror.net/docs/
- ESLint — https://eslint.org/docs/latest/

## Definition of done

1. Run `npm run check` from the repository root after every non-trivial change
   and before reporting the task as complete. It is the only gate (CI runs the
   same stages in parallel jobs: `web`, `go`, `e2e`, plus a Windows validation
   job, on pull requests; docs-only changes skip `web`/`e2e`/`windows` while
   `docs/adr/` changes still run `go`) and covers:
   - `build:specgen` (OpenAPI generation)
   - web UI lint, unit tests, and generated-client consistency
   - `go vet`, `gofmt`, `revive`, ADR lint, and all Go tests
   - the E2E suite (`apps/e2e`): builds the SPA and `dfcli`, initializes a
     fresh temporary project, and drives the CLI, HTTP API, and embedded web UI
     end to end with Playwright (including regression tests for the former
     template create-then-edit bug)
2. Run `npm run build` as well when you change build inputs, the OpenAPI
   surface, generated files, embedded assets, or the Angular bundle. It is the
   only check that compiles the production SPA and the embedded `dfcli`.
3. Run live smoke checks for user-visible behavior (`dfcli web`, the affected
   route, and the API endpoints). Unit tests alone do not prove a route or
   editor flow works.

Do not report success from a partial command. If `npm run check` fails, fix the
failure or state the exact failing command and reason.

`npm run check` is a strict superset of `npm run test` (it runs the same
`test:web-ui`, `test:cli`, and `test:e2e` suites plus lint and specgen), so a
separate `npm run test` adds nothing. Use `npm run test` only when you
deliberately want the three test suites without lint/specgen (e.g. a quick
iteration), never as a substitute for `check`.

For iteration, use `npm run check:unit` (spec generation, lint and unit tests,
no E2E, about a minute) or `npm run check:fast` (gofmt, `go vet` and ESLint
only). Both run through `tools/check.mjs`, which writes per-stage logs to
`.cache/check/<stage>.log` and a machine-readable `.cache/check/summary.json`;
the console shows only stage status and the tail of a failing stage. Run the
full `check` before reporting completion.

## Non-negotiables

- Never delete a test suite to make a refactor compile. Port it to the new API;
  if a test is genuinely obsolete, replace it with coverage of the equivalent
  new behavior and say which test was replaced.
- Fix general classes of defects, not only the reported instance. If a helper
  can silently drop errors, partial state, or user content, fix the helper.
- Do not hand-edit generated code (`apps/web-ui/src/app/core/api/generated/`,
  `dist/openapi.json`); regenerate it.
- Keep ADRs in sync with shipped behavior. When the implementation chooses a
  different route, flag name, or contract than an ADR, update or supersede the
  governing ADR in the same change.
- Prefer easy English in ADRs and docs; not all readers are native speakers.
- Keep English and German translation key sets identical.
- All runtime file access goes through `pkg/fsutil`; add an allowlist entry with
  a reason in `pkg/fsutil/guard_test.go`, never a raw `os.*` call.
- Bound the Go tool roots: `go vet`, `go test` and `revive` run against
  `./apps/cli/... ./apps/launcher/... ./pkg/... ./tools/...`, never `./...`.
  `tmp/` is scratch space (`air`, one-off programs) and `apps/*/node_modules`
  can contain Go sources; `./...` turns both into gate failures, and
  `./apps/...` still reaches `node_modules`. Do not widen the roots in the gate
  scripts; add a new app root explicitly when a Go app is added under `apps/`.
- Extend the E2E suite (`apps/e2e`) in the same change whenever you change
  user-visible behavior:
  - CLI command, flag, output, or exit code → `tests/cli.spec.ts`
  - HTTP API contract (status codes, ETags, validation) → `tests/api.spec.ts`
  - Web-UI flow, page, dialog, or editor behavior → `tests/journey.spec.ts`
    (the ordered user journey) and/or a focused spec
  - Locale or error-path behavior → `tests/web-i18n.spec.ts`,
    `tests/web-network-banner.spec.ts`
  Do not rely on unit tests alone for user-visible flows.

## Useful commands

```bash
npm run check        # full gate (includes the E2E suite)
npm run check:unit   # specgen + lint + unit tests, no E2E (~1 min)
npm run check:fast   # gofmt + go vet + ESLint only (~15-40 s)
npm run build        # production build + specgen + swagger + dfcli
npm run dev          # backend watcher (air) + Angular HMR on :4200
npm run lint:adr     # ADR corpus lint only
npm run test:cli     # Go tests + per-package coverage summary
npm run test:web-ui  # Angular tests + front-end coverage summary
npm run test:e2e     # Playwright E2E suite only (apps/e2e)
npm run test:e2e:only -- tests/journey.spec.ts  # one E2E spec file
npm run test:e2e:grep -- "web chat"             # E2E tests by title
npm run test:e2e:headed # E2E suite with a visible browser window
npm run test:e2e:ui  # Playwright UI mode (timeline, DOM snapshots, watch)
npm run lint:e2e     # E2E suite lint only
```

<!-- BEGIN opencode-rag -->
## Code Navigation

OpenCodeRAG indexes this workspace.

- First move, every task: `search_semantic` goes IN the first tool batch - an orientation call may share that batch, it never precedes it.
- Re-search when the working area changes: one search per area, not one per task.
- Authoritative elsewhere? When another system owns the current copy (source control, an MCP server, a database, an API), fetch it there first - `search_semantic` covers the local mirror and cross-cutting questions.
- A weak result is a lead, not an answer: read the printed relevance, then verify with `read` before concluding.

Tools: `search_semantic` finds code by meaning - use it before grep; `get_file_skeleton` before reading a file; `find_usages` before editing a symbol; `describe_image` for images, never raw bytes; `recall_quirks` / `add_quirk` / `update_quirk` / `delete_quirk` for experiential memory. Signatures live in the tool schema, not here.

A search that returns nothing useful usually means the workspace is not indexed: run `opencode-rag index` (or `opencode-rag status` to check).

Quirks: call `add_quirk` after resolving a failed build/test/type-check, an undocumented constraint, or a gotcha that cost more than one attempt; `update_quirk`/`delete_quirk` instead of storing a contradicting duplicate.

### Long-running commands
- Any `shell` call expected to take more than 30s MUST set `background: true` (returns immediately; the session is notified on completion) or set an explicit `timeout` (ms).
- Default foreground timeout: 120000ms. Never run builds/tests/indexes in the foreground beyond 30s; if a call is already running, press Ctrl+B to background it (OpenCode: `session.background`).
- OpenCodeRAG measures foreground shell duration and records a quirk when a call exceeds the threshold, so repeated foreground runs become visible.

The full protocol (decision tree, proactive triggers, anti-patterns) is injected into the system prompt by the plugin - `openCode.injectSystemPrompt`. Do not restate it here.
<!-- END opencode-rag -->
