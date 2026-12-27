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
  Supersedes the filename-based cross-ADR linking record and the organization-relative path rules. The UUID is the identity; the slug is for humans.
labels:
  - Data
  - Technology
  - Product
---

# Canonical adr:// References

## Context

A decision record is useful only if other records, the API, the SPA, and AI tool calls can link to it. The first system used relative Markdown paths as the main reference. Those paths break when a title changes, when a file moves, or when the same record is read from a different organization directory. The organization layer itself is now gone.

One identifier must survive renames and must not depend on the file's current location. Ordinary relative links must also keep working so the repository stays readable without the tool.

## Decision

The canonical machine-readable reference is `adr://`.

### Grammar

```
adr://<uuid>/<kebab-title>.md
adr://attachment/<name>_<adr-uuid>.<ext>
```

- `<uuid>` is the ADR's immutable UUID v4.
- `<kebab-title>` is the title slug used in the filename. It is for information only: lookup uses the UUID. A stale slug in a reference causes a lint warning, not a broken link.
- The attachment form carries the owning ADR's UUID in the filename, as defined by the attachment ADR.
- There is no organization, project, or host part. Those parts would make the reference depend on location.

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

When the API returns a document, it converts relative body links to `adr://`. When it writes a document, it converts `adr://` links back to relative paths. Stored Markdown never contains an `adr://` body link. The file stays readable in GitHub, VS Code, and any Markdown viewer.

Frontmatter uses the same split. The file stores `supersededBy` as a relative `<slug>_<uuid>.md` filename. API payloads and AI tools use `adr://<uuid>/<slug>.md`. The API converts between the two forms on read and write.

In the SPA, the slug in `/edit/<uuid>_<slug>` is for information only. Navigation and lookups use only the UUID. After the ADR loads, the form replaces the slug with the current title slug.

### Resolution and rename

- Resolution looks up the UUID in the current corpus. A missing UUID is a broken reference.
- When an ADR title is renamed, the system updates its filename and rewrites incoming relative links in the same corpus in one operation. The UUID does not change.
- Moving a file inside the corpus does not invalidate `adr://` references. It does invalidate relative body links, and the rename/move operation rewrites them.
- A reference with the correct UUID but a stale slug still resolves. The system reports a stale-slug warning.
- A reference to a superseded ADR remains valid. Tools may show the supersession, but must not rewrite the link automatically.
- There is no network resolution, no registry, and no redirect service. Everything resolves against the local corpus.

### Lint rules

- `referenceTargetNotFound` — the UUID is not in the corpus.
- `referenceSlugStale` — the UUID exists but the slug no longer matches.
- `referenceAmbiguous` — the UUID maps to more than one file. This is a corpus integrity error.
- **2026-12-03 — self-referencing web URLs.** Suppose a body link uses an HTTP(S), protocol-relative, or root-relative URL that contains a UUID from this corpus. The system reports it as `bodyLinkUsesHttpAdrUrl` (warning, auto-fixable). If a URL contains more than one corpus UUID, the system reports `bodyLinkAmbiguousAdrUrl` (warning, not auto-fixable). Attachment URLs are not ADR links. An attachment URL is any web URL with an `attachments` path segment. UUIDs from other corpora are allowed unchanged. This enforces the rejection of "HTTP URLs to the local service" in Alternatives Considered.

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

- The API must convert between `adr://` and relative paths on every read and write. Golden tests must keep the round trip lossless.
- A custom scheme needs parsing, validation, and error messages.
- Users can write a correct UUID with a stale slug. The lint warning must be easy to understand.

### Neutral

- The slug in the reference helps readability. It is not an identity.
- Superseded references stay as they are. History is not rewritten.

## Relations

- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — where the reference forms appear.
- [Attachments Owned by Their ADR](attachments-owned-by-their-adr_0913570f-9085-4d86-90e2-68b7566a6008.md) — the attachment form.
- [Single-Project, Local-First Workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md) — why there is no organization segment.
- [ETag-Based Optimistic Locking](etag-based-optimistic-locking_c3e71e3f-5a8d-4f2b-8c1e-7d4a8b6f0e32.md) — the write guard used by renames.
