# DecisionForge — Full-Scale Code Review

- **Date:** 2026-12-19
- **Branch:** `review/full-scale-code-review-20261219` (from `main` at `9f8b026`)
- **Scope:** Go packages, CLI/local API, AI/search, export, Angular UI, build/release tooling, launcher, CI workflows.
- **Method:** Static review of production code plus targeted reproductions of the high-impact paths. Baseline `go test ./pkg/... ./apps/cli/... ./apps/launcher/... ./tools/...` passes on `main`.
- **Priority:** Findings are ranked by real-world impact (data loss/security first, then everyday functional correctness and cost/availability).

## Top findings

### 1. Critical — Mermaid style directives inject event handlers into exported HTML (stored XSS)

- **Where:** `pkg/export/markdown.go:228-231` (`unsafeMermaidSVG`), `pkg/export/markdown.go:280-307` (`renderMermaidFigure`), exported pages from `pkg/export/templates.go`.
- **Mechanism:** The only check on renderer SVG is a regex that requires whitespace before an `on*=` attribute. `go-mermaid` interpolates `style` (`fill`, `stroke`, `color`) values unescaped into SVG attributes. A value ending in a quote followed by an event handler has no whitespace before `onmouseover`, so the regex misses it. After `xhtml.Parse`/`xhtml.Render` the payload is emitted as a clean attribute:
  ```text
  flowchart LR
    A-->B
    style A fill:red"onmouseover="alert(1)
  ```
  rendered as `<rect ... fill="red" onmouseover="alert(1)" ...>`.
- **Evidence:** Reproduced with a direct `export.RenderMarkdown` call: output contains `onmouseover="alert(1)"`. The static site templates have no CSP meta tag, so the handler executes on hover; the print endpoint shares the same markup (its `script-src 'none'` CSP blocks inline handlers there).
- **Impact:** Published static site runs attacker JavaScript from untrusted ADR content (cloned repositories, imported/AI-generated Markdown, templates).
- **Fix:** Sanitize the parsed SVG DOM after `xhtml.Parse` with an allowlist (drop all `on*`, scripts, `foreignObject`, external `use`/animations), validate/escape style values before rendering, and add a CSP meta tag to exported pages as defense in depth.

### 2. Critical — Symlinked/junctioned `attachments` root escapes the project and orphan cleanup deletes arbitrary outside files

- **Where:** `pkg/adr/attachments.go:90-130` (`ownerDir`, `checkRealOwnerDir`), `pkg/workspace/service.go:176-194` (`cleanupScope` orphans), `pkg/workspace/service.go:325-391` (`orphans`).
- **Mechanism:** The e085211 fix validates owner folders relative to the *resolved* attachments root, so an `attachments` directory that is itself a symlink/junction to an external directory passes every check. `AttachmentStore.Upload/Get/Replace/Delete/DeleteAll` then read and write outside the project. Separately, `workspace.orphans()` enumerates `adr_dir/attachments` without any link check; every regular file directly in a linked target is treated as a legacy orphan, and `cleanup --scope orphans --confirm` removes them (and files inside UUID-named subdirectories).
- **Evidence:** Reproduced on Windows with a directory junction (equivalent to a Unix symlink):
  - `AttachmentStore.Upload` wrote `attachments/<uuid>/note.txt` into the external target directory.
  - `workspace.Cleanup({scopes:["orphans"], confirm:true})` deleted an unrelated external file (`victim-docs/important.txt`) and reported `Deleted: 1`.
- **Impact:** Arbitrary file deletion outside the project via normal cleanup, and full read/modify/create escape for attachment APIs and AI attachment tools from an untrusted repository.
- **Fix:** Reject a symlinked/junctioned `attachments` root (verify each component from the real ADR directory), apply that check in both `AttachmentStore` and `workspace.orphans`, and re-verify every path before `os.Remove`/`RemoveAll`.

