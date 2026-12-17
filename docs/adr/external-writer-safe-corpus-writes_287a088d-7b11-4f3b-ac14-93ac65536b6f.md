---
id: 287a088d-7b11-4f3b-ac14-93ac65536b6f
status: accepted
supersededBy: ""
date: 2026-11-18
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Data
  - Reliability
  - Technology
---

# External-writer-safe corpus writes

## Context

DecisionForge stores ADRs as plain Markdown files so IDEs, agents, `git`, and
scripts can edit them directly. External writes are therefore a normal
operating mode, not an edge case: any app write can race a write the app did not
initiate, and a filename-changing write touches several files at once.

The previous write path compared the caller's ETag once, then wrote, and a title
change wrote a new file, removed the old one, and rewrote references without a
post-check or rollback. Parse failures were skipped silently, app writes
canonicalized frontmatter and dropped unknown keys, comments, BOM, and line
endings, and there was no maintenance surface for caches, orphaned attachments,
or half-finished operations.

## Decision

- **Compare-and-swap on content is the guarantee.** Every mutating request
  requires `If-Match` (428 when absent); the write re-reads and re-hashes the
  file immediately before the replace and returns 412 without writing on a
  mismatch. No lock files, no OS locks, no multi-instance detection.
- **A title change writes content in place; renames belong to the fixer.** `Update` never writes, verifies, and removes a second file. A title change replaces the existing file's bytes, and the stale filename plus every stale reference are reconciled together by `dfcli adr lint --fix` (also `POST /api/adr/lint/fix`). The fixer renames by UUID, so a rename that races another write fails its compare-and-swap instead of overwriting. A crash therefore leaves at most a content-only write plus a pending rename that lint reports and the fixer repairs.
- **A partial fixer run is reported, not hidden.** The fixer keeps the compensating sequence for one rename: it writes the new file, verifies it, and deletes it again if the old file cannot be removed. A failure after the old file is gone returns a partial-rename error naming the applied filename; the remaining links are repaired by the next `adr lint --fix`.
- **The undo journal is app-owned and temporary, not an operation journal.**
  Competing writes are rare on a single-user localhost app. The app records its
  own writes per file so the user can review and revert them, but the record is
  bounded, git-ignored, pruned, and never treated as crash recovery for a
  concurrent writer. The CAS check remains the correctness boundary.
- **Unusable entries are reported, not hidden.** `LoadWithDiagnostics` returns
  unparseable files, unexpected subdirectories, id-less Markdown files, and
  unstable reads to the list API and to `adr lint`.
- **Writes preserve what the app does not model.** Only the modeled frontmatter
  fields are rewritten in a `yaml.Node` tree, so comments, key order, unknown
  keys, anchors, scalar styles, BOM, and line endings survive. Formatting may
  normalize once; the second write is byte-identical. A write that cannot
  preserve them is refused with `ErrLossyWrite`.
- **One maintenance surface.** `dfcli cleanup` and the settings "Local data"
  section share scopes `cache` and `orphans`; no scope flag prints the inventory
  and deletes nothing, and `--all` requires confirmation.
- **No recovery snapshots for external writers.** A local history store was
  dropped (plan decision D12/F13): a snapshot taken after the final hash check
  cannot capture the residual window, detectable overwrites return 412 and
  change nothing, and `git` covers committed content. The residual window and a
  non-committed delete therefore have no in-app undo; "Overwrite with my
  version" requires a typed confirmation that names the discarded version.
  This is separate from the AI write chain: that chain records only the app's
  own immediate writes, is bounded and git-ignored, and is not a general crash
  recovery journal.
- **Errors have one taxonomy.** 412 content changed, 428 missing `If-Match`,
  409 ambiguous/duplicate identity or unconfirmed destructive cleanup, 503 with
  `Retry-After` for a locked target, 400 validation.

## Alternatives

| Alternative | Pros | Cons |
|---|---|---|
| Lock files or OS locks | Could serialize cooperating writers | External writers ignore them; adds a second source of truth |
| Freeze filenames | Makes renames disappear | Fights the naming convention and external renames |
| Local snapshot history | Undo for overwrites and deletes | Cannot close the CAS window; new package, config, routes, UI, tests |
| Operation journal with pre-images | Automatic all-or-nothing rename after a crash | State machine, pre-image lifecycle, abandonment heuristics, cleanup/API/UI surface; the reachable failures lose no content |
| Canonical re-serialization | Simple, stable output | Destroys external comments, unknown keys, and byte-level details |

## Consequences

### Positive

- A detectable external change never loses data: the write is refused and the
  external bytes stay on disk.
- A failed rename is either fully compensated or reported with the exact repair
  command; nothing is lost silently.
- External frontmatter survives an app save.
- Derived state has one explicit, idempotent cleanup surface.

### Negative

- The final gap between the hash check and the rename remains; it is documented
  and tested as accepted loss, not as a guarantee.
- A title-changing write is slower because it pre-images the corpus.
- Polling, not an OS watcher, reports external changes; latency is bounded by
  the debounce interval.

### Neutral

- A crash mid-fix can leave a duplicate UUID or stale links; both are
  reported by lint and repaired with `adr lint --fix`.
- `adr lint` gains `--strict` and `--json`; unknown frontmatter keys are
  warnings, conflict markers and duplicates are errors.

## Relations

- [Single-project local-first workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md)
- [ETag-Based Optimistic Locking](etag-based-optimistic-locking_c3e71e3f-5a8d-4f2b-8c1e-7d4a8b6f0e32.md)
- [ADR API representation format](adr-api-representation-format_95a502f2-d1af-4fd0-893e-5b02a561b193.md)