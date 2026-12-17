---
id: 752ad95b-68eb-4bc1-8f5d-3f1c3259aa0f
status: accepted
supersededBy: ""
date: 2025-11-10
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Buy a tax engine instead of building one

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Tax rules differ by country, product category, and seller registration, and the hard-coded table was wrong for two categories within a month.

## Decision

Use a tax engine for rate determination and invoice calculation, and store the engine result with the order. The marketplace owns the integration and the audit trail, not the rules.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Build a rules engine | Full control | A compliance incident waiting to happen |
| Let an accountant maintain a rate table | Cheap at low volume | Category exceptions and registrations drift |

## Consequences

### Positive

- Rate changes arrive without a release
- One calculation for invoices and reporting

### Negative

- Per-transaction cost and a vendor dependency

## Relations

- [Configure fees per category](configure-fees-per-category_ca139f13-9784-45bc-a9c4-5c7904f92458.md) – Tax and fees are calculated on the same order lines.
- [Record refunds as ledger entries](record-refunds-as-ledger-entries_dcdf7b70-7f32-460a-b225-f143e9efd3f6.md) – Tax refunds are ledger entries too.
