# DecisionForge — Full-Scale Code Review

- **Date:** 2026-06-22
- **Reviewer:** opencode (model: `glm-5.2`)
- **Scope:** Entire repository — Go CLI (`apps/cli/`), shared Go packages (`pkg/`), Angular web UI (`apps/web-ui/`), tooling (`tools/`), configuration, tests, and documentation.
- **Method:** Read-only review of every production source file plus parallel delegated audits of the Angular app and Go tests/config. Static analysis attempted via `go vet`/`gofmt` (validation tool timed out).

## Original Query

> Perform a full scale code review on the full codebase. Point the top 3 (severity) issues from an architectural point first, then continue with the top 3 issues in those fields: functional, security, maintainability (code documentation, SOLID, DRY, etc.) and performance.

## Summary

The codebase is small but unusually well-governed by ADRs and shows strong typing discipline on both the Go and Angular sides. The most pressing problems are: (1) the domain layer has no persistence abstraction, contradicting the project's own ADRs and blocking the planned backend; (2) pervasive package-level mutable state makes commands non-reentrant and tests brittle; (3) a real cross-platform path bug silently breaks Linux when `config.yml` was authored on Windows. Supply-chain hygiene for the embedded Swagger UI bundle is the top security risk. Documentation gaps and DRY violations are the main maintainability concerns, and the lint/list pipeline is O(N²) in the ADR corpus size.

---

## 1. Architectural Issues (Top 3 by Severity)

### A1 — HIGH: No persistence/repository abstraction; filesystem I/O hardcoded in the domain layer

**Locations:** `pkg/adr/create.go:13-41`, `pkg/adr/lint.go:11-139`, `pkg/adr/list.go:20-70`, `pkg/adr/resolve.go:8-34`

Every ADR operation directly calls `os.ReadFile`/`os.WriteFile`/`os.ReadDir`. The README and multiple ADRs (`docs/adr/database-abstraction-layer-for-provider-flexibility_*.md`, `docs/adr/bbolt-embedded-key-value-store-as-database-provider_*.md`) describe a future database backend with repository interfaces, but the current code has **zero abstraction**. "Cloud mode" is implemented by returning hard errors in CLI commands (`apps/cli/cmd/adr_create.go:46`, `apps/cli/cmd/adr_edit.go:36-38`) rather than routing through a swappable repository. The `pkg/cli-mock` package only mocks the API `Handler` (with hardcoded health responses), not the ADR persistence layer. When the backend is built, all of `pkg/adr/*` will need rewriting or duplication, and the CLI/backend cannot share domain logic as the ADRs intend.

**Fix:** Introduce a `Repository` interface (`List`, `Get`, `Create`, `Lint`) in `pkg/adr` with an `FSRepository` implementation; have commands depend on the interface, enabling a future `DBRepository`.

### A2 — HIGH: Pervasive package-level mutable state makes commands non-reentrant and tests brittle

**Locations:** `apps/cli/cmd/adr.go:14-17`, `adr_create.go:16-21`, `adr_list.go:15-19`, `web.go:26-28`, `init.go:24-26`, `adr.go:79-81`, `adr_create.go:158-163`, `pkg/api/api.go:17-20`

At least 11 package-level variables (`adrOrg`, `adrProjectRoot`, `adrCreateTitle`, `adrCreateTemplate`, `adrCreateNoEdit`, `adrCreateNoLint`, `adrListStatus`, `adrListQuery`, `noBrowser`, `port`, `orgPath`, `projectRoot`) plus function variables (`editorRunner`, `isTTYFn`) plus `pkg/api`'s `legacySpecJSON`/`latestSpecJSON` byte slices are mutated by `NewRouter`. Tests must manually save/restore all of them (`apps/cli/cmd/adr_test.go:33-63`). This blocks `t.Parallel()` (confirmed: zero `t.Parallel()` calls in the repo), makes the code non-reentrant when used as a library, and means any new flag silently extends the save/restore surface.

**Fix:** Move per-invocation state into a command `Options` struct constructed in `RunE`; inject dependencies (editor runner, TTY check) via fields on that struct.

### A3 — MEDIUM: Premature date-versioned multi-spec API abstraction with global spec cache

**Locations:** `pkg/api/api.go:47-95`, `pkg/api/latest.go:10-27`, `pkg/api/legacy.go:10-27`

