---
id: d030961f-1fb5-47a9-b6a9-56b1e52e2215
status: accepted
supersededBy: ""
date: 2024-12-07
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Freeze payouts when a seller is suspended

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A suspended seller received a payout after the suspension because the batch job selected by balance only.

## Decision

Suspension immediately excludes the seller from payout batches and holds the balance. Releasing a hold requires trust-team approval with a reason code.

## Consequences

### Positive

- Suspension actually stops money movement

### Negative

- Legitimate sellers can be caught by a mistaken suspension

## Relations

- [Derive balances from the ledger](derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md) – Defines the money model this decision relies on.
- [Pay sellers weekly](pay-sellers-weekly_16fe60b5-cfdc-4606-a93a-e24a5f4734be.md) – Defines the payout schedule.
