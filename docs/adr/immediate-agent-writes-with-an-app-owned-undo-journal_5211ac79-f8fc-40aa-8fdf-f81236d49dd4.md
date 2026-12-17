---
id: 5211ac79-f8fc-40aa-8fdf-f81236d49dd4
status: accepted
supersededBy: ""
date: 2026-11-21
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Replaces the pre-write confirmation gate with immediate, app-recorded writes.
labels:
  - Reliability
  - AI
  - Technology
---

# Immediate Agent Writes with an App-Owned Undo Journal

## Context

The confirmation gate made every AI write a proposal the user had to review and
apply. It was safe, but it kept the old mental model alive: the assistant cannot
act, it can only suggest. The product needs an assistant that actually does the
work — create an ADR, update a status, fix a set of references — and lets the
user inspect and undo the result.

The failure mode to control is no longer "an unreviewed write exists"; it is "a
wrong write cannot be found or reversed". A bounded, app-owned undo journal plus
git as the durable history addresses that directly.

## Decision

AI writes ADRs and templates **immediately**. The application, not the model,
records the outstanding changes and offers block-level undo.

### Write path

1. `create_adr`, `update_adr`, `supersede_adr`, `delete_adr`, and
   `change_template` write through the same guarded repository paths a manual
   edit uses: content-only, path-confined, validated before the write, and ETag
   compare-and-swap. Each call targets exactly one ADR or template; per-file undo
   is the atomic review unit.
   `supersede_adr` is the one exception that writes two content changes: the new
   ADR and the old ADR's status. `delete_adr` is the only delete path; it records
   the complete pre-image for undo and shows as a deletion diff in the changes
   surface. Renames, arbitrary paths, and configuration writes remain forbidden;
   reference repair stays with the corpus fixer.
2. One call may change any number of files. The call is a **change group**; each
   file is one **change set**, the atomic review unit. Further writes to the
   same file fold into that set, so the user sees one changeset per file no
   matter how many iterations touched it. There is no file-count or per-run
   write cap.
3. A write no longer ends the run. The model may read what it changed, continue
   with another change, or ask the app to open the result.

### App-owned change set

- Per file, the store keeps the **accepted baseline** (origin plus every kept
  block and manual edit) and the current content. The pending blocks are always
  `diff(accepted, current)`; there are no per-write undo records in the review
  surface.
- Before the write, the app records the write-ahead post content. After the
  write it marks the set applied. A crash between the two is reconciled on load:
  a write that did not land is dropped; a landed write is promoted.
- Change sets live under `.decision-forge/chat/changes/`, are git-ignored, and
  are bounded by count, size, and age. Undecided sets are **never** pruned. At
  the cap the oldest pending sets are kept automatically by default and the
  user is told; with that setting off, a new write is refused instead.
- The agent has no tool to keep, clear, or alter a change set.

### Block-level undo

- Keeping a block applies its new text to the accepted baseline and removes it
  from the pending diff. No file write is needed.
- Reverting a block writes its old text back with the current ETag as the CAS
  guard, then recomputes the diff. The block disappears with it, so it cannot be
  reverted twice.
- A change set disappears when its last block is decided. There is no
  "kept"/"reverted" history row in the review surface.
- Because there is one set per file, an older overlapping record cannot block a
  newer one; all iterations are already in the same diff.
- The whole-file action is **revert all undecided changes**: it writes the
  accepted baseline and removes the set. Kept blocks and manual edits stay.
- Undo writes the journaled bytes through a raw ETag-guarded restore, not the
  forward create/update path. It therefore does not re-enter the forward
  validators and does not re-resolve references or enforce corpus-wide title
  uniqueness: a delete restore recreates the recorded filename even when another
  ADR has since taken the title, and an update restore writes the exact
  pre-image even when its `supersededBy` target is still deleted. A single-record
  revert that would leave a duplicate UUID or title is exposed as blocked with a
  reason, while a dangling `supersededBy` is allowed with a warning. Batch revert
  plans all writes, validates the final corpus before writing, and continues past
  independent failures.
- Clearing the conversation keeps every pending change and discards the undo
  store. The confirmation says that the pending changes are kept. A browser
  reload or a service restart is not a clear: the store is server-side.

### App writes and manual saves

- The app is the only writer of the set. A manual save, a lint auto-fix, a
  reference repair, or a template reset must not silently kill undo: the saved
  delta is folded into the accepted baseline. Every pending block the save
  overlaps is accepted whole; untouched blocks stay pending. A pure append at
  EOF does not touch a block.
- A legacy multi-record chain is folded on read into this shape: current is the
  replay of every applied record, accepted is the replay with pending blocks
  skipped, and pending blocks are their diff. An ambiguous replay marks the set
  stale instead of guessing.

### Read and edit modes

A run carries `read` or `edit`. The server appends an explicit `Session mode: READ` or `Session mode: EDIT` system rule directly before the user turn, so the model never has to infer the mode from the presence of a tool. Read mode registers no write tools. Edit mode
adds `create_adr`, `update_adr`, `supersede_adr`, `delete_adr`, and
`change_template`. The mode is visible in the composer and persisted in project
UI state.

### Dirty target

If a change set targets the ADR open with unsaved changes, the tool asks the
user to save first. Save makes the tool return a retryable "re-read and retry"
error; decline returns a structured error naming the unsaved ADR. Either way the
whole group is refused, so no group is written partially. The whole editor shell
is inert while the write executes, and the lock is released on stream end,
error, disconnect, or timeout.

## Consequences

### Positive

- The assistant can finish a task instead of stopping at a suggestion.
- The user reviews applied content, not a promise, and can undo at block or
  file level; a group action applies the same whole-file decision to its files.
- Git remains the durable history; the undo store is a short-lived safety net.

### Negative

- A prompt-injected document can cause a write before the user looks. The guard
  is post-write review plus git, not pre-write approval.
- The undo store is a second copy of the corpus while pending changes exist. It
  must stay git-ignored, bounded, and cleanup-able.
- Replay correctness is load-bearing. A single guessed merge would corrupt a
  corpus faster than the old gate could; the implementation must refuse on
  ambiguity, never approximate.

### Neutral

- The undo store is temporary; git remains the durable history.
- One tool call is one ADR, so a corpus-wide repair is a sequence of calls rather
  than one batch.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Immediate writes with app-owned undo (chosen) | Assistant acts; reversible; git remains history | Post-write trust; replay complexity |
| Proposal plus explicit apply | Pre-write review | Assistant cannot complete work; two verbs forever |
| Auto-apply with a commit per run | Recoverable | Commits are not review; noisy history |
| No undo, git only | Simple | A wrong write is invisible until commit; poor UX |
