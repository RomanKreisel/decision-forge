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

DecisionForge stores ADRs as plain Markdown files. IDEs, agents, `git`, and scripts can then edit them directly. External writes are therefore a normal operating mode, not an edge case. Any app write can race a write that the app did not start. A write that changes a filename touches several files at once.

The previous write path compared the caller's ETag once, then wrote. A title change wrote a new file, removed the old one, and rewrote references without a post-check or rollback. The code skipped parse failures without a report. App writes converted frontmatter to a standard form and dropped unknown keys, comments, BOM, and line endings. There was also no maintenance surface for caches, orphaned attachments, or half-finished operations.

## Decision

- **Compare-and-swap on content is the guarantee.** Every mutating request requires `If-Match` and returns 428 when it is absent. Immediately before the replace, the write reads and hashes the file again. On a mismatch it returns 412 and writes nothing. There are no lock files, no OS locks, and no multi-instance detection.
- **A title change writes content in place; renames belong to the fixer.** `Update` never writes, verifies, and removes a second file. A title change replaces the bytes of the existing file. `dfcli adr lint --fix` then updates the stale filename and every stale reference together. The same fix is also available at `POST /api/adr/lint/fix`. The fixer renames by UUID. A rename that races another write therefore fails its compare-and-swap instead of overwriting. After a crash, at most a content-only write remains, plus a pending rename that lint reports and the fixer repairs.
- **A partial fixer run is reported, not hidden.** The fixer keeps the steps that undo a failed rename. It writes the new file, verifies it, and deletes it again if the old file cannot be removed. If a failure occurs after the old file is gone, it returns a partial-rename error that names the applied filename. The next `adr lint --fix` repairs the remaining links.
- **The undo journal is app-owned and temporary, not an operation journal.** Competing writes are rare on a single-user localhost app. The app records its own writes per file so the user can review and revert them. The record is bounded, git-ignored, and cleaned up automatically. It is never used for crash recovery after a concurrent writer. The CAS check remains the correctness boundary.
- **Unusable entries are reported, not hidden.** `LoadWithDiagnostics` reports unusable entries to the list API and to `adr lint`. It returns these entries: unparseable files, unexpected subdirectories, id-less Markdown files, and unstable reads.
- **Writes preserve what the app does not model.** The code rewrites only the modeled frontmatter fields in a `yaml.Node` tree. Comments, key order, unknown keys, anchors, scalar styles, BOM, and line endings therefore survive. Formatting may normalize once. The second write is byte-identical. A write that cannot preserve them is refused with `ErrLossyWrite`.
- **One maintenance surface.** `dfcli cleanup` and the "Local data" settings section share two scopes: `cache` and `orphans`. With no scope flag, the command prints the inventory and deletes nothing. `--all` requires confirmation.
- **No recovery snapshots for external writers.** A local history store was dropped (plan decision D12/F13). A snapshot taken after the final hash check cannot capture the residual window. Detectable overwrites return 412 and change nothing. `git` covers committed content. The residual window and a non-committed delete therefore have no in-app undo. "Overwrite with my version" requires a typed confirmation that names the discarded version. This is separate from the AI write chain. That chain records only the app's own immediate writes, is bounded and git-ignored, and is not a general crash recovery journal.
- **Errors have one taxonomy.** 412 means content changed. 428 means `If-Match` is missing. 409 means ambiguous or duplicate identity or an unconfirmed destructive cleanup. 503 with `Retry-After` means a locked target. 400 means validation failed.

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

- A detectable external change never loses data. The write is refused, and the external bytes stay on disk.
- A failed rename is either fully undone or reported with the exact repair command. Nothing is lost silently.
- External frontmatter survives an app save.
- Derived state has one explicit cleanup surface. Running it again has the same result.

### Negative

- The final gap between the hash check and the rename remains. It is documented and tested as accepted loss, not as a guarantee.
- A title-changing write is slower because it saves the previous corpus state before the write.
- Polling reports external changes, not an OS watcher. The debounce interval bounds the latency.

### Neutral

- A crash during a fix can leave a duplicate UUID or stale links. Lint reports both, and `adr lint --fix` repairs them.
- `adr lint` gains `--strict` and `--json`. Unknown frontmatter keys are warnings. Conflict markers and duplicates are errors.

## Relations

- [Single-project local-first workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md)
- [ETag-Based Optimistic Locking](etag-based-optimistic-locking_c3e71e3f-5a8d-4f2b-8c1e-7d4a8b6f0e32.md)
- [ADR API representation format](adr-api-representation-format_95a502f2-d1af-4fd0-893e-5b02a561b193.md)
