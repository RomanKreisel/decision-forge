---
id: d61e771e-9924-47ba-b70a-a373923631bd
status: accepted
supersededBy: ""
date: 2026-10-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Reboot decision. Supersedes the pre-reboot structure definition and the filename-based cross-ADR linking rules. Existing ADRs are migrated to this structure during the corpus cleanup; the template and the linter are derived artifacts and must follow this record.
labels:
  - Technology
  - Data
  - Product
---

# ADR Structure Definition

## Context

DecisionForge stores every architectural decision as a Markdown file in the project repository. The pre-reboot corpus defined a frontmatter schema with a `title` field, organization-scoped links, and filename-only references. The reboot changes three foundations at once:

- A project has exactly one ADR corpus and no organization layer.
- The title becomes a single H1 line in the Markdown body, so the body is the readable document in any editor, on GitHub, and in the rendered SPA.
- References become location-independent `adr://` identifiers in the API, while the files on disk keep ordinary relative links in both the body and frontmatter.

Without one authoritative definition, the parser, the serializer, the linter, the template, and the AI tools would each grow their own interpretation of the same file. The corpus would drift silently, which is the failure this product exists to prevent.

## Decision

This ADR is the single source of truth for the ADR file format. The template and every tool are implementations of this record. If they disagree, this ADR prevails.

### Frontmatter

Every ADR starts with a YAML frontmatter block delimited by `---`. The block contains exactly these fields:

| Field | Type | Required | Rules |
|-------|------|----------|-------|
| `id` | UUID v4 | yes | Immutable. Must equal the UUID in the filename and in every `adr://` reference. |
| `status` | enum | yes | `proposed`, `accepted`, `deprecated`, `superseded`, or `rejected`. |
| `supersededBy` | string | conditional | Required and non-empty when `status` is `superseded`; otherwise an empty string. Value is a relative `<slug>_<uuid>.md` filename. |
| `date` | date | yes | ISO 8601 `YYYY-MM-DD`. The date the decision was taken, not the date of the last edit. |
| `decision-makers` | array | yes | At least one entry with `name` and `email`. Optional per-person `stance` (`agree`, `disagree`, `neutral`). The people who made the decision. |
| `consulted` | array | no | Entries with `name` and `email`, without `stance`. People consulted before the decision. |
| `informed` | array | no | Entries with `name` and `email`, without `stance`. People kept informed about the decision. |
| `notes` | string | no | Free text for provenance, supersession notes, or open points. |
| `labels` | array | no | Optional project-defined labels. Each value must exist in the project taxonomy (see [Project-defined ADR labels](project-defined-adr-labels_df11ab7a-4415-4278-b106-3b4b41c42c38.md)); whitespace is trimmed, case is preserved. |

The three role lists follow MADR 4.0. A person's role is expressed by the list they appear in; there is no per-person role field. Decision-makers may additionally carry an optional `stance` (`agree`, `disagree`, or `neutral`); consulted and informed entries must not set one. At least one decision-maker is required, while `consulted` and `informed` may be empty or omitted.

> **Amendment 2026-12-07.** The optional `labels` field was added by [Project-defined ADR labels](project-defined-adr-labels_df11ab7a-4415-4278-b106-3b4b41c42c38.md). The rest of this schema is unchanged.

There is **no `title` field**. The title lives in the body so that the file is a complete, readable document without a parser.

### Title and filename

- The body begins with exactly **one** H1 line: `# <title>`.
- The H1 is a single line. Multi-line titles are invalid.
- The filename is `<kebab-title>_<uuid>.md`, where `<kebab-title>` is the H1 title converted to lowercase ASCII kebab case: non-alphanumeric characters become `-`, repeated `-` collapse, and leading/trailing `-` are trimmed.
- The `<uuid>` portion equals the frontmatter `id`.
- The filename, the H1, and the `id` are validated together. Renaming a title through a tool updates the filename and all incoming relative links in the same corpus.
- Titles are unique across the corpus. They are compared case-insensitively after trimming surrounding whitespace; a duplicate title is a validation error.
- The `id` never changes. It is the stable anchor for references, attachments, and history.

### Body sections

The following sections are recommended, not mandatory. Authors may add, omit, or reorder sections when the decision warrants it. The linter does not enforce their presence.

