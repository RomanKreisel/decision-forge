---
id: 49cdc8d3-7215-4e27-a663-ef3c61e81c10
status: accepted
supersededBy: ""
date: 2024-12-26
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Store prices in minor currency units

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Floating-point prices produced rounding differences between cart, order, and payout totals.

## Decision

Store every amount as an integer in minor units with an explicit currency code. Convert only for display and keep every arithmetic step in integers.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Decimal columns | Readable values | Rounding rules differ per database driver |
| Floating point | No conversion | Drift in totals and payouts |

## Consequences

### Positive

- No floating-point drift in totals

### Negative

- Every integration must respect the minor-unit convention

## Relations

- [Configure fees per category](configure-fees-per-category_ca139f13-9784-45bc-a9c4-5c7904f92458.md) – Fees are calculated in the same minor-unit model.
- [Record refunds as ledger entries](record-refunds-as-ledger-entries_dcdf7b70-7f32-460a-b225-f143e9efd3f6.md) – Refund amounts use the stored minor units.
