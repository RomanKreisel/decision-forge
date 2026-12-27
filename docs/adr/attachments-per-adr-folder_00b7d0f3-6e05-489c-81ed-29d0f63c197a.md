---
id: 00b7d0f3-6e05-489c-81ed-29d0f63c197a
status: accepted
supersededBy: ""
date: 2026-12-05
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Replaces the flat, UUID-in-filename attachment model. Covers storage, ownership, canonical references, lifecycle, lint, export, AI access, and path safety.
labels:
  - Data
  - Technology
  - UX
---

# Attachments Per ADR Folder

## Context

The first attachment model stored every file in one flat `attachments/`
directory and put the owning ADR's UUID in the filename:
`attachments/<name>_<adr-uuid>.<ext>`. That made ownership visible, but it had
three costs:

- Listing one ADR's attachments required scanning the whole directory and
  reading every file to get size, type, and hash.
- Deleting an ADR left its files behind. Cleanup had to parse the filename
  suffix to guess the owner.
- Filenames were long and could not be reused across ADRs, even though authors
  cared only about the descriptive name.

The canonical-reference ADR already defines one machine form and one on-disk
form for every reference. Attachments should follow the same rule instead of
being the exception.

## Decision

### Storage and ownership

- Attachments live in one folder per ADR:
  `<adr_dir>/attachments/<adr-uuid>/<name>.<ext>`.
- The folder is the owner. The UUID is the immutable ADR UUID, lowercased.
- The filename is a sanitized descriptive name plus the original extension. It
  contains neither the ADR UUID nor a content hash. Names are lowercase ASCII
  `[a-z0-9._-]`, at most 100 characters, with no path separators and no
  leading dot. A missing extension is allowed.
- Names are unique within one ADR. A collision gets a deterministic `-2`,
  `-3`, … suffix; an existing file is never silently overwritten.
- An attachment has exactly one owner. Cross-ADR references are invalid.
  Another ADR that needs the file copies it into its own folder.

### References

- On disk and in Markdown:
  `attachments/<adr-uuid>/<name>.<ext>`.
- Canonical API form:
  `adr://attachment/<adr-uuid>/<name>.<ext>`.
- The canonical form is exactly the `adr://attachment/` prefix plus the
  on-disk relative path. There is no bare `adr://attachment/<name>` form.
- The API returns the canonical form in bodies. The repository stores the
  relative form on write. The same split already applies to ADR references.
- Plain Markdown files, the SPA, and the static export all resolve the relative
  path. Images render inline. Every other type is served as a download.

### Lifecycle

- `POST /api/adrs/{adrUuid}/attachments` uploads a file and returns the stored
  filename, relative path, size, sniffed content type, SHA-256, inline flag,
  and canonical ref.
- `GET /api/adrs/{adrUuid}/attachments` lists the owner folder.
- `GET /api/adrs/{adrUuid}/attachments/{filename}` serves the bytes with
  `X-Content-Type-Options: nosniff`, a sniffed `Content-Type`,
  `Content-Disposition`, `Cache-Control: private, no-store`, an `ETag` derived
  from the hash, and `304` handling.
- `PUT /api/adrs/{adrUuid}/attachments/{filename}` replaces the bytes at the
  same name. An optional `If-Match` hash returns `412` on a mismatch.
- `DELETE /api/adrs/{adrUuid}/attachments/{filename}` removes the file. It
  accepts a valid owner folder even when the owning ADR no longer exists, so an
  orphan can be removed from a lint finding.
- Deleting an ADR removes its attachment folder in the same guarded write.
  External writers that delete the Markdown file directly leave an orphan
  folder. Cleanup and lint report it.
- There is no rename in place. Delete the file and upload the replacement.

### Limits and validation

- The per-file limit is `attachments.max_file_bytes` (default 10 MiB). Empty
  files are rejected. The request body is bounded before it is read.
- Content types are detected from magic bytes, not the extension. The inline
  whitelist is `image/png`, `image/jpeg`, `image/gif`, and `image/webp`. All
  other types, including unknown binaries, are stored and served as downloads.
  SVG is never rendered inline.
