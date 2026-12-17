---
id: e4a6eaf0-b91c-4784-a6fb-45d9dcddf163
status: accepted
supersededBy: ""
date: 2026-01-26
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Allow partial refunds

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Partial refunds were handled outside the platform, so order totals and seller balances disagreed with the actual money movement.

## Decision

Support partial refunds per line item and per amount, recorded as ledger entries linked to the original capture. Never allow a refund above the captured amount.

## Consequences

### Positive

- Refunds match the real resolution
- Ledger stays balanced

### Negative

- Refund UI and reconciliation are more complex

## Relations

- [Derive balances from the ledger](derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md) – Defines the money model this decision relies on.
- [Record refunds as ledger entries](record-refunds-as-ledger-entries_dcdf7b70-7f32-460a-b225-f143e9efd3f6.md) – Defines how refunds enter the ledger.