### 3. Critical — Symlinked/junctioned `.summaries` and `.embeddings` directories allow cache writes outside the project and arbitrary deletion during cache cleanup

- **Where:** `pkg/adrsummary/summary.go:829-848` (`writePreviewSidecar`), `pkg/adrsummary/summary.go:870-889` (`writeSidecar`), `pkg/rag/search.go:580-600` (`writeCache`), `pkg/workspace/service.go:157-175` (`cleanupScope` cache), `pkg/workspace/service.go:263-323` (`cachePaths`, `clearCache`).
- **Mechanism:** All cache writers `os.MkdirAll(filepath.Dir(path))` and `WriteFileAtomic` through whatever `.summaries`/`.embeddings` directory exists. `cachePaths` iterates both directories with `os.ReadDir` and `clearCache` deletes every listed file; neither checks that the directory is a real directory inside `adr_dir`.
- **Evidence:** Reproduced with a junctioned `.summaries` and `.embeddings`:
  - `adrsummary.Preview` and `Enrich` wrote `*.preview.*.json` and `*.summary.*.json` sidecars into the external target directory.
  - `workspace.Cleanup({scopes:["cache"], confirm:true})` deleted an unrelated external file (`victim-cache/precious.dat`) and reported `Deleted: 1`.
- **Impact:** Arbitrary outside file deletion via Settings/`dfcli cleanup --cache`; generated JSON files written outside the corpus; same symlink class as the previously fixed owner-directory escapes.
- **Fix:** Validate/reject symlinked cache roots before reading, writing, or cleaning (shared helper with the attachments-root check), and never recursively delete through a linked directory.

### 4. High — Static export publishes attachments referenced only by unselected ADRs; owner-folder symlinks cross owner boundaries

- **Where:** `pkg/export/site.go:114-119` (`included` map built from all `input.ADRs`), `pkg/export/site.go:144` (`collectAttachments(included)`), `pkg/export/site.go:411-463` (`collectAttachments`, `writeAttachments`), `pkg/export/print.go:199-217` (`resolvedAttachmentPath`).
- **Mechanism:**
  1. `buildPages` populates `included` from every ADR in `g.input.ADRs` instead of `g.plan.Included`, and the site (non-print) path passes that full map to `collectAttachments`. Attachments referenced only by proposed/rejected/excluded ADRs are collected and copied into `adr/attachments/...`. (Print mode correctly iterates `g.plan.Included`.)
  2. `resolvedAttachmentPath` only ensures the resolved file is inside the attachments root, not inside the owning ADR's folder. A link `attachments/<A>/alias.png -> ../<B>/secret.png` resolves inside the root, passes `Lstat`, and is exported/inlined under A's name.
- **Impact:** Confidential files attached to deliberately excluded ADRs can appear in the published ZIP/site and print output; ownership boundaries are not enforced.
- **Fix:** Build the resolution map from `g.plan.Included` only; resolve and validate the owner directory as well and require the target to remain inside that owner directory (reject symlink components), both for site and print/export attachment paths.

### 5. High — Every AI chat request sends the current user message to the model twice

- **Where:** `pkg/ai/chat/chat.go:390-460` (`Chat` appends the user turn at line 460), `pkg/ai/chat/chat.go:513-522` (`run` loads the transcript after that append), `pkg/ai/chat/chat.go:737-776` (`buildMessages` replays all history and then appends `message` again).
- **Mechanism:** `Chat` calls `appendTurn({role:"user", content: message})` before starting `run`. `run` then calls `loadTurns()`, which now includes that just-appended turn, and `buildMessages` replays every history user turn plus `message` at the end.
- **Evidence:** Reproduced with a recording provider: a single `Chat("hello-unique")` produced requests with 5 messages, containing `[1] user "hello-unique"` and `[4] user "hello-unique"`.
- **Impact:** Every chat turn duplicates and doubles the weight of the user's instruction, increases prompt token cost on every turn, and can cause the model to treat the duplicated/system-interleaved message as conflicting instructions.
- **Fix:** Capture history before appending the durable user turn (or pass/skip the trailing turn in `buildMessages`); add a regression test asserting exactly one trailing user message.

