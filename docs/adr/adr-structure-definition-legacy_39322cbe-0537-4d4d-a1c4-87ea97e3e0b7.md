---
id: 39322cbe-0537-4d4d-a1c4-87ea97e3e0b7
status: superseded
supersededBy: adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md
date: 2026-06-08
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Technology
  - Product
  - Process
---

# ADR Structure Definition (legacy)

## Context

The project uses Architecture Decision Records (ADRs) to document architectural decisions, as established by [document-architecture-decisions-as-adrs](document-architecture-decisions-as-adrs_abce46a2-9d5b-4121-a64b-286260e63fa0.md). A template at `docs/adr/templates/adr-template.md` gives a starting point for new ADRs. But no decision has formally defined the structure itself: the frontmatter schema, filename conventions, linking rules, and attachment guidelines.

Without a formal definition:
- The frontmatter fields have no documented rationale, format constraints, or rules for what is optional
- It is unclear whether conventions like filename consistency or link formats are required or just customary
- The template can drift from what the linter enforces, and the linter can drift from the template, with no authoritative reference to settle the ambiguity

This ADR is the single source of truth (SPOT) for the ADR structure. The template and the linter must follow this ADR; this ADR does not follow them.

## Decision

All ADRs in the DecisionForge project must follow the structure defined below. This covers the frontmatter schema, filename convention, markdown section guidance, linking rules, and attachment placement.

### Frontmatter Schema

Every ADR must begin with a YAML frontmatter block delimited by `---`. The following fields are defined:

| Field | Type | Required | Constraints |
|---|---|---|---|
| `id` | UUID v4 (RFC 4122) | Yes | Must be a valid UUID v4. Immutable once assigned. |
| `title` | String | Yes | Concise statement of the decision. |
| `status` | Enum | Yes | One of: `proposed`, `accepted`, `deprecated`, `superseded`, `rejected`. |
| `supersededBy` | String | Conditional | Required when `status` is `superseded`. Must be empty otherwise. The value is the Markdown filename of the superseding ADR (e.g. `my-adr_<uuid>.md`). |
| `date` | Date | Yes | Format: `YYYY-MM-DD` (ISO 8601). Must not be in the future. |
| `participants` | Array | Yes | At least one entry. Each entry is an object with `name` (string, required), `email` (string, required, valid email format), and `stance` (enum, required: `agree`, `disagree`, or `neutral`). |
| `notes` | String | No | Free text for open questions, references, or other notes. |

### Filename Convention

The filename must follow the pattern:

```
<kebab-case-title>_<uuid>.md
```

- **Extension:** `.md` (case-insensitive)
- **Title portion:** The frontmatter `title` converted to kebab-case (lowercase, non-alphanumeric characters replaced with `-`, leading and trailing `-` trimmed). It must match the result of applying this transformation to the `title` field.
- **UUID portion:** Must exactly match the frontmatter `id`.

The linter enforces consistency between the frontmatter and the filename. This consistency must never be violated.

Assigning a new UUID to an ADR is not supported. The UUID is the stable anchor for all cross-references. It must stay immutable for the lifetime of the ADR.

### Markdown Sections

The following sections are **recommended**, not mandatory. Authors may add, omit, or reorder sections as the decision requires.

- **`## Context`** — The situation that motivates the decision. What problem, opportunity, or constraint does it address?
- **`## Decision`** — What was decided and why it was chosen.
- **`## Alternatives Considered`** — Options that were evaluated but not selected, presented as a table with pros and cons.
- **`## Consequences`** — Effects of the decision, divided into **Positive**, **Negative**, and **Neutral** subsections.
- **`## Relations`** — Links to related ADRs (optional).

The linter does not enforce the presence or order of these sections.

### Linking Between ADRs

Links to other ADRs follow the convention defined in [cross-adr-reference-linking](cross-adr-reference-linking_49655ebc-a545-4027-90a0-287edeb73dd0.md):

- **Same-organization references:** Use the ADR filename directly (no prefix).

  ```markdown
  [related-decision](some-adr_<uuid>.md)
  ```

- **Cross-organization references:** Use a relative path with the target organization's UUID.

  ```markdown
  [related-decision](../<org-uuid>/some-adr_<uuid>.md)
  ```

### Attachments

Files referenced by an ADR (images, diagrams, supporting documents) must be placed in an `attachments/` directory next to the ADR file. The attachment filename should follow the pattern:

```
<descriptive-name>_<adr-uuid>.<ext>
```

The UUID in the attachment filename must match the `id` of the referencing ADR. This keeps attachments linked to the correct ADR if the title changes.

For example, an ADR with `id: "39322cbe-0537-4d4d-a1c4-87ea97e3e0b7"` may have:

```
attachments/architecture-diagram_39322cbe-0537-4d4d-a1c4-87ea97e3e0b7.png
```

### Source of Truth

This ADR is the single source of truth for the ADR structure. The template at `docs/adr/templates/adr-template.md` and the linter are derived artifacts. If this ADR and those artifacts disagree, this ADR prevails.

## Alternatives Considered

Without a formal definition of the ADR structure, the project would rely on implicit conventions. The application is growing and gains features like attachment handling, cross-org referencing, and programmatic ADR creation. Without a defined schema, this would lead to inconsistencies, ambiguity, and maintenance problems.

## Consequences

### Positive

- One authoritative definition of every frontmatter field, its format, and whether it is optional
- Filename, linking, and attachment conventions are documented and traceable
- The template and linter can be validated against this ADR
- Future changes to the structure go through the ADR process

### Negative

- The ADR, template, and linter may get out of sync over time if changes are not propagated

### Neutral

- Existing ADRs already comply with this definition
- The template remains a helpful quick-start but is no longer the authority

## Relations

- [document-architecture-decisions-as-adrs](document-architecture-decisions-as-adrs_abce46a2-9d5b-4121-a64b-286260e63fa0.md) – Establishes the practice of using ADRs in this project
- [cross-adr-reference-linking](cross-adr-reference-linking_49655ebc-a545-4027-90a0-287edeb73dd0.md) – Defines visibility constraints and auto-correction for cross-org ADR references
- [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md) – Organization isolation model that governs cross-org reference scope
