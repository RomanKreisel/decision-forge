---
id: fb297e4d-c0e6-49b2-86b5-e3687c79790f
status: superseded
supersededBy: "screen-sanctions-and-adverse-media-with-a-vendor_e957d0ae-5989-4978-8cdc-c21a7346b9b1.md"
date: 2026-05-08
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Screen sanctions with a manual list

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Compliance asked for sanctions screening, and the first version checked a downloaded list before each payout.

## Decision

Check sellers and payees against a manually refreshed list before the first payout and after profile changes.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Vendor screening | Continuous and auditable | Per-screen cost |
| Screen through the payout provider | No extra vendor | Only covers payout recipients |

## Consequences

### Positive

- No vendor integration at launch

### Negative

- The list goes stale and matching is imprecise

## Relations

- [Screen sanctions and adverse media with a vendor](screen-sanctions-and-adverse-media-with-a-vendor_e957d0ae-5989-4978-8cdc-c21a7346b9b1.md) – Superseded by this decision.
- [Pay sellers weekly](pay-sellers-weekly_16fe60b5-cfdc-4606-a93a-e24a5f4734be.md) – Defines the payout schedule.