### 6. High — ADR/settings editors silently lose edits made during an in-flight save; no tab-close/refresh guard

- **Where:** `apps/web-ui/src/app/features/adrs/adr-form/adr-form.component.ts:1076-1135` (`persist`), `apps/web-ui/src/app/features/settings/app-settings.component.ts:1023-1073`, `apps/web-ui/src/app/core/has-unsaved-changes.guard.ts:22-34`.
- **Mechanism:** `persist()` snapshots the payload before awaiting validation/update calls. The form remains editable while saving. After the request succeeds, `takeSnapshot()` snapshots the *current live form* (including text typed during the awaits), marks it clean, and navigates away, silently discarding the newer edits. Settings has the same pattern with `applySaved(updated)` after async catalog loads/`updateConfig`. Separately, no `beforeunload` listener exists in the SPA, so refreshing/closing a dirty tab discards edits without the router guard ever running.
- **Impact:** Silent loss of user-authored ADR and settings edits on slow validation/save requests and on tab refresh/close.
- **Fix:** Disable/inert the form during save, snapshot the submitted payload, and after success compare live form state with the submitted text before marking clean; register a `beforeunload` prompt while dirty.

### 7. High — WinGet workflow downloads and executes an unverified, unpinned binary with a PAT in its environment

- **Where:** `.github/workflows/winget.yml:55-65`.
- **Mechanism:** `curl.exe -JLO https://aka.ms/wingetcreate/latest` fetches whatever the redirect serves (server-controlled filename), then `.\wingetcreate.exe update ... --submit` executes it in the next line, in the same step where `WINGET_CREATE_GITHUB_TOKEN: ${{ secrets.WINGET_TOKEN }}` is exported. No version pin, checksum, or Authenticode check.
- **Impact:** A compromise/proxy substitution at the download endpoint yields the repository PAT right after release, enabling arbitrary PRs to `microsoft/winget-pkgs` and package-manager distribution tampering.
- **Fix:** Pin an exact `wingetcreate` release, verify SHA-256 (and signature) before execution, run from an isolated temp directory, and scope the PAT to the minimum repository.

### 8. High — Create→update (and create→delete) undo chains lose the create origin; revert fails or writes zero-byte files

- **Where:** `pkg/changes/store.go:263-335` (`AppendRecordWithPolicy`), `pkg/changes/store.go:400-419` (`MarkApplied`), `pkg/changes/undo.go:429,455,481` (`writeCurrent` only deletes when `record.Operation == OpCreate`).
- **Mechanism:** A create chain starts with `AcceptedContent == ""`. When a later write folds into the same chain, `AppendRecordWithPolicy` preserves `accepted == ""` but stores the new record with its own operation (`OpUpdate`), and `MarkApplied` replaces `chain.Records` with that record, discarding `OpCreate`. `writeCurrent` only deletes the target when content is empty **and** the operation is `OpCreate`, so reverting the aggregate tries to restore empty content: ADR restore fails parsing empty Markdown; attachment restore writes a zero-byte file. A create followed by delete has no blocks, so `MarkApplied` deletes the chain entirely and the delete-undo record disappears.
- **Impact:** Undo for common create-then-edit AI flows errors or corrupts attachments; create-then-delete loses undo entirely.
- **Fix:** Preserve an explicit create-origin flag/operation on the chain when folding later writes, and use that origin for undo/delete decisions.

### 9. High — Cost cap is silently disabled when model pricing lookup fails or the model is absent from the catalog

