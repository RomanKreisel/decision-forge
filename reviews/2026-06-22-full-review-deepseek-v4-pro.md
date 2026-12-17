# DecisionForge — Full-Scale Code Review

- **Date:** 2026-06-22
- **Reviewer:** opencode (model: `deepseek-v4-pro`)
- **Scope:** Entire repository — Go CLI (`apps/cli/`), shared Go packages (`pkg/`), Angular web UI (`apps/web-ui/`), tooling (`tools/`), configuration, tests, and documentation.
- **Method:** Read-only review of every production source file plus delegated exploration of directory structure, dependency graph, and configuration files.

## Original Query

> Perform a full scale code review on the full codebase. Point the top 3 (severity) issues from an architectural point first, then continue with the top 3 issues in those fields: functional, security, maintainability (code documentation, SOLID, DRY, etc.) and performance.

## Summary

The codebase is a clean, early-stage Go CLI tool with an embedded Angular SPA, well-documented by its own ADRs, and showing strong typing on both sides. The most critical problems are: (1) the monolithic binary couples CLI, API, Swagger UI, and Angular SPA into a single Go process with no separable layers; (2) the frontmatter parser is line-based rather than YAML-aware, creating correctness risks as the ADR format evolves; and (3) pervasive O(N²) behavior in the lint/list pipeline will become a real bottleneck once ADR corpora grow. Beyond that, command injection risk via `$EDITOR`, silent error suppression in core operations, and large-scale code duplication in the CLI presentation layer are the next priorities.

---

## 1. Architectural Issues (Top 3 by Severity)

### A1 — HIGH: Monolithic binary couples CLI, API, Swagger UI, and Angular SPA into one process

**Locations:** `apps/cli/cmd/web.go:33-70`, `apps/cli/web-ui/webui.go:16-27`, `pkg/api/api.go:47-95`, `pkg/cli-mock/mock.go:9-17`

The entire web serving stack — Huma REST API, embedded Swagger UI, embedded Angular SPA — is served from the same `http.ServeMux` in `web.go`. The Angular SPA is compiled and embedded via `//go:embed dist/browser` (`webui.go:16`) into the CLI binary. The mock API handler (`cli-mock/mock.go`) is wired in at compile time (`web.go:33: handler := &climock.Handler{}`) rather than injected. There is no shared `http.Handler` contract between the CLI web server and a future backend — the API module (`pkg/api/`) owns its own `*http.ServeMux` construction inside `NewRouter()`, making it impossible to mount under a sub-path without wrapping. Every UI change requires a full Go recompilation cycle (Angular build → embed → Go build). The three planned operational modes (Standalone / Synced / Cloud) share zero infrastructure — "Cloud mode" is implemented by returning hard errors in CLI commands (`adr_create.go:46`, `adr_edit.go:36-38`) rather than routing through a swappable backend.

**Fix:** Define a `Backend` interface and have the CLI `web` command construct one (file-based or remote). Move the web server into its own package that receives a `Backend` and returns an `http.Handler`. Decouple the Angular build from the Go binary (serve it separately in development; embed only for single-binary distribution builds).

### A2 — HIGH: Pervasive package-level mutable state makes commands non-reentrant and blocks `t.Parallel()`

**Locations:** `apps/cli/cmd/adr.go:14-17`, `apps/cli/cmd/adr_create.go:16-21`, `apps/cli/cmd/adr_list.go:15-19`, `apps/cli/cmd/adr_lint.go:13-14`, `apps/cli/cmd/web.go:26-28`, `apps/cli/cmd/init.go:24-26`, `apps/cli/cmd/adr.go:79-81`, `apps/cli/cmd/adr_create.go:158-163`, `pkg/api/api.go:17-20`

At least 11 package-level variables (`adrOrg`, `adrProjectRoot`, `adrCreateTitle`, `adrCreateTemplate`, `adrCreateNoEdit`, `adrCreateNoLint`, `adrListStatus`, `adrListQuery`, `adrListFormat`, `adrEditNoLint`, `adrLintVerbose`, `noBrowser`, `port`, `orgPath`, `projectRoot`) plus function variables (`editorRunner`, `isTTYFn`) are mutated by flag registration and command execution. In `pkg/api/`, `legacySpecJSON` and `latestSpecJSON` are package-level `[]byte` slices written by `NewRouter()`. Tests must manually save/restore all globals (`cmd_test.go` and `adr_test.go` do this extensively). Zero tests call `t.Parallel()`. This pattern also prevents the CLI from being used as a library (Cobra commands execute against global state).

