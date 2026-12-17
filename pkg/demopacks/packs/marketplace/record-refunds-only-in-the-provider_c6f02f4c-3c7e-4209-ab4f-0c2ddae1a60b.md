---
id: c6f02f4c-3c7e-4209-ab4f-0c2ddae1a60b
status: superseded
supersededBy: "record-refunds-as-ledger-entries_dcdf7b70-7f32-460a-b225-f143e9efd3f6.md"
date: 2025-10-22
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Record refunds only in the provider

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first refund flow called the provider and stored only the provider reference on the order.

## Decision

Treat the provider refund record as the source of truth and import settlements nightly.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Record refunds in the ledger | Balances reflect refunds immediately | A reconciliation job to own |
| Import provider refund exports nightly | No write path | A day of lag and an export dependency |

## Consequences

### Positive

- No duplicate refund bookkeeping

### Negative

- Balances lag until settlement
- A provider export failure hides refunds

## Relations

- [Record refunds as ledger entries](record-refunds-as-ledger-entries_dcdf7b70-7f32-460a-b225-f143e9efd3f6.md) – Superseded by this decision.
