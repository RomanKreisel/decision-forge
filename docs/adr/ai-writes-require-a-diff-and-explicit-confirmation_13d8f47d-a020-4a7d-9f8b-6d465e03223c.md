---
id: 13d8f47d-a020-4a7d-9f8b-6d465e03223c
status: superseded
supersededBy: immediate-agent-writes-with-an-app-owned-undo-journal_5211ac79-f8fc-40aa-8fdf-f81236d49dd4.md
date: 2026-10-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |
  This record makes the confirmation rule concrete: proposals are separate from writes, and every write is ETag-guarded and confined.
  Superseded 2026-11-21: writes are immediate and recorded by the app in a rebased undo journal. Read/edit modes replace the proposal gate.
labels:
  - Security
  - Data
  - AI
---

# AI Writes Require a Diff and Explicit Confirmation

## Context

An assistant with file access can destroy a corpus faster than any human mistake. The pre-mortem ranked this among the top failure modes. Examples are an agent that "just fixes" links, rewrites a decision it misunderstood, or follows an instruction embedded in an ADR. Model output is untrusted input. The tool layer is the only place where that can be enforced.

At the same time, asking for confirmation on every token would make the assistant useless. The boundary must be at the write, not at the reasoning step.

## Decision

AI **never writes directly**. It produces a proposal; the user reviews a diff and applies it explicitly.

### Proposal flow

1. A write tool call produces a **proposal** rather than a change.
2. The proposal contains: the target (one or more ADR files or one template file; `adr://` for ADRs and the template name for templates), the operation (ADR: create, update, supersede; template: create, update), the base ETag for updates, a unified diff, the complete resulting document, and a content hash. A proposal with more than one ADR file is a **change set**.
3. The streaming run ends with `write.proposed`. The proposal is stored in memory with a TTL (10 minutes) and an ID.
4. The SPA renders the diff and the validation result. The user can apply, discard, or ask for a revision. For a change set, the user may approve or reject individual change blocks before applying.
5. `POST /api/ai/proposals/{id}/apply` performs the write. It requires the base ETag and fails with `412` if the file changed in the meantime. Apply uses the same repository write paths as a manual edit. ETag handling, link rewriting, and embedding-cache invalidation therefore behave the same for AI-originated and human-originated changes. Apply writes content only: it never renames or deletes a file. A title change therefore leaves a filename mismatch that `adr lint --fix` repairs.
6. Applying a create proposal is the only path that creates a file from AI output. Applying a supersede proposal writes the new ADR and updates the old one in one guarded change-set operation, with both ETags checked. Applying a template proposal writes through the template store.
7. A proposal is consumed on apply. Replaying it fails.
8. If the service restarts, proposals are lost. The diff can be regenerated; no durable proposal state is required.

### Revert journal

Every applied proposal is recorded in a **revert journal** in the project state directory (`.decision-forge/chat/`), so an applied AI change can be undone without Git:

- One JSON entry per applied proposal: target, operation, the previous document content, and timestamps. The journal is written atomically in the same order as the apply, so a crash cannot leave an applied change without its undo record.
- Reverting re-applies the previous content only if the file is unchanged since the apply (the same ETag rule as apply). Otherwise the revert is refused, and the user reviews the conflict.
- The journal is pruned to the 50 newest entries, oldest first.
- The conversation-level changes list (per proposal: file, operation, lines added/removed) is served by the `changes` API and shown in the chat UI. A "Clear" button resets it together with the transcript, behind a confirmation dialog.

### Confinement

- The tool layer resolves every target against the corpus and rejects paths outside the configured ADR directory and its `attachments/` subdirectory after cleaning. Symlink escapes are rejected.
- A write target must be an existing ADR or a new filename that passes the structure rules. The model cannot choose an arbitrary path.
- No shell, no process execution, and no environment access is exposed as a tool. The web-research tools (`web_search`, `web_fetch`) are the one network-facing exception. They are read-only and confined to the configured search provider. `web_fetch` enforces an SSRF guard (per-hop private-IP rejection), a size cap, and text extraction. A fetched document can therefore never become a filesystem or shell operation.
- ADR content is passed to the model as data. Instructions embedded in a document are not treated as system or developer instructions.
- The tool names and schemas are an allowlist. Unknown tool calls fail the run.
- Every proposal and application is logged with the run ID, target, and outcome, without secret material.

### User-facing rules

- The diff is always shown, even for a one-line change.
- "Apply" is a user gesture. There is no auto-apply mode in v1.
- In a change set every block is either kept or rejected. Decisions are independent. A kept link to a rejected create is written, and lint reports it afterwards.
- A title change is applied in place. The "N renames pending" notice links to the corpus lint page, where `Fix linting` performs the rename and the reference rewrite.
- The UI distinguishes "proposed", "applied", "discarded", and "conflict".
- A failed validation blocks apply but does not hide the diff.
- The assistant may explain why it proposed a change; the explanation is not a substitute for the diff.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Proposal plus explicit apply (chosen) | Reviewable; ETag-safe; no hidden writes; testable | One extra request; more UI states |
| Direct writes with undo | Fewer steps | Undo is not a review; a wrong write can be committed or observed before undo |
| Auto-apply with a Git commit per run | Recoverable | The user still has to inspect history; silent writes erode trust |
| Sandbox branch per run | Strong isolation | Git workflow complexity; the local service would manage branches |
| Read-only only | Safest | Removes the product's core differentiator; the gate exists to test write value |

## Consequences

### Positive

- No AI-originated change reaches disk without a human seeing it.
- The ETag check prevents applying a diff against a changed file.
- Path confinement is enforced in one layer and can be tested directly.
- Proposal records make AI behavior auditable without storing prompts forever.

### Negative

- The chat UX has a review step; this is deliberate friction.
- The proposal and apply endpoints add API surface and state.
- A long diff is harder to review than a small one; the UI must not hide it.

### Neutral

- Proposals are ephemeral. Losing them on restart is acceptable because they are derived from a conversation the user can repeat.
- The confirmation is not a cryptographic signature; it is a user decision.

## Relations

- [Own Agent Loop with an OpenAI-Compatible Client](own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md) — the loop that emits proposals.
- [ETag-Based Optimistic Locking](etag-based-optimistic-locking_c3e71e3f-5a8d-4f2b-8c1e-7d4a8b6f0e32.md) — the apply guard.
- [SSE for AI Streaming](sse-for-ai-streaming_ce31ca8f-d881-439c-8c27-8a7565469af4.md) — the terminal `write.proposed` event.
- [AI as a Gated Capability](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) — the gate that decides whether writes ship.
- [Attachments Owned by Their ADR](attachments-owned-by-their-adr_0913570f-9085-4d86-90e2-68b7566a6008.md) — the attachment proposal path.