- **Where:** `pkg/ai/provider/openrouter/adapter.go:82-96` (`PricePerToken` caches `ok:false`), `pkg/ai/provider/openrouter/adapter.go:128-145` (`lookupPrice` uses `context.Background()`), `pkg/ai/opencode/client.go:231-242`, `pkg/ai/agent/agent.go:115-128` (`UsageCollector`), `pkg/ai/agent/agent.go:691-698` (`addUsage`).
- **Mechanism:** `UsageCollector.Add` only accrues cost when `priced` is true, and `Exceeded` only checks accrued cost. OpenRouter caches a failed/missing catalog lookup as `ok:false` permanently for the process; OpenCode returns false on any catalog error/missing model. A single transient catalog failure or a new model missing from the catalog makes the configured cap permanently non-tripping (or per-call skipped) with no warning.
- **Impact:** Users relying on `ai_cost_cap_usd` for runaway-spend protection can be charged unbounded amounts after one transient failure; the failure is silent.
- **Fix:** Do not cache failed lookups; fail closed (or surface an explicit unpriced warning/deny) when a cap is set and price is unknown; pass the run context to lookup.

### 10. High — Stream retries duplicate partial assistant text in the UI/transcript and discard usage from failed attempts

- **Where:** `pkg/ai/agent/agent.go:585-647` (`streamRound`, `oneStreamAttempt`), `pkg/ai/chat/chat.go:847-856` (`streamObserver.MessageDelta`).
- **Mechanism:** `oneStreamAttempt` forwards each `EventTextDelta` immediately via `obs.MessageDelta`, which appends to the persisted `streamObserver` content/parts. If the stream later fails with a retryable `StreamError` (e.g. read error classified retryable), `streamRound` retries without resetting the observer; the retry's full answer is appended after the failed attempt's partial text. Any usage accumulated before the error is returned but discarded by the retry loop.
- **Impact:** Garbled/duplicated answers in the UI and persisted transcript; model context diverges from what the user sees; failed-attempt tokens are not counted toward usage/cost cap.
- **Fix:** Buffer attempt output until success or add an observer reset per attempt; account usage returned by failed attempts.

### 11. High — Streaming adapters drop parallel tool calls and co-located finish/usage fields

- **Where:** `pkg/ai/provider/openrouter/adapter.go:179-202`, `pkg/ai/provider/opencode/adapter.go:169-192` (`normalizingStream.Next`).
- **Mechanism:** Both adapters inspect only `chunk.Choices[0]` and return after the first non-empty field. `if delta.Content != ""` returns immediately, dropping `ToolCalls`/finish/usage in the same chunk. `if len(delta.ToolCalls) > 0` emits only `delta.ToolCalls[0]`, so additional tool calls in the same chunk (common for parallel tool calls) are discarded. Usage on a chunk with a finish reason/content is also lost.
- **Impact:** Models requesting multiple tools in one turn have calls silently dropped (work not performed, model not told); usage is undercounted so cost caps may be bypassed.
- **Fix:** Queue events per chunk: emit every `delta.ToolCalls` entry, process `Usage` independently of content/finish, and order pending finish after pending events; add adapter tests for parallel calls and combined chunks.

### 12. High — Manual-save rebase reuses old line coordinates on shifted content, corrupting pending-deletion placement

- **Where:** `pkg/changes/changeset.go:206-220` (`reverseBlock`), `pkg/changes/changeset.go:298-326` (`acceptManualSave`), `pkg/changes/blocks.go:252-256`.
- **Mechanism:** `acceptManualSave` calls `reverseBlock(newContent, block)`, but `reverseBlock` computes context from `b.NewStartLine`, which belongs to the old `record.PostContent`, not the manually edited `newContent`. For a pending pure deletion (`NewText == ""`), the reverse insertion is anchored only by context harvested from the wrong line in the new file; `ApplyBlock` then finds that context at the shifted location and inserts the deleted lines in the wrong place. When `AfterText` is empty, `blockPositions` unconditionally returns end-of-file, making placement even less reliable.
- **Impact:** Silent content reordering/corruption in the accepted baseline after a normal manual edit above a pending AI deletion; later revert writes the corrupted order to disk.
- **Fix:** Map old block coordinates to the new content via the manual diff, or locate deleted blocks against the actual old anchor; if placement is ambiguous, accept the whole file as the comment promises; validate the EOF insertion context.

