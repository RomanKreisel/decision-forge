---
id: 49655ebc-a545-4027-90a0-287edeb73dd0
status: superseded
supersededBy: canonical-adr-references_c291c775-a909-4239-9e95-55e3950d69ba.md
date: 2026-06-08
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Data
---

# Cross-ADR Reference Linking

## Context

The reference format for ADR linking (same-org and cross-org) is defined in the [ADR Structure Definition (legacy)](adr-structure-definition-legacy_39322cbe-0537-4d4d-a1c4-87ea97e3e0b7.md). This ADR covers additional rules that build on that foundation.

## Decision

### Visibility Constraint for Cross-Org References

An organization may only reference ADRs belonging to its direct or indirect **parent** organizations. References to ADRs in child organizations or unrelated organizations are not permitted.

This ensures that a sub-team (child org) can reference enterprise-level decisions (parent org), but the enterprise cannot accidentally couple to implementation details of any specific sub-team.

### Auto-Correction on Filename Change

When an ADR's title is edited, its filename changes (the kebab-case portion updates while the UUID stays the same). The system must scan all ADR files within the same organization and all linked parent organizations for references matching the old filename and update them to the new filename.

### Reference Resolution

- Same-org references are resolved by looking up the UUID in the current organization's ADR store
- Cross-org references use the organization UUID to identify the target organization, then look up the ADR UUID within that organization
- Resolution must enforce the visibility constraint: only parent orgs are accessible

## Alternatives Considered

| Alternative | Pros | Cons |
|---|---|---|
| References allowed in both directions (parent ↔ child) | More flexibility; parent can reference sub-team ADRs | Creates coupling; parent org accumulates dependencies on child implementation details |
| References allowed between any orgs | Maximum flexibility | No isolation; cross-org references become unmanageable |
| No cross-org references at all | Simplest model; pure isolation | Cannot reference shared enterprise decisions; forces duplication of ADRs across organizations |

## Consequences

### Positive

- Parent-child visibility preserves org boundaries while enabling top-down reference flow
- Auto-correction keeps links valid when ADR titles change
- UUID stability ensures references survive title changes

### Negative

- Cross-org references use UUIDs which are less human-readable than names
- Auto-correction requires a full scan of related ADR files on every title edit
- A child org cannot reference sibling org ADRs without a common parent

### Neutral

- Reference resolution requires a graph traversal to check parent-org visibility
- The visibility constraint is enforced at resolution time, not at write time

## Relations

- [ADR Structure Definition (legacy)](adr-structure-definition-legacy_39322cbe-0537-4d4d-a1c4-87ea97e3e0b7.md) – Defines the reference format this ADR builds upon
- [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md) – Defines organization isolation and parent-org relationships that enable cross-org references
