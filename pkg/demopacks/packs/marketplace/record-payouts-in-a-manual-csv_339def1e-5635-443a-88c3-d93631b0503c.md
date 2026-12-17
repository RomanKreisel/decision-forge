---
id: 339def1e-5635-443a-88c3-d93631b0503c
status: deprecated
supersededBy: ""
date: 2026-03-12
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Record payouts in a manual CSV

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Finance executed the first payouts from a CSV exported by the marketplace and uploaded to the bank portal.

## Decision

Keep the CSV export for the legacy bank process and stop adding new sellers to it. New sellers use the payout provider integration.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Integrate the payout provider | No manual step | An integration and reconciliation project |
| A bank API integration | Automated transfers | Bank-specific onboarding |

## Consequences

### Positive

- The existing bank process keeps working during the transition

### Negative

- A manual step that can be mis-edited

## Relations

- [Pay sellers weekly](pay-sellers-weekly_16fe60b5-cfdc-4606-a93a-e24a5f4734be.md) – Defines the payout schedule.