**Fix:** Use Cobra's `RunE` closure to capture per-invocation state; move flag variables into command-scoped structs; inject `editorRunner` and `isTTYFn` as fields rather than package-level variables; return OpenAPI specs from `NewRouter` as values rather than writing package globals.

### A3 — MEDIUM: Date-stamped API versioning with global spec cache creates maintenance debt before any real API exists

**Locations:** `pkg/api/api.go:47-95`, `pkg/api/legacy.go:10-27`, `pkg/api/latest.go:10-27`

`NewRouter()` creates two Huma API instances (Legacy and Latest), marshals their OpenAPI specs into package-level byte slices, and registers separate handlers for `/api/openapi/legacy.json` and `/api/openapi/latest.json`. Type names hardcode dates (`HealthBody20260616`, `HealthOutput20260616`, `HealthBody20260617`, `HealthOutput20260617`). There is only a single `health` endpoint — no real API surface to version. The `Handler` interface (`api.go:12-15`) must be extended with every new API version's endpoint methods, breaking all implementations (currently just `cli-mock`). Calling `NewRouter()` twice races on the spec byte slices. "Latest" becomes "Legacy" over time, requiring constant renaming.

**Fix:** Use a single Huma API instance with path-prefix routing for versioned endpoints. Derive version suffixes from a single `map[string]huma.API` keyed by version date. Remove the package-level spec cache and return specs from a method or compute them lazily.

---

## 2. Functional Issues (Top 3)

### F1 — HIGH: Line-based frontmatter parser incorrectly splits on `---` appearing in the body markdown

**Locations:** `pkg/adr/adr.go:50-95`

`ParseBytes` splits the file content on `\n` and scans for the first line equal to `---` (after `\r` trimming) as the closing delimiter. The scanner stops at the *first* such line after the opening delimiter. However, if the body markdown begins with a horizontal rule (`---`), or if YAML content contains a bare `---` at column 0 (e.g., an unquoted scalar value in a flow mapping), the parser finds a premature closing delimiter and silently truncates the frontmatter. The test `TestParse_DashesInsideBlockScalar` only covers the case where `---` appears inside an indented YAML block scalar — it does not test `---` in the body. A user adding a horizontal rule immediately after the frontmatter (e.g., `## Context\n\n---\n\nSome text.`) would trigger silent frontmatter truncation without error.

The code also does not handle the YAML `...` (end-of-document) marker, which is a valid alternative closing delimiter in YAML 1.2.

**Fix:** Use `yaml.NewDecoder` to properly tokenize the YAML frontmatter, or at minimum enforce a blank line after the closing `---` and validate that it precedes a Markdown section heading.

### F2 — MEDIUM: Parse errors in `List` and `Lint` are silently swallowed — users get partial data with no warning

**Locations:** `pkg/adr/list.go:43-44`, `pkg/adr/lint.go:50-51`

In `List()`:
```go
adr, err := Parse(path)
if err != nil {
    continue  // silently skips malformed ADR
}
```

And in `LintFile()`:
```go
otherAdr, err := Parse(otherPath)
if err != nil {
    continue  // silently skips during duplicate-ID scan
}
```

If a directory contains 20 ADRs and 3 fail to parse, the user sees 17 entries with no indication of skipped files. There is no stderr warning, no count of skipped files, and no summary. The `Lint` function does record parse errors as findings, but `LintFile`'s duplicate-ID check and `List` both drop them silently.

**Fix:** Log skipped files to stderr with a brief reason. Return a count or slice of skipped filenames alongside results. At minimum, print a summary line like "Skipped 3 unparseable files."

### F3 — MEDIUM: Template rendering uses naive byte replacement — no escaping, sequential side-effects, false matches

**Locations:** `pkg/adrtemplate/render.go:10-15`, `pkg/adr/create.go:29-34`

`Render()` uses `bytes.ReplaceAll` in a sequential loop over `Replacement` pairs. This has three failure modes:
1. If a title contains text matching another token (e.g., `"Implement UUID v4 parsing for <uuid-v4>"`), that substring gets replaced again by the `<uuid-v4>` → UUID step.
2. Replacements are sequential — the output of one replacement becomes input to the next, so `{Token: "---", Value: "..."}` would propagate through all subsequent steps.
3. There is no escaping mechanism — if a user wants a literal `<uuid-v4>` in their ADR body, it's impossible.

While the current token set is unlikely to collide, the design is fragile and will break as the token set grows.

**Fix:** Use `text/template` from the Go standard library with `template.FuncMap` for safe token substitution. This provides proper escaping and avoids sequential side-effects.

---

## 3. Security Issues (Top 3)

