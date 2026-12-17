# DecisionForge — Plan-Compliance Review: ADR CRUD API

- **Date:** 2026-07-30
- **Reviewer:** opencode (model: `kimi-k3`)
- **Scope:** All uncommitted changes (13 modified files, 6 new files) reviewed against the plan `plans/20260730-adr-crud-api.md` ("ADR CRUD API for the CLI-Spawned Local Web Server").
- **Method:** Read-only review of every changed/new file, full `git diff`, plan task-by-task cross-check, plus `go build ./...`, `go vet ./...`, `go test ./...`, and a temporary empirical round-trip test (created, executed, deleted) to verify ETag behavior end-to-end through the real `APIHandler` + `FSAdrRepository`.

## Original Query

> perform a review in @reviews\ and check wether the changes in the codebase (uncommitted) are according to the plan @plans/20260730-adr-crud-api.md

## Verdict

**The changes implement the plan broadly and faithfully — all 10 planned tasks are addressed, endpoints/paths/types/error-mapping match the plan's decisions, and build/vet/tests are green. However, there is one HIGH-severity functional defect: the ETag emitted by `Get` cannot be round-tripped into `Update`/`Delete` through the real handler, so HTTP Update/Delete always fail with 412. One planned test task (ops-level `RunWeb` routing smoke test) is missing, and a few low-severity deviations from plan wording exist (non-atomic writes, hand-rolled `errors.As` test helper, misleading `Unwrap`).**

---

## 1. Plan-Compliance Checklist (Task by Task)

| # | Plan task | Status | Evidence |
|---|-----------|--------|----------|
| 1 | Add `ConflictError` + extend `AdrRepository` (`Update`, `Delete`) | ✅ Done | `pkg/adr/repository.go:10-36` — exact signatures `Update(uuid string, adr *ADR, ifMatch ETag) (*ADR, ETag, error)` / `Delete(uuid string, ifMatch ETag) error`; `FSAdrOps` still conformed (`fs_adr_repository.go:18`). |
| 2 | Implement `FSAdrRepository.Update`/`Delete` | ✅ Done (with deviations, see I2/I3) | `fs_adr_repository.go:319-391` — SHA-256 recompute + `ifMatch` compare, id-immutability guard (`ErrIDImmutable`), kebab filename rewrite on title change, same-org reference rewrite. |
| 3 | Cross-ADR reference auto-correction + unit tests | ✅ Done | `pkg/adr/rewrite_references.go` + `rewrite_references_test.go` — covers no refs / one ref / multiple refs / refs across files / old filename absent / skip-self (all 5 planned cases). Skips the updated ADR by UUID. |
| 4 | JSON struct tags / dedicated API struct | ✅ Done via the plan's *recommended* alternative | `pkg/adr/adr.go` was **not** touched (no `json` tags added); instead the plan-recommended dedicated projection struct `ADRBody` was created in `pkg/api/adr_types.go`. Legitimate per the plan's "recommended" wording, but the task's first sentence (adding `json` tags to `adr.go`) was deliberately skipped. |
| 5 | API request/response types | ✅ Done | `pkg/api/adr_types.go` — full `ADRBody` (frontmatter fields + `body`), compact `ADRListItem` (id/title/status/date), `CapabilitiesBody{multiOrg, approvals, writeEnabled, aiEnabled}`, `If-Match` header inputs on Update/Delete, `ETag` header outputs on Get/Update via huma `header:"..."` tags. |
| 6 | Extend `Handler` interface + register dated endpoints in `latest.go` | ✅ Done | `pkg/api/api.go:15-25` (6 new methods), `pkg/api/latest.go:27-67` — `/api/20260730/orgs/{orgUuid}/adrs`, `.../adrs/{adrUuid}`, `.../capabilities`; legacy registrations untouched; only the new date added to `latest.go` per the versioning ADR. |
| 7 | Error mapping helper (conflict→412, not-found/org-mismatch→404) | ✅ Done | `pkg/api/errors.go` — `MapRepositoryError` (`errors.As` on `*adr.ConflictError` → 412, else 404) and `ErrOrgMismatch` (404). See I4 for the catch-all-404 concern. |
| 8 | Real `api.Handler` implementation | ✅ Done | `apps/cli/internal/ops/api_handler.go` — built from config + `FSAdrRepository`, default-org validation → 404, health methods inlined (matching `climock` responses), capabilities from `organization-config.yml` `ai.enabled` (absent ⇒ `false`). |
| 9 | Rewire `ops.RunWeb` | ✅ Done | `apps/cli/internal/ops/web.go` — loads config via new `config.LoadFromOrgDir`, builds `NewAPIHandler`, `climock` removed; localhost-only binding (`127.0.0.1`), browser/docs/Web-UI/settings mounts unchanged; no auth (per plan). |
| 10 | Tests | ⚠️ Mostly done — **one planned test missing** | `pkg/adr`: Update/Delete conflict+success, title-change rename, id-immutability, ETag recomputation ✅. Reference-rewrite cases ✅. `pkg/api`: round-trip per endpoint, 412 stale `If-Match`, 404 unknown ADR, 404 non-default org, ETag header on Get, capabilities shape ✅. **Missing:** "`apps/cli/internal/ops`: `RunWeb` smoke/registration test ensuring ADR endpoints are routable through the mux" — `bugs_test.go` only adapts the test env to the new `RunWeb` signature; no test hits any `/api/20260730/...` route. Also: the `ConflictError` `errors.As` round-trip test uses a hand-rolled `AsConflictError` type assertion (`fs_adr_repository_test.go:526-537`) instead of stdlib `errors.As` as the plan specified. |

