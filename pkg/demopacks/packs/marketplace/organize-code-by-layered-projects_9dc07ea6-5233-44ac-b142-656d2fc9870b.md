---
id: 9dc07ea6-5233-44ac-b142-656d2fc9870b
status: superseded
supersededBy: "organize-code-by-vertical-slice_57178dfe-7654-4e47-8172-de12198d4941.md"
date: 2024-02-24
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Organize code by layered projects

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The initial solution mirrored the textbook layering: API, application, domain, and infrastructure projects.

## Decision

Split the solution into one project per layer and let each layer reference only the one below it.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Vertical slices | A feature stays in one folder | Some duplication between slices |
| A single project with feature folders | Fewer projects | Layer boundaries exist only by convention |

## Consequences

### Positive

- Dependency direction is enforced by the compiler

### Negative

- Every feature touches four projects
- The domain project becomes an anemic pass-through

## Relations

- [Organize code by vertical slice](organize-code-by-vertical-slice_57178dfe-7654-4e47-8172-de12198d4941.md) – Superseded by this decision.
