---
id: 738cf343-a08a-4c0b-a13f-19b3b4c87bf1
status: proposed
supersededBy: ""
date: 2026-03-18
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Settle payouts in EUR as well as USD

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

European sellers receive USD and pay conversion fees twice: once at payout and once at their bank.

## Decision

Proposal: settle in EUR for sellers with a European bank account, using the same weekly batch and the same ledger. Compare fee savings and provider support before enabling it.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Settle in USD only | One reconciliation path | European sellers pay conversion twice |
| Settle in each seller local currency | Best seller experience | Many settlement paths and FX rules |

## Consequences

### Positive

- Lower conversion cost for European sellers

### Negative

- Two settlement currencies and two reconciliation paths

## Relations

- [Derive balances from the ledger](derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md) – Defines the money model this decision relies on.
- [Pay sellers weekly](pay-sellers-weekly_16fe60b5-cfdc-4606-a93a-e24a5f4734be.md) – Defines the payout schedule.