**Plan-level decisions** (wire format, paths, ETag semantics, capabilities values, Standalone-only scope, no auth, org-scoped 404, `errors.As`-able conflict, SPOT Go types): all reflected in the code.

---

## 2. Issues Found (by Severity)

### I1 — HIGH: ETag round-trip is broken — HTTP `Update`/`Delete` always return 412

**Locations:** `apps/cli/internal/ops/api_handler.go:108,170,177,187` vs. `pkg/adr/fs_adr_repository.go:135-138,328,387`

`GetAdr` correctly emits a **quoted** strong ETag per the plan/RFC 7232:

```go
ETag: fmt.Sprintf(`"%s"`, string(etag)),   // emits ETag: "58dbe8a2..."
```

But `UpdateAdr`/`DeleteAdr` pass the raw `If-Match` header value — which a conformant client sends back **with quotes** — straight into the repository:

```go
updated, newETag, err := h.repo.Update(input.AdrUUID, a, adr.ETag(input.IfMatch))
```

`FSAdrRepository.Update` compares it against `currentETag(data)`, the **unquoted** hex SHA-256:

```go
if currentETag(data) != ifMatch {   // `"58dbe8..."` != `58dbe8...`  → always true
    return nil, "", &ConflictError{UUID: uuid}
}
```

So every real HTTP Update/Delete with the ETag obtained from `Get` fails with 412. Empirically verified with a temporary integration test (real `APIHandler` + `FSAdrRepository`; since removed):

```
GetAdr emitted ETag header value: "\"58dbe8a2...\""
UpdateAdr with round-tripped ETag failed: conflict: ADR 1111... has been modified
```

The existing tests cannot catch this: repository tests only pass unquoted hashes, and the `pkg/api` tests use a mock handler whose comparison expects quoted values — the two layers are never tested together (the missing ops-level smoke test would likely have caught this).

**Fix:** Normalize at the handler boundary — `strings.Trim(input.IfMatch, "\"")` before constructing `adr.ETag` (or compare quoted-to-quoted inside the repository). Add an integration test that round-trips `Get → Update/Delete` through the real handler. Note RFC 7232 also allows a list of entity-tags and `*` in `If-Match`; at minimum, single-value quoted form must work.

### I2 — MEDIUM: Repository errors other than conflict are all mapped to 404 — including I/O failures and id-immutability

**Locations:** `pkg/api/errors.go:12-21`, `fs_adr_repository.go:15`

`MapRepositoryError` maps any non-`ConflictError` to `huma.Error404NotFound`. Consequences:
- `ErrIDImmutable` ("ADR id is immutable") surfaces as **404** — semantically a client request error (400/409/422), not a missing resource.
- Genuine internal failures (`read org dir: ...`, disk I/O errors from `findByUUID`/`Update`/`Delete`) surface as **404** instead of 500, misleading API consumers and hiding operational problems.

The plan's error-mapping decision lists conflict→412, not-found→404, org-mismatch→404, so a dedicated not-found sentinel (checked with `errors.As`/`errors.Is`) plus a 500 fallback would satisfy the plan more precisely.

### I3 — LOW: Writes are not atomic, despite the plan's "atomically write file when matched"

**Location:** `fs_adr_repository.go:345-352,372-374`

The plan decision for `FSRepository.Update` says "atomically write file when matched". The implementation uses plain `os.WriteFile` (truncate-in-place) for the in-place path, and write-new + remove-old for the rename path. A crash mid-write can leave a truncated/missing ADR file; a failure inside `rewriteReferences` (after both file ops completed) leaves the rename committed while the API call returns an error. For a single-user localhost server the risk is low, but temp-file + `os.Rename` is the standard cheap fix.