### 13. High — Non-canonical UUIDs pass create validation but produce filenames that brick all later writes/fixes

- **Where:** `pkg/adr/validate.go:76-82` (`uuid.Parse` accepts uppercase, unhyphenated, braced, `urn:uuid:` forms), `pkg/adr/changeset_plan.go:63-73`, `pkg/adr/fs_adr_repository.go:59,293-344` (`CanonicalFilename` embeds raw ID; `adrFileRe` requires lowercase hyphenated).
- **Mechanism:** `uuid.Parse` normalizes/accepts non-canonical forms, and `Validate` only checks parse + version. `Create` and `PlanChangeSet` never canonicalize or reject the raw ID, so a valid v4 UUID supplied uppercase creates `slug_ABCDEF...md`. The next write/fix sees `filenameConvention` and `EnsureWritableCorpus` refuses with `ErrIdentityDamaged`; the fixer also refuses damaged identity.
- **Evidence:** Reproduced: `repo.Create` succeeded with uppercase UUID, creating `decision_ABCDEF12-1234-4123-8123-123456789ABC.md`; `repo.Update` returned `ADR corpus identity is damaged; repair it before writing: ... does not match ADR convention`.
- **Impact:** An API/AI-created ADR becomes uneditable and blocks corpus-wide fix operations until a human renames the file and fixes frontmatter.
- **Fix:** Require the canonical lowercase hyphenated form in `Validate`, `Create`, and `PlanChangeSet` (or canonicalize before filename generation).

### 14. High — Configured `adr_dir` symlink/junction escapes the project root for every ADR/attachment operation

- **Where:** `pkg/config/config.go:561-572,909-923` (`Validate`/`ResolveAdrDir` lexical only), `apps/cli/cmd/adr.go:83-88`, `apps/cli/internal/ops/api_handler.go:1001-1072` (`UpdateConfig`), `pkg/adr/diagnostics.go:97-108`, `pkg/adr/fs_adr_repository.go`.
- **Mechanism:** Config validation and command resolution perform `filepath.Abs`/`Clean` plus a lexical prefix check, never `os.Lstat`/`EvalSymlinks`. A repository can contain `docs/adr` as a symlink/junction to an external directory; all repository, attachment, sidecar, cleanup, and watcher operations then read/write/delete through it. `UpdateConfig` only checks `os.Stat(...).IsDir()`, which follows the link.
- **Impact:** Opening or editing an untrusted project can read, create, modify, and delete ADR/attachment/sidecar files outside the project root; on Windows a junction requires no admin rights.
- **Fix:** Resolve the project root and ADR directory with `EvalSymlinks`, reject symlinked/junctioned components, and ensure the resolved ADR directory remains under the resolved project root in config validation, command resolution, and `UpdateConfig`.

## Additional validated findings (not in top 14)

