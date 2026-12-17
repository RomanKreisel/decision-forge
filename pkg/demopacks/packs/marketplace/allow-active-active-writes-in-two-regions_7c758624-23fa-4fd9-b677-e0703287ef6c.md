---
id: 7c758624-23fa-4fd9-b677-e0703287ef6c
status: rejected
supersededBy: ""
date: 2026-07-30
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Allow active-active writes in two regions

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Two-region writes were proposed to remove the primary database as a single point of failure.

## Decision

Do not run active-active writes. **The ledger and inventory need a single writer**; use a warm standby with tested failover instead.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Active-active for reads only | Regional read latency | Writes still cross regions |

## Consequences

### Positive

- No conflict resolution for money or stock

### Negative

- A regional failover takes minutes

## Relations

- [Derive balances from the ledger](derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md) – Defines the money model this decision relies on.
