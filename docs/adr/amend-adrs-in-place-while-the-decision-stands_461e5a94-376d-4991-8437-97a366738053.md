---
id: 461e5a94-376d-4991-8437-97a366738053
status: accepted
supersededBy: ""
date: 2026-11-24
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Process
  - Data
---

# Amend ADRs in place while the decision stands

## Context

- Changes to existing decisions were handled in different ways. Some records were amended in place. Others were superseded for changes that only clarified, refined, or extended the decision.
- Unnecessary supersessions make the corpus hard to review. The list fills with near-duplicates, and readers must follow supersession chains to find the current state.
- The authoritative structure record states the opposite — "When a decision changes, a new ADR is written and the old one becomes `status: superseded`" — without separating a changed decision from a refined one. The same record also has amendments of its own.
- Git already records every edit with author, date, and diff. A change log inside the ADR would duplicate that and could never be trusted. Nothing guarantees that it was updated, or updated correctly, when the record changed. Git has no such gap: an uncommitted edit is not an edit, and the diff shows what actually changed.

## Decision

- Amend an ADR **in place**, keeping its status, whenever the decision itself is unchanged.
- In-place covers: clarifications, precisions, added detail or examples, an expanded rationale, new relations, added consequences.
- `id`, title, and `date` stay unchanged — `date` is the date the decision was taken, not the last edit.
- Supersede only when the decision itself changes: a reversal, a different approach, or a new constraint incompatible with the original choice. Supersession makes a changed decision visible; it is not a tool for editing.
- Write no change history into the ADR: no "amended" lines, change logs, or revision dates in the body or in `notes`.
- The history of an ADR lives in git — the only place where it is reliably complete and correct.
- Test for the boundary: if the original decision statement would still be accepted as written today, amend in place; if it would have to be rejected, supersede.

## Alternatives Considered

| Alternative | Pros | Cons |
| ----------- | ---- | ---- |
| Always supersede (previous practice) | Unambiguous lineage; every change is its own record; the old text stays frozen | Inflates the corpus; a refinement looks like a reversal; readers must follow chains to find the current state; the overview suffers |
| Amend in place and drop supersession entirely | Smallest possible corpus; exactly one current record per decision | Real reversals would no longer be recognizable; the history of a changed direction would be lost |
| Keep a change log in the body or in `notes` | The record is self-contained; the evolution is visible without leaving the file | Duplicates git; nothing guarantees the log was maintained, or maintained correctly, so it can silently drift from the record; the record grows and mixes decision with history; readers must separate the two |

## Consequences

### Positive

- One current record per decision: the corpus stays small and the ADR list stays readable.
- Readers find the current state without following supersession chains.
- No duplicated history inside the ADR. Git remains the one place to inspect how a record evolved, and the only reliably complete one.
- `id`, title, and `date` stay stable, so references and the decision date do not churn.

### Negative

- The boundary between "refined" and "changed" is a judgment call. Different authors will draw it differently.
- A reader of the current file cannot see what changed or when without consulting git.
- A record amended several times no longer shows that its original form was different.

### Neutral

- This is deliberately the more practical choice. Supersession would be the cleaner model in theory, but it costs overview for changes that are only refinements.
- Refines a statement in [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md), which until now prescribed supersession for any change.
- Tooling is unaffected; both editing and superseding already exist.

## Relations

- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) – its supersession section states the rule this decision refines.
- [Document Architecture Decisions as ADRs](document-architecture-decisions-as-adrs_abce46a2-9d5b-4121-a64b-286260e63fa0.md) – the documentation practice this decision applies to.
- [ADR identity is the frontmatter UUID](adr-identity-is-the-frontmatter-uuid_4b8d2f1a-9c3e-4a6b-8f7d-2e5c1a9b3d40.md) – a stable `id` and in-place writes are what make amending in place safe.