`NewRouter` builds two `huma.API` instances (Legacy + Latest), marshals their OpenAPI specs into package-level `legacySpecJSON`/`latestSpecJSON`, and exposes `GetLegacySpec()`/`GetLatestSpec()` getters that return `nil` unless `NewRouter` has been called first (a coupling the tests explicitly document: `pkg/api/api_test.go:159-184`). Calling `NewRouter` twice races on those byte slices. Type names hardcode dates (`HealthOutput20260616`, `HealthOutput20260617`) — "Latest" becomes "Legacy" over time, requiring constant renaming. For only two health endpoints, this is heavy structure with poor evolvability.

**Fix:** Return the specs from `NewRouter` as values, or lazy-compute them per request; derive version suffixes from a single source rather than baking dates into type names.

---

## 2. Functional Issues (Top 3)

### F1 — HIGH: Cross-platform path bug — Windows backslashes stored in `config.yml`

**Locations:** `pkg/config/config.go:115`, `.decision-forge/config.yml:4`

`WriteDefaultConfig` uses `filepath.Rel(absRoot, absOrgDir)` which on Windows produces `docs\adr`. That value is marshaled into `.decision-forge/config.yml` (the committed file literally has `path: docs\adr`). On Linux, `resolveOrgDir` calls `filepath.FromSlash("docs\adr")` — but Linux's `FromSlash` only replaces `/`, so the backslash survives — then `filepath.Join(root, "docs\adr")` produces a path containing a literal backslash, breaking the org dir. The use of `filepath.Rel` (OS-specific output) and `filepath.FromSlash` (assumes forward-slash input) is asymmetric.

**Fix:** Always store forward-slash paths in YAML: call `filepath.ToSlash(orgDirRel)` before marshaling; validate on load with `filepath.IsAbs`/traversal check.

### F2 — MEDIUM: `printListTable` re-calls `resolveOrgDir()` ignoring the error and re-runs full lint

**Locations:** `apps/cli/cmd/adr_list.go:82,85`

`printListTable` calls `orgDir, _ := resolveOrgDir()` (error discarded) and then `adr.Lint(orgDir)`. If the second `resolveOrgDir()` fails (e.g., config removed between calls), `adr.Lint("")` returns an error finding that pollutes every row. `RunE` already resolved the org dir and parsed all files via `adr.List(orgDir)` — the table path then parses them all again via `adr.Lint`. The lint column is computed even when not visually needed.

**Fix:** Pass the already-resolved `orgDir` (and optionally the parsed summaries) into `printListTable`; never ignore errors from `resolveOrgDir`.

### F3 — MEDIUM: Non-deterministic ordering of lint findings with `Line == 0`

**Locations:** `pkg/adr/lint.go:60-71`, `pkg/adr/lint.go:125-136`

The comparator groups by file, then orders by line, but for two findings on the same file with both `Line == 0` it returns `false` (i.e., "not less") in both directions — they're treated as equal. `sort.Slice` is **not stable**, so their relative order is non-deterministic across runs for the same input. This affects CI reproducibility and goldens.

**Fix:** Use `sort.SliceStable`, or add a tiebreaker (e.g., by `Severity` then `Message`).

---

## 3. Security Issues (Top 3)

### S1 — HIGH: Swagger UI download uses `@latest` and auto-baselines the hash

**Locations:** `tools/download-swagger/main.go:18,23,93-118`

The tool fetches `https://unpkg.com/swagger-ui-dist@latest/...` and computes the sha256 **after** download, storing it as the trusted baseline (`main.go:109-116`). On the first run with no stored hash, the downloaded content is trusted unconditionally and becomes the baseline (`main.go:50` only warns). A compromised CDN, MITM, or hijacked `swagger-ui-dist` npm publication establishes a malicious baseline that all future runs accept. The hash only detects tampering *between* runs. Additionally, `http.Get(url)` (`main.go:94`) has no timeout and `io.ReadAll(resp.Body)` (`main.go:104`) has no size cap. The downloaded JS is embedded into the CLI binary via `//go:embed` (`pkg/api/swagger.go:10-14`) and served to every web UI user.

**Fix:** Pin an exact version + committed known-good sha256; compare every download against it; use `&http.Client{Timeout: 30*time.Second}` and `io.LimitReader`.

### S2 — MEDIUM: Org dir resolution performs no path-traversal validation

