---
id: a1ed737d-013e-4e8c-a3d8-1b50b4f74396
status: rejected
supersededBy: ""
date: 2025-03-06
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Give every seller a dedicated database

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Isolating sellers in separate databases was proposed to simplify data deletion and noisy-neighbour problems.

## Decision

Keep one shared database with seller-scoped rows and row-level security where needed. Per-seller databases multiply migrations and connection management for a problem partitioning can solve.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Schema per seller | Stronger isolation | Thousands of schemas to migrate |

## Consequences

### Positive

- One migration path for the whole catalog

### Negative

- A very large seller still shares the cluster