### I4 — LOW: `ConflictError.Unwrap()` returns `errors.ErrUnsupported` — pollutes `errors.Is` semantics

**Location:** `pkg/adr/repository.go:18-20`

```go
func (e *ConflictError) Unwrap() error { return errors.ErrUnsupported }
```

Verified: `errors.Is(&ConflictError{...}, errors.ErrUnsupported) == true`. Nothing in the codebase wraps or expects `ErrUnsupported` here; this is semantically wrong (a precondition conflict is not "unsupported") and can produce misleading matches for any future `errors.Is(err, errors.ErrUnsupported)` check. Prefer a dedicated sentinel (e.g. `ErrConflict`) or no `Unwrap` at all — `errors.As` works without it (verified empirically, including through `%w` wrapping).

### I5 — LOW: Reference rewrite only covers inline parenthesized markdown links

**Location:** `pkg/adr/rewrite_references.go:21-22,52-57`

Only the exact substring `(<oldFilename>)` is replaced. Reference-style link definitions (`[label]: old-file_….md`), angle-bracket autolinks, and bare filename mentions are not rewritten, so such links dangle after a title change. The plan says "replace markdown-link references to the old filename" — inline links are the dominant form produced by the tool itself, so this is an acceptable subset, but it should be a conscious, documented limitation.

### I6 — LOW: Minor code-quality notes

- `APIHandler.orgDir` field (`api_handler.go:16,25`) is stored but never read — only `repo` is used.
- `web.go:42-45` swallows `LoadOrgConfig` errors and substitutes an empty config — a *malformed* `organization-config.yml` silently degrades to `aiEnabled=false`; the plan's "absent ⇒ false" covers a missing file/key, not a parse error.
- `pkg/cli-mock/mock.go:32-53`: the mock now returns `ErrOrgMismatch` ("organization not found") for **all** ADR operations regardless of input; the package is production-dead (only referenced by its own test) but kept compiling. Consider deleting `pkg/cli-mock` or giving the stubs truthful semantics.
- `adr_api_test.go` asserts capabilities via the mock's hardcoded `AIEnabled: true`; the real wiring from `organization-config.yml` `ai.enabled` → capabilities (`api_handler.go:200-203`) has no test coverage.

---

## 3. Positive Observations

- **Exact plan adherence on the API surface:** paths, date stamp `20260730`, method set, compact list item shape, capabilities field names/values, org-mismatch→404, no auth, localhost binding — all as specified.
- **The plan-recommended projection struct was chosen** (`ADRBody` in `pkg/api`) over leaking the on-disk `ADR` schema onto the wire — keeps the wire shape stable, as the plan advised.
- **`latest.go`/`legacy.go` discipline respected:** only the new version date registered in `latest.go`; legacy untouched; `climock` and the API test handler updated to satisfy the widened `Handler` interface so everything still compiles.
- **Reference-rewrite tests cover all five planned cases**, plus a skip-self case beyond the plan.
- **Rollback attempt on rename failure** (`fs_adr_repository.go:349-352`): the new file is removed if deleting the old one fails.
- **`config.LoadFromOrgDir`** cleanly bridges from the resolved org dir to the project config needed for the default-org UUID — a sensible addition not explicitly itemized in the plan.
- **Doc comments on all new exported symbols** — notably better than the pre-existing baseline flagged in the 2026-06-22 full review (M1).

## 4. Verification Results

- `go build ./...` — ✅ clean
- `go vet ./...` — ✅ clean
- `go test ./...` — ✅ all packages pass **except** `pkg/adrtemplate`, which fails with `fork/exec … adrtemplate.test.exe: blocked by application control policy` — a local Windows AppLocker/WDAC environment issue, unrelated to these changes (the package is untouched by this change set).
- Empirical round-trip test (temporary, since removed): confirmed **I1** (quoted ETag rejected → 412) and the `errors.Is` pollution in **I4**; confirmed stdlib `errors.As` works on `*ConflictError` including through wrapping.

## 5. Recommended Actions Before Committing

1. **Fix I1** (strip/normalize quotes on `If-Match` in the handler, or compare quoted values in the repository) and add the missing `RunWeb`/mux routing smoke test from plan task 10 — a `Get → Update → Delete` round-trip through the real handler would have caught I1.
2. **Fix I4** — remove or replace the `Unwrap() → errors.ErrUnsupported`.
3. **Fix I2** — distinguish not-found (404) from client-misuse (400/409) and internal errors (500) in `MapRepositoryError`.
4. Replace the hand-rolled `AsConflictError` test helper with stdlib `errors.As` (as the plan specified).
5. Consider temp-file + rename writes (I3) and either delete `pkg/cli-mock` or fix its stub semantics (I6).
