---
id: c3e71e3f-5a8d-4f2b-8c1e-7d4a8b6f0e32
status: accepted
supersededBy: ""
date: 2026-06-22
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Reliability
  - Technology
  - Data
---

# ETag-Based Optimistic Locking

## Context

ADR files can change while the service is running. The user may edit in another editor. A Git operation may replace a file. Or an AI proposal may be applied while the SPA still holds an older copy. Last-write-wins then destroys work without warning. A lock server would add a stateful protocol that this single-user, single-machine model does not need.

Optimistic locking is the smallest way to prevent silent loss. The client states which version it read. The server rejects the write if the file has changed.

## Decision

Every ADR write is guarded by a strong ETag. The ETag comes from the stored version of the ADR.

### ETag definition

- Clients treat the ETag as opaque. Each repository implementation defines how it is built. Clients must not parse it or compare it.
- FSRepository (Standalone and Synced local server): the quoted, lowercase hexadecimal SHA-256 hash of the file's canonical bytes. The hash includes the frontmatter delimiters. It needs no stored state and can be recomputed. It therefore survives git checkout, mtime reset, and copy operations.
- DB-backed repositories (for example bbolt): a random UUID created per write. It is stored in a sidecar `adr_versions` bucket keyed by the ADR UUID. This is cheaper than re-hashing stored JSON, easy to create, and never conflicts by mistake when re-serialization produces equal bytes. A monotonic revision counter is a valid variant if version ordering is needed later.
- The ETag is computed from the stored bytes or the stored version record. It is not computed from the JSON projection or the file modification time.
- The same bytes always produce the same ETag on every operating system.
- On the HTTP wire, the format is always a strong, quoted `ETag` header (RFC 7232). It is matched through `If-Match`. Modification time and inode are never exposed as the wire ETag. They do not work across the storage abstraction and are not strong validators.
- If the version store is lost or rebuilt, the next write with a stale `If-Match` fails. The client fetches the ADR again and retries. This is safe by design.

### Protocol

| Operation | Header | Behavior |
|-----------|--------|----------|
| `GET /api/adrs/{id}` | response `ETag` | Returns the current validator. |
| `PUT /api/adrs/{id}` | request `If-Match` | Required. Missing header is `428 Precondition Required`; stale value is `412 Precondition Failed`. |
| `DELETE /api/adrs/{id}` | request `If-Match` | Required; same errors. |
| `POST /api/adrs` | none | Creates a new file. A duplicate UUID is a conflict, not an overwrite. |
| Attachment upload | none | Attachments are additive; the parent ADR's ETag does not change unless its body is edited. |

- A `412` response includes the current ETag and the current representation. The SPA can then show a diff without a second request.
- The response to a successful write carries the new ETag.
- Writes are **whole-resource**: the client sends the complete ADR. Partial field updates are not part of the contract. This keeps one code path for serialization and one definition of the resulting bytes.
- The server runs concurrent writes to the same file one at a time within the process. The ETag check is the cross-process and cross-editor guard.
- The AI proposal/apply flow uses the same rule. `apply` requires the ETag that the proposal was generated from.

### What is not locked

- Reads are never blocked.
- The service picks up a file changed by an external editor on the next read. The next write from a stale client fails with `412`.
- There is no lease, no lock file, and no heartbeat.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| SHA-256 ETag over bytes (chosen) | Exact; stateless; works across editors and processes | Requires reading the file to validate; no semantic merge |
| File modification time | Cheap | Coarse timestamps, clock changes, and filesystem differences make it unreliable |
| Version counter in frontmatter | Human-readable | Changes the file format; breaks when a file is edited outside the tool; merge conflicts on the counter |
| Last-write-wins | No client complexity | Silent data loss; unacceptable for a trust product |
| Lock files with leases | Prevents concurrent editing | Stale locks after a crash; a stateful protocol for a single-user tool |
| Three-way merge | Preserves concurrent edits | Large surface; Git already provides merge for repository-level work |

## Consequences

### Positive

- No write can silently overwrite a newer version.
- The SPA can detect conflicts and show both versions.
- The mechanism works with external editors and Git without cooperation.
- It is stateless; restarting the service loses nothing.

### Negative

- Every change needs a read first to get the ETag. The SPA already reads the ADR before editing, so this is natural.
- A `412` needs a resolution flow shown to the user. A generic error toast is not enough.
- Whole-resource writes send the full body even for a status change.

### Neutral

- ETags are opaque to clients. Clients must not parse or compare them.
- The validator covers bytes. Therefore a whitespace-only external change is still a conflict. That is correct: the service cannot know whether the change matters.

## Relations

- [One OpenAPI Contract with a Generated TypeScript Client](one-openapi-contract-with-a-generated-typescript-client_9881906d-7432-40f8-9bc3-ecbd3bac5a2f.md) — where the semantics are documented.
- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) — the bytes being validated.
- [AI Writes Require a Diff and Explicit Confirmation](ai-writes-require-a-diff-and-explicit-confirmation_13d8f47d-a020-4a7d-9f8b-6d465e03223c.md) — the proposal flow that relies on this guard.
