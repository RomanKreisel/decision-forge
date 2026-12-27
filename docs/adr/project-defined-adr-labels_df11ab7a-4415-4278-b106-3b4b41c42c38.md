---
id: df11ab7a-4415-4278-b106-3b4b41c42c38
status: accepted
supersededBy: ""
date: 2026-12-07
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Process
  - Data
---

# Project-defined ADR labels

## Context

DecisionForge already generates short LLM summaries and temporary labels for the ADR listing. It caches them in hidden `.summaries/` sidecars. Those labels are model-specific, change when the model or prompt changes, and are not part of the record that people write. Users want a stable, project-level vocabulary that they control, so an ADR can be filtered and scanned by a small set of meaningful categories.

Two existing decisions constrain the change:

- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) says the frontmatter contains exactly the listed fields and that additions need their own decision.
- [Derived caches are disposable sidecars](derived-caches-are-disposable-sidecars-never-a-second-source-of-truth_ecb76c1f-ccb7-4d93-b3ea-ce5aede1b503.md) rejects "summaries and labels in the ADR frontmatter" because machine-generated fields clutter a document written by people and change on every model switch.

This record adds project-defined labels and keeps both general decisions intact: the labels are human-reviewed selections from a taxonomy that people own, not model output.

## Decision

### One project taxonomy

- The allowed labels are stored in `.decision-forge/config.yml` as a `labels` list.
- A project can define up to **100** labels. Each label must be **1–48 characters** after trimming surrounding whitespace, must not be empty, and must be unique by exact (case-sensitive) match.
- `dfcli init` creates a built-in default taxonomy: `Process`, `Technology`, `Product`, `Data`, `Security`, `Performance`, `Reliability`, `Operations`, `Quality`, `UX`, `Integration`.
- A missing `labels` key falls back to that default for older projects. An explicit empty list (`labels: []`) means no labels are allowed.
- Users can edit, add to, or delete the whole list in Settings. No label is special.

### Optional frontmatter selection

- An ADR may carry an optional `labels` list in its YAML frontmatter.
- Values are compared **case-sensitively after trimming** surrounding whitespace. `"Security "` matches `Security`; `"security"` does not.
- The key is omitted when the ADR has no labels and never existed in the file. An existing empty list is preserved as `labels: []`.
- The label selection is human data: a user chooses it, or reviews and accepts an AI proposal. It is not a derived cache, and a model change does not invalidate it.

### Lint is authoritative

- `unknownLabel` (error) reports a label that is not in the project taxonomy.
- `blankLabel` (error) reports an empty label value.
- Every production lint path (CLI, HTTP validate/in-flight lint, assistant lint tools) receives the project taxonomy, so the browser, the terminal, and the assistant agree on what is valid.

### The AI proposes, never invents

- The assistant and the editor may propose labels, but only from the project taxonomy. The model receives the taxonomy and returns a subset; unknown values are discarded.
- Suggestions are advisory. On create, the editor proposes after a debounce. On edit, the user asks for a suggestion explicitly. Saving never blocks on a suggestion.
- AI is a gated capability: when it is disabled or no key is configured, no suggestion is shown and nothing is written.

### Presentation and surfaces

- Labels render as outlined chips. The label name is always visible, plus a deterministic color dot. The color dot comes from an FNV-1a hash of the trimmed name over a 12-slot palette. Color is never the only signal.
- Labels appear in the ADR list and search results (abbreviated with a tooltip), the detail view, the editor details panel, and the static export (index, ADR pages, `index.json`, and the site search).
- Status stays a filled pill. Labels use the outlined chip style so the two color systems do not compete.

### Commands

- `dfcli adr label suggest <prefix>` prints AI suggestions without writing.
- `dfcli adr label set <prefix> --label A --label B` (or `--clear`) sets the selection explicitly.
- `dfcli adr label apply <prefix|--all>` writes AI, heuristic, or explicit labels. `--dry-run` and `--json` help review a corpus-wide backfill.
- `adr create`/`adr edit` suggest labels after the editor closes when AI is active and stdout is a TTY; `--no-suggest-labels` disables it for scripts.

### The AI sidecar labels are retired

The LLM summary sidecar now carries only a summary. `list_adrs` reads labels from the ADR frontmatter, and the exporter reads them from the page model. A stale sidecar with a `labels` key is accepted and ignored.

## Consequences

### Positive

- One stable vocabulary per project; the same ADR shows the same labels in the browser, the terminal, the assistant, and the published site.
- Users control the list completely, including deleting it.
- The schema change is explicit and lint-enforced, so mismatches show up immediately.
- Human-reviewed labels stay durable across model changes.

### Negative

- The taxonomy is project content and must be maintained like any other configuration.
- Changing a label's spelling leaves existing ADR values without a matching label until they are edited; lint reports the mismatch.
- The AI suggestion costs a model call and is unavailable without a configured provider/key.

### Neutral

- The default taxonomy is a starting point, not a standard; projects are expected to tailor it.
- Labels are single flat strings; hierarchies, icons, and per-label descriptions are out of scope.

## Relations

- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — amended by this record to add the optional `labels` field; its general schema is unchanged.
- [Derived caches are disposable sidecars](derived-caches-are-disposable-sidecars-never-a-second-source-of-truth_ecb76c1f-ccb7-4d93-b3ea-ce5aede1b503.md) — clarifies that human-reviewed project labels are not a derived cache; the sidecar labels are retired.
- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) — the taxonomy is stored in `config.yml` and the selection in the ADR file.
- [AI as a Gated Capability](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) — suggestions only run when AI is enabled and a key is configured.
- [Static ADR Site Export](static-adr-site-export_b453743b-8af3-442e-8167-0f0761cd6635.md) — labels are published in the index, ADR pages, machine-readable output, and search.
- [CLI Offers the Local Service](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) — the label command lives under `adr`; the read-only `ai` group is unchanged.
