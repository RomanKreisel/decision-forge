---
id: 1ed340c2-0eb8-4582-ab7b-da3b5367c46c
status: accepted
supersededBy: ""
date: 2026-02-01
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Hold payouts for new sellers

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

New accounts were the main fraud vector: list, sell, and disappear before a dispute could be raised.

## Decision

Hold payouts for the first thirty days or until the first ten successful orders, whichever is later. **Show the hold on the dashboard before the first sale**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Pay immediately | Best seller experience | Fraud losses land on the marketplace |
| Payout insurance | No seller wait | Premium cost and claim exclusions |

## Consequences

### Positive

- Fraud losses are bounded on new accounts

### Negative

- Legitimate new sellers wait for their money

## Relations

- [Pay sellers weekly](pay-sellers-weekly_16fe60b5-cfdc-4606-a93a-e24a5f4734be.md) – Defines the payout schedule.
- [Score fraud with a vendor in the first version](score-fraud-with-a-vendor-in-the-first-version_81ca095a-7714-415e-a8a5-ca9b483135e0.md) – Defines the fraud scoring path.
