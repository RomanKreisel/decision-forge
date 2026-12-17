---
id: 2dbd0427-f93b-4c55-b19f-fd3e2a3c1aa1
status: accepted
supersededBy: ""
date: 2024-09-28
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Soft-delete catalog entries with tombstones

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Hard deletes orphaned order lines and broke historical receipts. Restoring a mistakenly deleted listing was impossible.

## Decision

Soft-delete listings with a tombstone record that keeps the id, seller, and deletion reason. Public queries exclude tombstones; order history keeps resolving them.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Hard delete with order snapshots | Clean tables | Order history loses the live listing |
| Archive to a separate table | Small hot tables | Two query paths and restore complexity |

## Consequences

### Positive

- Order history stays readable
- Accidental deletes are recoverable

### Negative

- Every query must filter tombstones explicitly
