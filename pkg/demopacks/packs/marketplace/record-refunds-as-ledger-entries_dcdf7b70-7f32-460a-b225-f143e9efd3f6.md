---
id: dcdf7b70-7f32-460a-b225-f143e9efd3f6
status: accepted
supersededBy: ""
date: 2025-10-28
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Record refunds as ledger entries

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Refund state lived only at the provider, so the marketplace balance did not reflect refunded orders until the next settlement import.

## Decision

Record every refund as a ledger entry in the same transaction that records the refund intent, then reconcile the provider result into the ledger. **The provider is an execution channel, not the book of record**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Provider-only refund records | One write path | Balances lag until settlement |
| Manual reconciliation with finance | No integration | Refunds are invisible to seller balances |

## Consequences

### Positive

- Seller balances reflect refunds immediately

### Negative

- Refund reconciliation is an explicit job

## Relations

- [Derive balances from the ledger](derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md) – Defines the money model this decision relies on.
