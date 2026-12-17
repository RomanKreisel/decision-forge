---
id: cda5ffa3-bd74-4379-98fd-6b268f7341fb
status: accepted
supersededBy: ""
date: 2026-07-16
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# Use blue-green deploys with a five-minute bake

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A rolling deploy during a matchday briefly mixed versions and produced duplicate score frames.

## Decision

Deploy to an idle color, run smoke checks against live matches, then switch traffic and watch the SLO for five minutes before calling the deploy complete.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Rolling deploys | No duplicate capacity | Mixed versions during the rollout |
| Canary by traffic percentage | Smaller blast radius | More routing and analysis tooling |

## Consequences

### Positive

- No mixed-version window
- A bad deploy rolls back by switching colors

### Negative

- Deploys need twice the capacity for a few minutes

## Relations

- [Promise a two-second latency SLO](promise-a-two-second-latency-slo_3db28f69-ed44-4985-ab8b-2ec4801884e7.md) – The bake window watches the SLO.
