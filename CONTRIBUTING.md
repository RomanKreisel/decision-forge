# Contributing

DecisionForge is pre-1.0. Small, focused changes with a clear motivation are
the easiest to review.

## Prerequisites

- Go (see `go.mod`)
- Node.js and npm
- Git

## Setup

```bash
npm run init        # install dependencies, configure git hooks, and build everything
npm run dev         # backend watcher + Angular dev server with HMR
```

`npm run init` configures the tracked `.githooks/pre-commit` hook. When ADR
Markdown or project config is staged, it runs `dfcli llms generate` and stages
`docs/adr/llms.txt` so the generated index stays current. Run `npm run hooks`
to enable it again in an existing clone.

## Before opening a pull request

- Read `AGENTS.md` and the Architecture Decision Records in `docs/adr/`.
  Accepted ADRs are implementation contracts, not background reading.
- If behavior changes, update or supersede the governing ADR in the same
  change.
- Run the full gate:

  ```bash
  npm run check
  ```

  This covers spec generation, lint, ADR lint, Go tests, web UI tests, and the
  E2E suite. Do not report success from a partial command.

  Unit-test coverage is reported by `npm run test:cli` (per Go package, with
  `tools/` listed separately) and `npm run test:web-ui` (front-end). Both
  commands fail when statement coverage falls below 75%; the Go threshold
  covers the application and library packages and excludes `tools/`. Locally
  the tables are printed and saved under `.cache/coverage/`; in CI they appear
  in the workflow run summary and as downloadable `coverage-go`/`coverage-web`
  artifacts. The Pages workflow publishes the browseable HTML reports under
  https://romankreisel.github.io/decision-forge/coverage/ on every merge to
  `main`.

  While iterating, `npm run check:unit` runs everything except the E2E suite in
  about a minute (the stages run in parallel), and `npm run check:fast` runs
  only gofmt, `go vet` and ESLint. Per-stage logs land in
  `.cache/check/<stage>.log`; `.cache/check/summary.json` has the timings. Run
  the full `check` before opening the pull request. CI runs the same stages as
  parallel jobs (`web`, `go`, `e2e`) plus a Windows validation job on pull
  requests; pushes to `main` do not re-run CI because the merged content was
  checked on the pull request. Changes that touch only documentation
  (`README.md`, `CONTRIBUTING.md`, `SECURITY.md`, `LICENSE.txt`,
  `marketing.html`, or `docs/**`) skip `web`, `e2e`, and the Windows job; ADR
  corpus changes under `docs/adr/` still run the `go` job so ADR lint stays
  enforced.

- Run `npm run build` as well when you change build inputs, the OpenAPI surface,
  generated files, embedded assets, or the Angular bundle. Release builds embed
  gzipped web-UI assets and omit symbols and Swagger UI; `npm run build:debug`
  produces `dfcli-debug` with symbols and Swagger UI for debugging.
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
3. The workflow verifies the tag matches `version.json`, builds Windows x64 (portable zip plus per-user Inno Setup installer), Linux x64, and macOS x64/arm64 archives with `SHA256SUMS`, and creates the GitHub Release. A suffix such as `-rc.1` marks it as a pre-release.
4. The Windows installer is smoke-tested on the Windows runner before publication: silent per-user install, Start Menu shortcut, user PATH entry, `dfcli --version`, and silent uninstall. Builds are currently unsigned; Windows SmartScreen may warn on browser downloads.

The Windows installer can also be built locally. Install Inno Setup 6.7 or newer
(`winget install JRSoftware.InnoSetup`), run `npm run build`, then
`npm run build:installer`. Artifacts go to `dist-release/`. To reproduce the
release smoke test locally, install the built setup and run
`pwsh -NoProfile -File tools/smoke-release-installer.ps1 -InstallerPath <setup.exe> -Version <version>`;
the test refuses to run when DecisionForge is already installed.

### WinGet

> Temporarily disabled while the initial package awaits approval in
> `microsoft/winget-pkgs`. Re-enable the `workflow_run` trigger in
> `.github/workflows/winget.yml` after approval.

WinGet updates are automated for every stable release after the initial package
exists in `microsoft/winget-pkgs`:

- Initial submission (one time): publish a stable release, then run
  `wingetcreate new <installer-url>` and submit the resulting manifest PR for
  `RomanKreisel.DecisionForge`. Use the installer asset
  `decision-forge-<version>-windows-x64-setup.exe`. Review the generated
  manifest before submitting: Inno installer type, user scope, interactive and
  silent install modes, `UpgradeBehavior: install`, `Commands: [dfcli]`, silent
  switches `/VERYSILENT /SUPPRESSMSGBOXES /NORESTART` (`/SILENT` for
  `silentWithProgress`), publisher `Roman Kreisel`, and MIT license. The
  submitting account must complete Microsoft's one-time CLA process.
- Enable automation: add a `WINGET_TOKEN` repository secret and set the
  repository variable `WINGET_PACKAGE_PUBLISHED=true`. The token is a classic
  GitHub PAT with the `public_repo` scope for the account that maintains the
  package; fine-grained tokens are not supported by `wingetcreate`.
- `.github/workflows/winget.yml` runs after a successful Release workflow and
  opens a manifest update PR with the new version, asset URL, and SHA-256.
  It downloads a pinned `wingetcreate` release, verifies its SHA-256 before
  execution, and runs it from an isolated temporary directory. Prerelease tags
  are skipped. Use the workflow's manual dispatch with a tag to retry a failed
  submission. The PR still needs WinGet validation and merge before users see
  the update.

### Homebrew

The macOS package is maintained in the `RomanKreisel/homebrew-tap` repository as
`Formula/decision-forge.rb`, which installs `dfcli` for Apple Silicon and Intel.
Updates are automated for every stable release:

- Enable automation: add a `TAP_TOKEN` repository secret. The token is a
  fine-grained GitHub PAT for the account that maintains the tap with
  `Contents: Read and write` access to `RomanKreisel/homebrew-tap`.
- `.github/workflows/homebrew.yml` runs after a successful Release workflow,
  reads the macOS SHA-256 values from the release's `SHA256SUMS`, and pushes the
  updated version and checksums to the tap's `main` branch. Prerelease tags are
  skipped. Use the workflow's manual dispatch with a tag to retry a failed
  update.
- Manual fallback: update `version` and both `sha256` values in
  `Formula/decision-forge.rb` from `SHA256SUMS` and push to the tap. The tap
  repository's `Test formula` workflow validates `brew install`, `brew test`,
  and `dfcli --version` on macOS arm64 and Intel.

## Security

Do not report security vulnerabilities in public issues. See
[`SECURITY.md`](SECURITY.md).
