---
id: 3f692a40-56fd-454e-ae14-e467248b2bda
status: deprecated
supersededBy: ""
date: 2024-08-27
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Run a separate operations console from the buyer app

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Support used a small separate SPA to look up orders and sellers, deployed independently from the marketplace frontend.

## Decision

Keep the console read-only for existing support workflows and move new operations into the main admin area. Remove the standalone console when the last workflow is migrated.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A third-party operations tool | No console to build | Data export and access-control work |

## Consequences

### Positive

- Support keeps its current tools during the migration

### Negative

- A second frontend and auth path to maintain
