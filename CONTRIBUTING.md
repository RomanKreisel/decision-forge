# Contributing

DecisionForge is pre-1.0. Small, focused changes with a clear motivation are
the easiest to review.

## Prerequisites

- Go (see `go.mod`)
- Node.js and npm
- Git

## Setup

```bash
npm run init        # install dependencies and build everything
npm run dev         # backend watcher + Angular dev server with HMR
```

## Before opening a pull request

- Read `AGENTS.md` and the active plans in `plans/`. Active plans are
  implementation contracts, not background reading.
- If behavior changes, update the governing plan and ADR in the same change.
- Run the full gate:

  ```bash
  npm run check
  ```

  This covers spec generation, lint, ADR lint, Go tests, web UI tests, and the
  E2E suite. Do not report success from a partial command.

  While iterating, `npm run check:unit` runs everything except the E2E suite in
  about a minute (the stages run in parallel), and `npm run check:fast` runs
  only gofmt, `go vet` and ESLint. Per-stage logs land in
  `.cache/check/<stage>.log`; `.cache/check/summary.json` has the timings. Run
  the full `check` before opening the pull request. CI runs the same stages as
  three parallel jobs (`web`, `go`, `e2e`).

- Run `npm run build` as well when you change build inputs, the OpenAPI surface,
  generated files, embedded assets, or the Angular bundle.
- Extend the E2E suite in `apps/e2e` when user-visible behavior changes:
  - CLI command, flag, output, or exit code -> `tests/cli.spec.ts`
  - HTTP API contract -> `tests/api.spec.ts`
  - Web UI flow, page, dialog, or editor -> `tests/journey.spec.ts` and/or a
    focused spec
  - Locale or error paths -> `tests/web-i18n.spec.ts`,
    `tests/web-network-banner.spec.ts`
- Keep the English and German translation key sets identical
  (`apps/web-ui/src/assets/i18n/en.json` and `de.json`).
- Do not hand-edit generated code or generated assets. Regenerate them instead.

## Commit and pull request style

- Use imperative, scoped commit subjects, for example
  `fix(api): reject a quoted ETag in If-Match`.
- Keep one logical change per pull request.
- In the pull request description, explain the why and list the commands you
  ran.

## Releasing

Releases are built by `.github/workflows/release.yml` from `v*` tags:

1. Update `version.json` to the release version and merge the change to `main`.
2. Create and push the matching tag, for example `git tag v0.9.1 && git push origin v0.9.1`.
3. The workflow verifies the tag matches `version.json`, builds Windows x64, Linux x64, and macOS x64/arm64 archives with `SHA256SUMS`, and creates the GitHub Release. A suffix such as `-rc.1` marks it as a pre-release.

## Security

Do not report security vulnerabilities in public issues. See
[`SECURITY.md`](SECURITY.md).