**Locations:** `apps/cli/cmd/adr.go:67`

`orgDir := filepath.Join(root, filepath.FromSlash(orgCfg.Path))` blindly joins a user/config-supplied path. If a malicious or corrupted `config.yml` contains `path: ../../etc`, `orgDir` escapes the project root and all subsequent reads/writes target files outside the project. The `init` command validates this (`pkg/config/config.go:111`), and the template path is validated (`apps/cli/cmd/adr_create.go:121`), but `resolveOrgDir` — used by every ADR command — does not. Since `.decision-forge/config.yml` is committed to the repo, a supply-chain attack on the repo could inject a malicious path.

**Fix:** Reuse the `WriteDefaultConfig` traversal check in `resolveOrgDir` (and `Load`).

### S3 — MEDIUM: Local web server has no HTTP timeouts or request size limits

**Locations:** `apps/cli/cmd/web.go:82`

`http.Serve(listener, mux)` uses the zero-value `http.Server` with no `ReadTimeout`, `ReadHeaderTimeout`, `WriteTimeout`, `IdleTimeout`, or `MaxHeaderBytes`. Although bound to `127.0.0.1`, any local process (or a script the user runs) can hold connections indefinitely (slowloris) or send oversized headers/bodies. There is also no graceful shutdown on SIGINT — in-flight requests are dropped abruptly.

**Fix:** Construct `&http.Server{ReadHeaderTimeout: 5*time.Second, ReadTimeout: 30*time.Second, WriteTimeout: 30*time.Second, IdleTimeout: 120*time.Second, MaxHeaderBytes: 1<<20, Handler: mux}` and `signal.Notify` + `server.Shutdown(ctx)` for graceful exit.

---

## 4. Maintainability Issues (Top 3)

### M1 — HIGH: No documentation comments on exported functions and types

**Locations:** `pkg/adr/{adr,create,lint,list,resolve,validate}.go`, `pkg/config/{config,org_config}.go`, `pkg/api/{api,latest,legacy,swagger}.go`, `apps/cli/web-ui/webui.go`, `pkg/cli-mock/mock.go`

None of the exported declarations (`Create`, `Lint`, `LintFile`, `List`, `Parse`, `ParseBytes`, `Validate`, `ResolveByUUIDPrefix`, `ToKebab`, `IsADRFile`, `ShortestUniquePrefix`, `Load`, `Save`, `WriteDefaultConfig`, `Exists`, `LoadOrgConfig`, `OrgMode`, `WriteDefaultOrgConfig`, `NewRouter`, `DocsHandler`, `Handler`, `SettingsHandler`, etc.) have Go doc comments. This violates standard Go conventions (`revive`/`golint` flag every one). The ADRs explicitly plan `pkg/adr` as a shared library between CLI and backend — undocumented exports make that integration harder.

**Fix:** Add `// FuncName ...` doc comments to every exported declaration; run `revive` in CI.

### M2 — HIGH: DRY violations — duplicated table-printing algorithm, duplicated test helpers, hand-rolled stdlib functions

**Locations:** `apps/cli/cmd/adr_list.go:81-156` vs `apps/cli/cmd/adr_lint.go:64-131`; `apps/cli/cmd/cmd_test.go:15-32` vs `adr_test.go:154-171`; `pkg/adr/adr_test.go:293-304`; `pkg/api/latest.go:10-27` vs `pkg/api/legacy.go:10-27`

`printListTable` and `printLintTable` both implement the same 5-step algorithm (build raw matrix → compute rune-based column widths → pad → apply ANSI colors → print) — roughly 70 lines duplicated. `captureStdout`/`captureStderr` are near-identical. `pkg/adr/adr_test.go:293-304` hand-rolls `contains`/`containsImpl` instead of `strings.Contains` (and `pkg/config/config_test.go` does the same as `containsStr`/`containsStrImpl`). `latest.go` and `legacy.go` are structurally identical except for dates.

**Fix:** Extract a `printTable(headers, rows, colorizers)` helper; extract a single `captureStream(fn, &os.Stdout)`; delete the hand-rolled `contains` and use `strings.Contains`; template the API version registration.

### M3 — MEDIUM: `.editorconfig` missing `[*.go]` section — fights `gofmt`

**Locations:** `.editorconfig:4-9`

