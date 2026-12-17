---
id: c291c775-a909-4239-9e95-55e3950d69ba
status: accepted
supersededBy: ""
date: 2026-10-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Reboot decision. Supersedes the filename-based cross-ADR linking record and the organization-relative path rules. The UUID is the identity; the slug is for humans.
labels:
  - Data
  - Technology
  - Product
---

# Canonical adr:// References

## Context

A decision record is useful only if it can be linked from other records, from the API, from the SPA, and from AI tool calls. The first system used relative Markdown paths as the primary reference. Those paths break when a title changes, when a file moves, or when the same record is addressed from a different organization directory. The organization layer itself is gone in the reboot.

What remains is the need for one identifier that survives renames and is independent of the file's current location, plus ordinary relative links so the repository stays readable without the tool.

## Decision

The canonical machine-readable reference is `adr://`.

### Grammar

```
adr://<uuid>/<kebab-title>.md
adr://attachment/<name>_<adr-uuid>.<ext>
```

- `<uuid>` is the ADR's immutable UUID v4.
- `<kebab-title>` is the title slug used in the filename. It is informational: resolution uses the UUID. A stale slug in a reference is a lint warning, not a broken link.
- The attachment form carries the owning ADR's UUID in the filename, as defined by the attachment ADR.
- There is no organization, project, or host segment. Those would make the reference location-dependent.

**2026-12-05 — attachment form.** The attachment grammar is now
`adr://attachment/<adr-uuid>/<name>.<ext>` and the on-disk form is
`attachments/<adr-uuid>/<name>.<ext>`. The canonical form is exactly the
`adr://attachment/` prefix plus the relative path. The two attachment rows in
the table below are superseded; the ADR-reference grammar is unchanged. See
[Attachments Per ADR Folder](attachments-per-adr-folder_00b7d0f3-6e05-489c-81ed-29d0f63c197a.md).

### Where each form is used

| Context | Form |
|---------|------|
| Frontmatter `supersededBy` | `<slug>_<uuid>.md` (relative filename) |
| API request and response payloads | `adr://<uuid>/<slug>.md` |
| AI tool arguments and results | `adr://<uuid>/<slug>.md` |
| Markdown body links on disk | relative path, e.g. `other_<uuid>.md` |
| SPA internal navigation | `/edit/<uuid>_<slug>` |
| Attachment in Markdown body | `attachments/<name>_<adr-uuid>.<ext>` |
| Attachment in API | `adr://attachment/<name>_<adr-uuid>.<ext>` |

The API canonicalizes relative body links to `adr://` when it returns a document and converts `adr://` back to relative paths when it writes one. The stored Markdown never contains an `adr://` body link, so the file remains readable in GitHub, VS Code, and any Markdown viewer.

The same split applies to frontmatter: the file stores `supersededBy` as a relative `<slug>_<uuid>.md` filename, while API payloads and AI tools use `adr://<uuid>/<slug>.md`. The API converts between the two forms on read and write.

In the SPA, the slug in `/edit/<uuid>_<slug>` is informational: navigation and lookups use the UUID only, and the form replaces the slug with the current title slug after the ADR loads.

### Resolution and rename

- Resolution looks up the UUID in the current corpus. A missing UUID is a broken reference.
- Renaming an ADR's title updates its filename and rewrites incoming relative links in the same corpus in one operation. The UUID does not change.
- Moving a file within the corpus does not invalidate `adr://` references. It does invalidate relative body links; the rename/move operation rewrites them.
- A reference with the right UUID but a stale slug resolves successfully and is reported as a stale-slug warning.
- A reference to a superseded ADR remains valid. Tools may surface the supersession, but must not rewrite the link automatically.
- No network resolution, no registry, and no redirect service. Everything is resolved against the local corpus.

### Lint rules

- `referenceTargetNotFound` — the UUID is not in the corpus.
- `referenceSlugStale` — the UUID exists but the slug no longer matches.
- `referenceAmbiguous` — the UUID maps to more than one file. This is a corpus-integrity error.
- **2026-12-03 — self-referencing web URLs.** A body link that uses an
  HTTP(S), protocol-relative, or root-relative URL containing a UUID from this
  corpus is reported as `bodyLinkUsesHttpAdrUrl` (warning, auto-fixable). A URL
  containing more than one corpus UUID is `bodyLinkAmbiguousAdrUrl` (warning,
  not auto-fixable). Attachment URLs — any web URL with an `attachments` path
  segment — are not ADR links. Foreign UUIDs are allowed unchanged. This
  enforces the "HTTP URLs to the local service" rejection in Alternatives
  Considered.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| `adr://<uuid>/<slug>.md` (chosen) | Stable identity; readable; location-independent; no collision | Custom scheme; two forms to convert |
| Relative filename only | Native Markdown; no tooling | Breaks on rename; no location-independent API form |
| Bare UUID | Shortest stable identity | Unreadable in logs and UI; no human hint |
| UUID only in query string | Easy to parse | Ugly in Markdown; not a real URI hierarchy |
| HTTP URLs to the local service | Clickable everywhere | Port and token change; leaks local details; broken when the service is off |
| Numeric ADR IDs | Human-friendly | Coordination, collisions across branches, unstable history |

## Consequences

### Positive

- Links survive title changes, file moves, and corpus reorganization.
- The same identifier works in the API, the AI tools, and the SPA.
- Markdown files remain readable without DecisionForge.
- No registry or network resolution is required.

### Negative

- The API must convert between `adr://` and relative paths on every read and write. Golden tests are required to keep the round-trip lossless.
- A custom scheme needs parsing, validation, and error messages.
- Users can write a correct UUID with a stale slug; the lint warning must be understandable.

### Neutral

- The slug in the reference is a readability aid, not an identity.
- Superseded references stay as they are; history is not rewritten.

## Relations

- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — where the reference forms appear.
- [Attachments Owned by Their ADR](attachments-owned-by-their-adr_0913570f-9085-4d86-90e2-68b7566a6008.md) — the attachment form.
- [Single-Project, Local-First Workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md) — why there is no organization segment.
- [ETag-Based Optimistic Locking](etag-based-optimistic-locking_c3e71e3f-5a8d-4f2b-8c1e-7d4a8b6f0e32.md) — the write guard used by renames.