- `## Context` — the situation, forces, and constraints.
- `## Decision` — what was decided and why.
- `## Alternatives Considered` — evaluated options, usually as a table.
- `## Consequences` — positive, negative, and neutral effects.
- `## Relations` — links to related decisions.

### References

| Context | Canonical form | Example |
|---------|----------------|---------|
| Frontmatter `supersededBy` | relative filename | `single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md` |
| API payloads and tool arguments | `adr://<uuid>/<slug>.md` | `adr://115e5844-3282-4851-b646-b0697c0786c2/single-project-local-first-workspace.md` |
| Body links on disk | relative path | `[workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md)` |
| SPA navigation | application route | `/edit/<uuid>_<slug>` |
| Attachment in body | relative path | `attachments/diagram_<adr-uuid>.png` |
| Attachment in API | `adr://attachment/<name>_<adr-uuid>.<ext>` | `adr://attachment/diagram_<adr-uuid>.png` |

The split is deliberate: Markdown files remain usable in plain editors and on GitHub, while every machine-facing interface uses one location-independent identifier. The API canonicalizes relative body links and `supersededBy` to `adr://` on read and back to relative paths on write.

### Attachments

Attachments live in an `attachments/` directory next to the ADR files. The filename is `<descriptive-name>_<adr-uuid>.<ext>`. The UUID belongs to the ADR that owns the attachment. Details of limits, validation, ownership, and serving are defined in the attachment ADR.

**2026-12-05 — per-ADR folder.** Attachments now live in
`attachments/<adr-uuid>/<descriptive-name>.<ext>`; the folder carries the
owner and the filename carries no UUID. In bodies the relative form is
`attachments/<adr-uuid>/<name>.<ext>` and the API form is
`adr://attachment/<adr-uuid>/<name>.<ext>`. The References table above is
superseded for attachments. See
[Attachments Per ADR Folder](attachments-per-adr-folder_00b7d0f3-6e05-489c-81ed-29d0f63c197a.md).

### Encoding and formatting

- Files are UTF-8 without a byte-order mark.
- Frontmatter uses the field order shown above.
- The serializer preserves the author's Markdown body except for the normalizations required by this ADR.
- Editor-driven normalization (for example Markdown serialization after a WYSIWYG edit) is allowed only when the document was actually edited. A read followed by an unchanged write must not alter the file bytes; golden tests enforce this round-trip property.

### Supersession

A decision is never deleted or rewritten to hide its history. When a decision changes, a new ADR is written and the old one becomes `status: superseded` with `supersededBy` pointing at the new record. The old body stays intact.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Keep `title` in frontmatter | One field for tools to read; no H1 parsing | The file is not readable as a document without a parser; title and body can diverge; duplicates the filename slug |
| Numeric IDs (`ADR-0001`) | Human-friendly ordering | Requires coordination, is not stable across branches, and conflicts with the UUID-based reference model |
| UUID-only filenames | No rename handling | Files become unreadable in a directory listing and in Git diffs |
| Sidecar JSON metadata | Rich typing | Two sources of truth; breaks the "plain Markdown in Git" promise |
| Filename-only references | Simple relative links | Break on rename and file moves; no location-independent API form |

## Consequences

### Positive

- Every ADR is a complete document in any Markdown viewer.
- The UUID is a stable identity for links, attachments, AI tools, and history.
- One schema is shared by parser, serializer, linter, template, and AI tools.
- Relative body links keep the repository readable without DecisionForge.

### Negative

- The parser must handle an H1 in the body and validate it against the filename.
- Renaming a title requires rewriting incoming relative links in the corpus.
- Existing ADRs need a one-time migration from `title` frontmatter to an H1.

### Neutral

- The recommended sections mirror the previous corpus, so the migration is mostly mechanical.
- The schema deliberately has no `tags`, `owner`, or `reviewers` field. Those are additions that would need their own decision. `labels` is the one exception: it was introduced by [Project-defined ADR labels](project-defined-adr-labels_df11ab7a-4415-4278-b106-3b4b41c42c38.md), which amends this record without superseding its general decisions.
## Relations

- [Single-Project, Local-First Workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md) — the corpus has one project root.
- [Canonical adr:// References](canonical-adr-references_c291c775-a909-4239-9e95-55e3950d69ba.md) — the reference grammar used here.
- [Attachments Owned by Their ADR](attachments-owned-by-their-adr_0913570f-9085-4d86-90e2-68b7566a6008.md) — attachment naming and ownership.
- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) — where files live.