### S1 — MEDIUM: Command injection risk via `$EDITOR` / `$VISUAL` with shell-like field splitting

**Locations:** `apps/cli/cmd/adr.go:83-102`

```go
editor := os.Getenv("VISUAL")
if editor == "" {
    editor = os.Getenv("EDITOR")
}
// ...
fields := strings.Fields(editor)
c := exec.Command(fields[0], append(fields[1:], path)...)
```

`strings.Fields` splits the editor string on whitespace, treating the first field as the command and the rest as arguments. This is shell-like splitting without shell safety. If `$EDITOR` is set to `code --install-extension malicious` or a path to an arbitrary script, it executes with the user's privileges. There is no validation that the resolved binary is an actual editor — any executable pointed to by `$VISUAL`/`$EDITOR` will be run. Additionally, the PATH lookup via `exec.Command` (which uses `LookPath` internally for relative paths) could resolve an attacker-controlled binary if the user's PATH is compromised upstream.

**Fix:** Use `os/exec.LookPath` to resolve to an absolute path, then verify the binary is an executable. Avoid `strings.Fields` — require `$EDITOR` to be a single executable path. If argument passing is needed, add a separate `--editor-args` CLI flag.

### S2 — MEDIUM: Unsanitized user-controlled strings emitted directly to terminal output — ANSI injection surface

**Locations:** `apps/cli/cmd/adr_list.go:99,148-155`, `apps/cli/cmd/adr_lint.go:75`

ADR titles, filenames, UUIDs, and template names come from user-controlled sources (the `--title` flag, YAML frontmatter parsed from markdown files, interactive input via `bufio.Reader`) and are interpolated directly into `fmt.Printf`/`fmt.Print`/`fmt.Fprintf(os.Stderr, ...)` calls. The `printListTable` and `printLintTable` functions compute column widths via `utf8.RuneCountInString` on raw user data — if an ADR title contains ANSI escape sequences, they count toward column width as ordinary runes but will be interpreted by the terminal on display, breaking column alignment and potentially hiding lines or faking lint statuses.

For example, a malicious ADR with title `\x1b[31mBAD\x1b[0m` would render as red text in the table, and the column width computation would treat these 10 characters as 10 runes while the terminal renders them as 3 visible characters.

**Fix:** Strip ANSI escape sequences from user-provided strings before display. Use a terminal-safe output library or at minimum apply a regex filter (`\x1b\[[0-9;]*m`) to all untrusted output.

### S3 — LOW: Org dir resolution performs no path-traversal validation on every CLI command

**Locations:** `apps/cli/cmd/adr.go:67`

```go
orgDir := filepath.Join(root, filepath.FromSlash(orgCfg.Path))
```

The org directory path comes from `config.yml` and is blindly joined with the project root — no traversal guard exists in `resolveOrgDir()`. While `WriteDefaultConfig` validates the path at init time (`pkg/config/config.go:111`), and the template path is guarded (`adr_create.go:121`), the org path itself is trusted on every subsequent command. A hand-edited or malicious `config.yml` containing `path: ../../etc` would let every ADR command read/write files outside the project root. Since `.decision-forge/config.yml` is committed to the repository, a supply-chain attack on the repo could inject a malicious path.

**Fix:** Add a traversal guard in `resolveOrgDir()` identical to the one in `WriteDefaultConfig`: resolve the joined path to absolute, check it has the project root as a prefix.

---

## 4. Maintainability Issues (Top 3)

### M1 — HIGH: No Go doc comments on any exported type, function, or method across `pkg/`

**Locations:** `pkg/adr/adr.go:12-32,38,42,50,97`, `pkg/adr/create.go:13`, `pkg/adr/list.go:11-18,20,72`, `pkg/adr/lint.go:11,76`, `pkg/adr/resolve.go:8`, `pkg/adr/validate.go:12-17,33`, `pkg/config/config.go:13-18,25,29,33,38,54,65,99`, `pkg/config/org_config.go:11-18,21,25,38,54`, `pkg/api/api.go:12-15,22,47,97-126`, `pkg/api/legacy.go:10-14,18`, `pkg/api/latest.go:10-14,18`, `apps/cli/web-ui/webui.go:29,33,41,49,70,78`, `pkg/cli-mock/mock.go:9,11,15`, `pkg/adrtemplate/render.go:5-8,10`, `pkg/adrtemplate/adrtemplate.go:13,15`

Every single exported declaration in the Go packages lacks a doc comment. This is non-idiomatic Go — `golint` / `revive` / `staticcheck` would flag every one. The ADRs explicitly plan `pkg/adr` as a shared library between CLI and backend, and contributors (or the LLM-based ADR creation feature in the roadmap) will encounter undocumented symbols. Representative examples:

- `func Parse(path string) (*ADR, error)` — no description of expected file format, error conditions, or return semantics
- `func Create(orgDir, title string, templateBytes []byte) (string, error)` — no documentation of UUID generation, filename convention, or template token semantics
- `type Finding struct { ... }` — no description of what `Line` (zero meaning file-level, or 1-indexed?) or `Severity` (what values?) mean
- `func ShortestUniquePrefix(target string, all []string) string` — no description of case sensitivity or behavior on single-element inputs

**Fix:** Add `// Name description.` doc comments to every exported declaration. Enable `revive` in CI (`gofumpt` or `golangci-lint`). This is a few hours of work with immediate payoff for external contributors.

### M2 — HIGH: Massive code duplication in terminal table rendering and test helpers

**Locations:** `apps/cli/cmd/adr_list.go:81-156` vs `apps/cli/cmd/adr_lint.go:64-131`; `pkg/adr/adr_test.go:293-304`; `apps/cli/cmd/adr_list.go:169-178` used by `apps/cli/cmd/adr_lint.go:65`; `apps/cli/cmd/adr_list.go:208-214` used cross-file by `adr_lint.go:94,100`

`printListTable` (76 lines) and `printLintTable` (68 lines) implement the identical 5-step algorithm:
1. Build raw data matrix (headers + rows)
2. Compute column widths via `utf8.RuneCountInString`
3. Pad cells via `padRight`
4. Apply ANSI colorization
5. Print with inter-column spacing

The colorization functions are duplicated or cross-referenced: `colorizeStatus`/`colorizeLint`/`colorizeSeverity`/`colorizeHeader` each exist in one file and are called from the other via implicit package-scope access. `supportsColor()` is defined in `adr_list.go:169` but called from `adr_lint.go:65`. `padRight()` is defined in `adr_list.go:208` but called from `adr_lint.go:94,100`. Both functions are utilities, not conceptually tied to either command.

Additionally, `pkg/adr/adr_test.go:293-304` implements `contains`/`containsImpl` as a manual substring search instead of using `strings.Contains`.

`pkg/api/legacy.go` and `pkg/api/latest.go` are structurally identical except for date strings — a clear candidate for parameterization.

**Fix:** Extract a shared `table` package with a `TableRenderer` struct accepting headers, rows, and column-specific colorizer functions. Replace the hand-rolled `contains` with `strings.Contains`. Template the API version registration with a version parameter.

### M3 — MEDIUM: `panic()` in `init()` functions — CLI commands crash immediately instead of surfacing errors

**Locations:** `apps/cli/cmd/adr.go:22`, `apps/cli/cmd/init.go:16`, `apps/cli/web-ui/webui.go:25`

```go
func init() {
    cwd, err := os.Getwd()
    if err != nil {
        panic(fmt.Errorf("get working directory: %w", err))
    }
    // ...
}
```

Three different `init()` functions call `panic()` on errors. If the working directory is unreadable (e.g., deleted between shell startup and command execution), the CLI crashes with a stack trace instead of a user-friendly error. `webui.go:25` panics if the embedded filesystem subtree can't be resolved — this is a build-time invariant that *should* be caught at build time (via `go generate` validation), not at runtime.

This also creates an inconsistency: library code (`pkg/`) returns errors properly via `fmt.Errorf` with `%w` wrapping, while command registration code (`apps/cli/cmd/`) panics. A developer reading the codebase sees two different error philosophies in adjacent files.

**Fix:** Move `os.Getwd()` calls into command `RunE` functions where they can return errors normally. For `webui.go`, validate the embedded filesystem at build time via `go generate` / test; remove the runtime panic.

---

## 5. Performance Issues (Top 3)

### P1 — HIGH: `printListTable` (default `adr list` output) parses every ADR twice — once via `List`, once via `Lint`

**Locations:** `apps/cli/cmd/adr_list.go:46,82-85`

The `adr list` command's `RunE` calls `adr.List(orgDir)` at line 46, which reads and YAML-parses every `.md` file. Then `printListTable` at line 85 calls `adr.Lint(orgDir)`, which reads and parses every `.md` file **again** just to populate the LINT column. Each parse involves `os.ReadFile` + YAML unmarshal. For a corpus of N files, the default table output does 2N parse operations. JSON and YAML formats (`printListJSON`, `printListYAML`) skip the second parse but are not the default.

Note that `printListTable` also discards the error from `resolveOrgDir()` at line 82 (`orgDir, _ := resolveOrgDir()`), meaning if config is removed between the initial resolution and the table rendering, `adr.Lint("")` runs against the empty string path.

