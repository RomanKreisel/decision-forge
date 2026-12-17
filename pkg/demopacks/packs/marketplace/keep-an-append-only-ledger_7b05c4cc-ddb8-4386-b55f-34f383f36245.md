---
id: 7b05c4cc-ddb8-4386-b55f-34f383f36245
status: superseded
supersededBy: "derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md"
date: 2025-09-07
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Keep an append-only ledger

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A double update bug left a seller with a negative balance and no way to reconstruct which entries were wrong.

## Decision

Record every money movement as an immutable double-entry ledger row. Never update or delete a ledger entry; correct mistakes with a reversing entry.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Derive balances from the ledger | One source of truth | Aggregation cost and cache invalidation |
| An external ledger service | Vendor guarantees | Cost and data residency concerns |

## Consequences

### Positive

- Every balance is reconstructible
- Corrections are auditable

### Negative

- Every money path writes at least two rows

## Relations

- [Derive balances from the ledger](derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md) – Superseded by this decision.
