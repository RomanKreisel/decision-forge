---
id: 7c41a3dc-8865-41ab-83de-7326a339354e
status: accepted
supersededBy: ""
date: 2026-03-05
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Reconcile the ledger nightly

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Provider settlements and the internal ledger were compared only when a seller complained.

## Decision

Reconcile provider settlements against ledger entries every night, classify every difference, and alert on unexplained gaps before the weekly payout batch.

## Consequences

### Positive

- Differences surface before payouts

### Negative

- A reconciliation report and an owner for exceptions

## Relations

- [Derive balances from the ledger](derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md) – Defines the money model this decision relies on.
- [Pay sellers weekly](pay-sellers-weekly_16fe60b5-cfdc-4606-a93a-e24a5f4734be.md) – Defines the payout schedule.
