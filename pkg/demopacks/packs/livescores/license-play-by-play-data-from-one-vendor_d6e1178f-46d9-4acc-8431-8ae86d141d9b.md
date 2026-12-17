---
id: d6e1178f-46d9-4acc-8431-8ae86d141d9b
status: accepted
supersededBy: ""
date: 2024-11-19
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# License play-by-play data from one vendor

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Collecting scores reliably requires rights and a data pipeline for dozens of leagues. Building that is a different company; buying it is a line item.

## Decision

Buy play-by-play and score data from one vendor with an EU redistribution clause. **Keep the vendor behind an internal event schema** so a second vendor can be added without touching clients.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Two vendors from day one | Redundancy | Double cost and a reconciliation layer before revenue |

## Consequences

### Positive

- Coverage of dozens of leagues without rights work

### Negative

- The vendor controls price and delivery quality

## Relations

- [Normalize vendor events into one internal schema](normalize-vendor-events-into-one-internal-schema_c38153de-2b0e-48b6-8f90-4795537a01c4.md) – The vendor payload is translated here.
- [Use vendor push as primary with a polling fallback](use-vendor-push-as-primary-with-a-polling-fallback_293d7f3c-9c92-4d74-9730-4d7079c54f6e.md) – The same contract feeds every transport.