| # | Severity | Finding | Where / impact |
|---|----------|---------|----------------|
| A1 | Medium | ADR corpus loader follows symlinked `.md` files outside `adr_dir`; `readFileStable` reads the whole target (e.g. `/dev/zero`) with no size cap | `pkg/adr/diagnostics.go:46-66,97-142`; contrast `pkg/rag/search.go:488-494` which rejects symlinks. Outside content can enter the corpus/API/AI context, or OOM the server. |
| A2 | Medium | Uppercase `.MD` files are silently skipped (no entry, no diagnostic), so orphan cleanup deletes their attachments | `pkg/adr/diagnostics.go:121-126`, `pkg/workspace/service.go:325-348`; remaining hole in the e085211 orphan-protection fix. |
| A3 | Medium | `update_adr` whitespace-only `body` bypasses the fresh-read guard and can wipe an ADR body | `pkg/ai/agent/agent.go:368-389` (`TrimSpace == ""` → no read needed), `pkg/ai/tools/write_tools.go:114-117`, `pkg/adr/validate.go:55-62` accepts empty body. |
| A4 | Medium | `list_adrs(aiEnrich=true)` triggers uncounted whole-corpus summary generation; retry logic can issue up to 39 provider calls per failed batch | `pkg/ai/tools/read_tools.go:256-259,344-352`, `apps/cli/internal/ops/api_chat.go:225-240`, `pkg/adrsummary/summary.go:531-567`; summary usage never reaches the run `UsageCollector`. |
| A5 | Medium | Attachment upload/replace never close Huma `FormFile`; Windows leaks multipart temp files and descriptor counts grow; multipart upload and raw `/api/ai/chat` bodies have no size limit | `apps/cli/internal/ops/api_handler.go:623-647,694-727`, `pkg/api/attachment_types.go`, `apps/cli/internal/ops/api_chat.go:453-458`; Huma exempts multipart from default body caps and only wraps with `MaxBytesReader` when `MaxBodyBytes > 0` (none set). |
| A6 | Medium | `OriginCheck` skips GET, while GET endpoints have paid/write side effects (`/api/ai/search`, ADR preview, `/api/config` cleanup) | `pkg/api/security.go:43-65`, `apps/cli/internal/ops/api_handler.go:404-427,953-968`, `api_search.go:40-77`; same-site local pages (e.g. another `127.0.0.1` port) can send authenticated no-cors GETs. |
| A7 | Medium | ADR preview uses raw `cfg.AISummaryModel` instead of the effective provider default, returning 502 for default/minimal configs | `apps/cli/internal/ops/api_handler.go:405-417` vs `config.Validate`/`EffectiveAISummaryModel` (`pkg/config/config.go:341`). |
| A8 | Medium | Template writes lack a shared lock/CAS; `CreateByName` treats any read error as "not found"; `WriteDefaultTemplate` bypasses the symlink confinement | `pkg/adrtemplate/store.go:236-371`, `pkg/adrtemplate/adrtemplate.go:20-36`; concurrent `PUT /api/adr-template` with same ETag loses one edit; pre-existing `templates` junction lets `dfcli init` write outside `adr_dir`. |
| A9 | Medium | CI supply-chain posture: Pages workflow grants `pages: write`/`id-token: write` to the build job running npm; all Actions use mutable major tags; release installs unpinned Chocolatey `innosetup`; publish checkout persists credentials | `.github/workflows/pages.yml:8-57`, `release.yml:81,180-185`, all workflows `uses: ...@vN`. |
| A10 | Medium | Launcher runs `dfcli init` synchronously on the window/message-loop thread for up to 45 s; a second launch probes with a 3 s timeout and can classify the healthy launcher as hung, offering termination (which kills all sessions via the Job Object) | `apps/launcher/main_windows.go:164-176,419-458,784,823-840`. |
| A11 | Medium | `UpdateConfig` does not invalidate cached chat wiring or rebuild the corpus watcher after changing `adr_dir`/templates | `apps/cli/internal/ops/api_chat.go:58-96,247-260`, `api_handler.go:1001-1095`, `ops/web.go:162-188`; chat tools keep writing to the old directory and watcher misses the new one. |
| A12 | Medium | Export job artifacts (`df-adr-site-*.zip`, `df-adr-print-*.html`) live in the OS temp directory and are never cleaned on graceful server shutdown | `apps/cli/internal/ops/api_export.go:629-686`, `export_jobs.go:200-271`, `web.go:122-124,271-289`; rendered corpus content remains in `%TEMP%`/`/tmp`. |
| A13 | Medium | AI summary disclosure/gating gaps in export artifacts: `index.json`, search index, meta description and index cards emit summaries without AI labels; `SummaryOff` does not suppress summaries supplied in `Input.Summaries` there | `pkg/export/site.go:181-203`, `pkg/export/machine.go:68-70`, `pkg/export/templates.go:68,119-162`; violates AI disclosure intent and `off` mode boundary. |
| A14 | Medium | Chat history load can overwrite concurrently sent/streamed turns (unconditional `turns.set`, stale request token) | `apps/web-ui/src/app/features/chat/chat-state.service.ts:409-427,952-963`. |
| A15 | Medium | Attachment resolver is a root singleton and every Markdown component's destroy calls `releaseAll()`, revoking blob URLs still used by other live views; `.md` attachment links are intercepted as ADR navigation instead of download | `apps/web-ui/src/app/core/attachment-resolver.service.ts:65-118`, `shared/markdown/adr-link-click.ts:65-75`, `core/adr-reference.ts:136-143`, `shared/markdown/markdown.component.ts:360-395`. |
| A16 | Low | `cleanDefaultAIPrompts` discards comments/unknown keys/key order from `ai-settings.yml` when a stored default prompt is detected (triggered on `GET /api/config`) | `pkg/config/aisettings.go:381-397`; settings object lacks `raw = data`. |
| A17 | Low | Sidecar updater pause/start race can let an automatic pass start after `Pause` returned during cleanup | `apps/cli/internal/ops/sidecar_updater.go:138-202,244-260`; check/registration not atomic under mutex. |
| A18 | Low | Attachment undo uses read-hash-check then write/remove without a shared lock, so concurrent changes can be overwritten/deleted instead of `ErrConflict` | `pkg/changes/target.go:250-295`, `pkg/adr/attachments.go:242-263`. |
| A19 | Low | Release-smoke workflow interpolates `inputs.tag` and `workflow_run.head_branch` directly into bash before regex validation | `.github/workflows/release-smoke.yml:36-38`; command substitution possible for users allowed to dispatch. |
| A20 | Low | Windows resource cache hash omits `apps/web-ui/public/decision-forge.png`/`make-ico`, so icon changes keep stale launcher resources; `rsrc.json` is written before `go-winres` succeeds, so a transient failure leaves every later build failing at `cpSync` | `tools/build-binaries.mjs:82-101,125-131`. |
| A21 | Low | `openapi-gen.mjs` calls `process.exit` in `fail()`, skipping the `finally` lock cleanup; next builds wait 2 min and fail until lock ages out; `check-gofmt.mjs` ignores gofmt exit status and scans `node_modules`/`tmp` | `tools/openapi-gen.mjs:27-30,87-129`; `tools/check-gofmt.mjs:11-26`. |
| A22 | Low | Missing-source warnings format `*os.PathError` including absolute local paths into the published `export-manifest.json` | `pkg/export/machine.go:105-109`, `pkg/export/site.go:375-378,604-612`. |
| A23 | Low | `ui-state` store performs unlocked read-modify-write, so concurrent `PATCH /api/ui-state` calls can lose updates | `pkg/uistate/store.go:122-175`. |

## Notable positive observations

- Session/auth core uses 256-bit random tokens, single-use bootstrap rotation, HttpOnly/SameSite=Strict cookies, and expiry; ETag comparison and atomic write helpers are consistently used in the ADR repository.
- SSRF guard (`pkg/websearch/fetch.go`) resolves once, pins the validated IP, disables proxies, revalidates redirects, and rejects reserved ranges.
- SPA Markdown renderers use DOMPurify allowlists and a restricted answer pipeline; the discovered XSS is confined to the Go export Mermaid path.
- Baseline Go unit tests pass; the reproductions above were done with standalone probes outside production code.

## Suggested remediation order

1. Fix directory-root symlink confinement (attachments, sidecars, `adr_dir`) and the cleanup paths.
2. Fix exported-site Mermaid sanitization and attachment selection/ownership.
3. Fix AI accounting/stream/undo regressions (duplicate user message, retry output/usage, adapter chunk handling, cost cap, create-origin undo, manual rebase).
4. Fix UUID canonicalization, editor save race/unload guard, and WinGet supply-chain step.
5. Address the remaining Medium/Low items as follow-ups with regression tests.