**Fix:** Compute lint findings during `List` and attach them to `ADRSummary`. Alternatively, have `Lint` accept pre-parsed `[]*ADR` to avoid redundant I/O. Pass the already-resolved `orgDir` into `printListTable` as a parameter.

### P2 — MEDIUM: `LintFile` is O(N) when called per-file — O(N²) across a full sync

**Locations:** `pkg/adr/lint.go:31-58`

`LintFile` does its own full-directory scan to detect duplicate UUIDs (lines 32-57):
```go
entries, err := os.ReadDir(orgDir)
// ... for each entry, Parse and compare UUID ...
```
This is O(N) per call. When a single ADR is linted (via `adr lint <prefix>` or after `adr create`/`adr edit`), it parses all N ADRs. If a batch operation (sync, import, or script) lints N files sequentially, this becomes O(N²). Compare with the bulk `Lint()` function which builds a `uuidToFiles` map in a single pass (O(N)). The per-file path ignores the existing efficient bulk implementation.

**Fix:** Have `LintFile` accept a pre-built `map[string][]string` of ID→filenames, or extract duplicate detection into a standalone function and have callers pass the precomputed map.

### P3 — LOW: `bytes.NewReader` allocated on every SPA asset request

**Locations:** `apps/cli/web-ui/webui.go:66`

```go
http.ServeContent(w, r, name, modTime, bytes.NewReader(content))
```

Every request for an Angular SPA asset creates a new `bytes.Reader` from the embedded `[]byte`. The Angular `main-*.js` bundle is typically 200–500 KB in production builds. `http.ServeContent` requires an `io.ReadSeeker` for range request support, and `bytes.NewReader` satisfies this interface but allocates a new reader on every invocation. For a locally-running dev server this is negligible, but for the eventual Synced/Cloud mode where the server may handle multiple concurrent users, repeated allocations of the same static content are unnecessary.

**Fix:** Pre-create `bytes.Reader` instances at startup and store them in a `sync.Map` keyed by filename, or use `strings.NewReader` (lighter allocation). Since embedded files are immutable, this is a safe one-time cache.

---

## Notable Positive Observations

- **Comprehensive ADR dogfooding** — the project uses its own tool to manage 20 architectural decisions in `docs/adr/`, validating the tool against a real corpus.
- **Frontmatter parser handles CRLF and BOM** (`adr.go:52-53`) — cross-platform line ending support is deliberate and tested.
- **YAML block scalar test** (`adr_test.go:161: TestParse_DashesInsideBlockScalar`) — aware of YAML's `|` scalar and the `---` inside it.
- **Idempotent init** — `WriteDefaultConfig`, `WriteDefaultOrgConfig`, and `WriteDefaultTemplate` all check for existing files and preserve user modifications.
- **Path traversal guard for templates** (`adr_create.go:121`) with absolute path resolution and separator-aware prefix check.
- **Type-narrowing runtime guards in Angular** — `isSettingsData()` (`settings.service.ts:39-44`) uses TypeScript type predicates rather than `as` casts.
- **Angular `OnPush` change detection** as the schematic default (`app.ts:8`, `home.component.ts:8`) — avoids zone.js performance pitfalls.
- **Embedded Swagger UI via `//go:embed`** (`swagger.go:7-14`) — clean, auditable, no opaque byte slices in source.
- **Single-binary distribution goal** — embedding the Angular SPA into the Go binary enables a zero-dependency deployment for the Standalone mode.

---

## Suggested Remediation Order

1. **M1** (doc comments) — lowest effort, highest impact on contributor experience; unblocks `revive`/`golint` in CI.
2. **A2** (package-level state) — prerequisite for `t.Parallel()`, library reuse, and test reliability.
3. **F1** (frontmatter parser) — correctness; a single horizontal rule in the body silently corrupts ADR parsing.
4. **M2** (DRY — table rendering) — eliminates ~140 lines of duplicated code; enables consistent terminal output behavior.
5. **S1** (`$EDITOR` command injection) — security fix affecting every `adr edit` invocation.
6. **P1/P2** (O(N²) parsing) — performance tax on every `list`/`lint`/`edit`; will bite when ADR count grows.
7. **A1** (monolithic binary) — architectural prerequisite for the Synced/Cloud modes described in the project's own ADRs.
8. **F2/F3** (silent errors, naive templates) — quality-of-life improvements that reduce user confusion.
9. **S2/S3** (ANSI sanitization, path traversal guard) — defense-in-depth hardening.
10. **P3** (SPA asset caching) — micro-optimization; defer until the web server serves concurrent users.
