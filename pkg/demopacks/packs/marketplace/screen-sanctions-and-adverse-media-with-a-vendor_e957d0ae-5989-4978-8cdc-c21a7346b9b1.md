---
id: e957d0ae-5989-4978-8cdc-c21a7346b9b1
status: accepted
supersededBy: ""
date: 2026-05-14
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Screen sanctions and adverse media with a vendor

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A regulator asked for continuous screening and evidence of the matching process, which a downloaded list could not provide.

## Decision

Use a screening vendor for sanctions, politically exposed persons, and adverse media, with a documented review process for matches and a retained decision per seller.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A manually refreshed sanctions list | No vendor | Stale data and no evidence trail |
| Screen only at payout | Less coverage | Sellers can list before screening |

## Consequences

### Positive

- Continuous screening with an audit trail

### Negative

- Per-screen cost and false-positive review work