`[*]` sets `indent_style = space` / `indent_size = 2` with no `*.go` override. EditorConfig-aware editors (VS Code, JetBrains) will insert spaces into Go files, directly contradicting `gofmt` (which mandates tabs) and the repo's own `lint:cli` gofmt check (`package.json:17`). This sets a trap for every Go contributor.

**Fix:** Add `[*.go]` with `indent_style = tab` and `indent_size = 4`.

---

## 5. Performance Issues (Top 3)

### P1 — HIGH: O(N²) file parsing — `LintFile` and `ResolveByUUIDPrefix` each parse the whole directory

**Locations:** `pkg/adr/lint.go:11-74`, `pkg/adr/resolve.go:8-34`

`LintFile` parses the target file, then re-parses **every** other `.md` file in the org dir to detect duplicate IDs (`lint.go:32-57`). `ResolveByUUIDPrefix` calls `List(orgDir)`, which parses every file's full frontmatter and builds complete summaries — just to match a UUID prefix that is also present in the filename itself. A single `adr edit <prefix>` therefore parses all files twice (once in `Resolve`, once in `LintFile`'s dup check). For a corpus of N ADRs, each per-file command is O(N); run across N files (e.g., a sync/import loop) this is O(N²).

**Fix:** Scan filenames (which embed the UUID via `IsADRFile`'s regex) for prefix matching; have `LintFile` accept a pre-built `idToFiles` map instead of rebuilding it; cache parsed frontmatter across a single CLI invocation.

### P2 — MEDIUM: `adr list` (table) parses every file twice — once via `List`, once via `Lint`

**Locations:** `apps/cli/cmd/adr_list.go:46,85`

`RunE` calls `adr.List(orgDir)` (parses all files), then `printListTable` calls `adr.Lint(orgDir)` (parses all files again) just to populate the LINT column. The default format is `table`, so this double-parse happens on every plain `dfcli adr list`. JSON/YAML output avoids the second parse but isn't the default.

**Fix:** Compute the lint status during `List` (or have `Lint` accept the already-parsed `[]*ADR`), eliminating the second pass.

### P3 — MEDIUM: `ShortestUniquePrefix` is O(N²) per `List` call

**Locations:** `pkg/adr/list.go:72-87`

For each of N UUIDs, the function tests every prefix length from 1 to 36, and for each prefix it scans all N UUIDs — O(N² · prefix_length). `List` is called by `adr list`, `adr edit <prefix>`, and `adr lint <prefix>`. For 1000 ADRs this is roughly 32M comparisons per invocation.

**Fix:** Sort the UUIDs once and compute the shortest distinguishing prefix by comparing only each UUID with its neighbors; or build a trie.

---

## Notable Positive Observations

- **Disciplined ADR-driven development** — every major decision is recorded; `docs/adr/` is comprehensive and self-consistent.
- **Path-traversal guard for templates** (`adr_create.go:121`) with a dedicated regression test (`adr_create_test.go:139`).
- **Frontmatter parser handles edge cases** — BOM stripping, CRLF, `---` inside YAML block scalars (`adr_test.go:161`).
- **Idempotent init** — `WriteDefaultConfig`/`WriteDefaultOrgConfig`/`WriteDefaultTemplate` all preserve existing user files (with tests).
- **Strict TypeScript setup** — `exactOptionalPropertyTypes`, `noUncheckedIndexedAccess`, `strictTemplates`; Angular `OnPush` is the schematic default.
- **Strong Angular ESLint** — `no-floating-promises`, `prefer-signals`, `require-await`, accessibility rules.
- **Hermetic Swagger tool test** — `tools/download-swagger/main_test.go` uses `httptest.NewServer`, not real network.
- **Type-narrowing runtime guards** in the Angular app avoid `any` casts.

---

## Suggested Remediation Order

1. **S1** (swagger supply chain) — pin version + hash; security exposure ships in every binary.
2. **F1** (Windows path bug) — one-line `filepath.ToSlash` fix; already broken in the committed config.
3. **A1** (repository abstraction) — prerequisite for the backend/Synced/Cloud modes the ADRs describe.
4. **A2** (package-level state) — enables `t.Parallel()` and library reuse; removes the save/restore test tax.
5. **M1/M2** (docs + DRY) — cheap wins that unblock external contributors and the future shared-library split.
6. **P1/P2** (O(N²) parsing) — will bite the moment a real corpus is loaded or a sync loop is added.
