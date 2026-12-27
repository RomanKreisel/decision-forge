---
id: 0913570f-9085-4d86-90e2-68b7566a6008
status: superseded
supersededBy: attachments-per-adr-folder_00b7d0f3-6e05-489c-81ed-29d0f63c197a.md
date: 2026-10-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Details the attachment rules referenced by the structure definition: ownership, naming, limits, validation, serving, and cleanup.
labels:
  - Data
  - Technology
  - Process
---

# Attachments Owned by Their ADR

## Context

Decisions often need a diagram, a screenshot, or a supporting document. The first system stored attachment paths in the Markdown body. It never defined ownership, limits, or how files were served. That left three problems open:

- Which ADR owns a file when two ADRs reference it?
- What happens when a file is replaced, renamed, or deleted?
- How are bytes served without turning the local API into an XSS vector?

The answers must keep the repository readable (relative paths in Markdown) and the API safe (no direct untrusted HTML).

## Decision

### Ownership and naming

- Every attachment has exactly **one owning ADR**: the ADR whose UUID appears in the filename.
- The file lives in `attachments/` next to the ADR files: `attachments/<name>_<adr-uuid>.<ext>`.
- `<name>` is a sanitized descriptive name: lowercase ASCII, `[a-z0-9._-]`, no path separators, no leading dot, at most 100 characters. The extension is kept.
- Within one ADR, names must be unique. A collision gets a deterministic suffix `-2`, `-3`, and so on. An existing file is never silently overwritten.
- Another ADR may link to an attachment it does not own. Ownership does not change; the link is a reference, not a transfer.
- Deleting an ADR requires explicit confirmation and deletes its attachments with it. The confirmation states how many files will be removed. Lint reports orphaned files before they add up.

### Limits and validation

| Rule | Value |
|------|-------|
| Maximum size | 10 MiB per file (`attachments.max_file_bytes`); larger uploads are rejected with a specific error |
| Total quota | None in v1; lint reports corpus size and unreferenced files as information |
| Inline rendering | `png`, `jpeg`, `gif`, `webp` only |
| Type detection | Magic bytes, not the filename extension |
| SVG | Stored and downloadable, **never rendered inline** |
| PDF and other types | Stored and downloadable; no inline rendering |
| Upload validation | Size checked before reading the full body where possible, then again after sniffing |
| Serving headers | `X-Content-Type-Options: nosniff`, sniffed `Content-Type`, `Content-Disposition: attachment` for non-inline types, no cookies |

An upload whose bytes do not match an allowed inline type is still stored if it is a valid file of another type. In that case it is served as a download. An upload whose type cannot be determined is rejected.

### API

| Operation | Endpoint |
|-----------|----------|
| Upload | `POST /api/adrs/{adrUuid}/attachments` (multipart) |
| List | `GET /api/adrs/{adrUuid}/attachments` |
| Fetch bytes | `GET /api/adrs/{adrUuid}/attachments/{filename}` |

- Upload returns the stored filename, size, content hash, and the canonical `adr://attachment/...` reference.
- Uploads from the SPA and from AI tools use the same endpoint and the same validation. There is no privileged path.
- The endpoint checks that `{filename}` belongs to `{adrUuid}` before it serves bytes. A name that resolves outside the attachments directory is rejected.

### Rendering and delivery

- Markdown bodies contain relative paths: `attachments/<name>_<uuid>.<ext>`. They work in GitHub, VS Code, and the local preview.
- The SPA never puts an API URL into an `<img src>`. It fetches bytes through the authenticated client, creates an object URL, and gives it to the renderer.
- The renderer's sanitizer allows `blob:` only for URLs produced by the resolver. A `blob:` URL written by hand into Markdown is removed.
- Object URLs are revoked when the document unmounts or the attachment is replaced.
- Pasted or dropped images upload immediately. They show a local object URL while the request is in flight. The Markdown receives the canonical relative path, never a `blob:` URL.

### Implementation status

Upload, list, fetch/serve with safe headers, the nested config limit, Crepe image block/paste/drop, and read-view object-URL resolution are implemented. The ADR-delete cascade, orphan lint, and corpus-size reporting are still outstanding.

**2026-12-05 — superseded.** [Attachments Per ADR Folder](attachments-per-adr-folder_00b7d0f3-6e05-489c-81ed-29d0f63c197a.md) replaces the flat directory and the `<name>_<adr-uuid>.<ext>` filename with one folder per ADR. The ownership, limit, inline-type, and serving rules remain. The naming, canonical reference, lifecycle, lint, and export details change. This ADR is kept for history and is no longer the governing attachment contract.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Per-ADR ownership with UUID in the filename (chosen) | Predictable cleanup; per-ADR listing; the link stays valid when the title changes | A file cannot be owned by two ADRs; the UUID is built into the name |
| Global attachment pool | Simple sharing | No owner; cleanup has to guess; name collisions across the corpus |
| Content-addressed storage (`sha256.ext`) | Deduplication; integrity | Hard-to-read filenames; no ownership; renames change nothing, but diagnostics suffer |
| Data URLs inline in Markdown | Self-contained file | Makes the ADR much larger; breaks Git diffs; size limits and sanitization get harder |
| Direct API URLs in `<img src>` | Simple rendering | Leaks local endpoints; bypasses the auth client; caching and revocation are unclear |
| Inline SVG | Crisp diagrams | Adds script and external-reference risks; a whole class of XSS for little benefit |

## Consequences

### Positive

- Ownership is visible in the filename and can be enforced by the service.
- Deleting an ADR has a predictable effect on its attachments.
- Inline images work in the SPA and on GitHub from the same Markdown.
- Magic-byte checks and `nosniff` block the "HTML disguised as an image" path.
- No inline SVG removes a whole class of attacks.

### Negative

- A file cannot be owned by two ADRs. A shared diagram must be copied or linked from the owner.
- The 100-character name limit can cut off descriptive names.
- Object URLs need lifecycle management in the SPA.
- Lint must scan the attachments directory to find orphans.

### Neutral

- Attachments are not versioned separately; Git handles that.
- The total corpus size is reported, not capped.

## Relations

- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — the attachment convention in context.
- [Canonical adr:// References](canonical-adr-references_c291c775-a909-4239-9e95-55e3950d69ba.md) — the API form of an attachment reference.
- [Markdown Source with Live Preview](markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md) — paste/drop upload and object URLs.
- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) — path confinement.
