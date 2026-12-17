---
id: 740cfb1d-8825-42db-a259-b12527c29cb8
status: accepted
supersededBy: ""
date: 2026-06-09
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Delete accounts while retaining legally required records

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Deleting an account removed orders that tax law requires the marketplace to keep for ten years.

## Decision

An account deletion anonymizes profile data and removes access, while orders, invoices, and ledger entries stay under a legal retention flag with personal fields minimized.

## Consequences

### Positive

- Deletion requests and legal retention both hold

### Negative

- Two retention concepts in the data model

## Relations

- [Derive balances from the ledger](derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md) – Defines the money model this decision relies on.
- [Buy a tax engine instead of building one](buy-a-tax-engine-instead-of-building-one_752ad95b-68eb-4bc1-8f5d-3f1c3259aa0f.md) – Defines how tax is calculated.