- The owner UUID is validated. The filename must be a single path component.
  The resolved path must stay inside the owner folder. Symlink or junction
  components below the trusted root are rejected before reading or writing
  (the root itself may be a link; see
  [reject filesystem links below trusted roots](reject-filesystem-links-below-trusted-roots_a63fa2d9-317c-4758-8573-5e0504278330.md)).

### Metadata

- Alt text and any description live only in the Markdown body. There is no
  manifest or sidecar.
- Size, content type, inline flag, and hash are derived on read. The hash is
  never stored. It exists to build the `ETag` and to support `If-Match`.

### Lint

The following findings are errors:

- `attachmentTargetNotFound` — a body link points at a missing file.
- `attachmentCrossAdr` — a link points into another ADR's folder.
- `attachmentOwnerNotFound` — a link names an owner UUID that is not in the
  corpus.
- `attachmentMalformedRef` — a destination looks like an attachment form but
  does not parse.
- `attachmentUnreferenced` — a file has no body reference, including files in
  an ownerless folder.
- `attachmentLegacyLayout` — a flat file sits directly under `attachments/`.

None is auto-fixable. `attachmentUnreferenced` and `attachmentLegacyLayout` are
corpus-level (`field: attachment`) and do not block a write. The body-level
findings do. The web UI offers a per-finding Delete action behind a
confirmation dialog for `attachmentUnreferenced`. The corpus fixer never
deletes an attachment.

### Export

- The static site and print export copy only attachments referenced by included
  ADRs.
- The site mirrors the folder layout:
  `adr/attachments/<adr-uuid>/<name>.<ext>`. The exported Markdown and HTML use
  the relative path.
- A missing attachment gives a warning and falls back to a non-link. Lint is
  the failing gate.

### Binary and non-image files

Uploading and downloading xlsx, zip, PDF, and other binaries is supported. A
Markdown image renders an inline image. A Markdown link downloads the file. The
SPA resolves both through the authenticated client. Plain Markdown resolves the
relative path. The static export copies the file.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Flat directory with the UUID in the filename (previous model) | Globally unique names; one directory | Listing scans and reads the corpus; cleanup parses names; long filenames; no separate owner folder |
| Content-addressed storage with a manifest | Deduplication; integrity | Hard-to-read names; a second index; ownership and cleanup depend on the manifest |
| Per-ADR folders with a bare `adr://attachment/<name>` reference | Short canonical form | Unclear across ADRs; differs from the relative Markdown path |
| Global attachment pool with cross-ADR links | One copy of a shared file | Two owners, ambiguous deletion, broken references when one ADR is removed |
| Data URLs inline in Markdown | Self-contained document | Makes the ADR much larger; breaks Git diffs; size limits and sanitization get harder |

## Consequences

### Positive

- Listing one ADR reads one directory, not the whole attachment corpus.
- Deleting an ADR removes its files with a single folder operation.
- Filenames are short and descriptive; ownership comes from the folder.
- The reference rule is fixed: canonical = prefix + relative path.
- Lint catches missing, cross-ADR, malformed, legacy, and unreferenced files.
- Binaries download as normal files; images stay inline.
- The AI uses the same store and API as the UI.

### Negative

- Existing flat corpora are not read; this is a deliberate break.
- A file needed by two ADRs must be duplicated.
- Every attachment reference carries the owner folder segment.
- An unreferenced file is an error, so authors must link or delete it.

### Neutral

- Alt text lives in Markdown, not in attachment metadata.
- Replace overwrites the file; Git is the history.
- The API computes a hash on read and never stores it.

## Relations

- [Attachments Owned by Their ADR](attachments-owned-by-their-adr_0913570f-9085-4d86-90e2-68b7566a6008.md) — superseded model.
- [Canonical adr:// References](canonical-adr-references_c291c775-a909-4239-9e95-55e3950d69ba.md) — the reference grammar this decision extends.
- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — the attachment convention in context.
- [Static ADR Site Export](static-adr-site-export_b453743b-8af3-442e-8167-0f0761cd6635.md) — the export copy and link behavior.
- [Markdown Source with Live Preview](markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md) — the editor resolve/insert behavior.
