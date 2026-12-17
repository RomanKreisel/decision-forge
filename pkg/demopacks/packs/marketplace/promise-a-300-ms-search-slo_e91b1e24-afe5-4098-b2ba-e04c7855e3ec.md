---
id: e91b1e24-afe5-4098-b2ba-e04c7855e3ec
status: accepted
supersededBy: ""
date: 2025-08-06
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Promise a 300 ms search SLO

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Buyers abandoned search pages that took longer than a second, and the ranking service added a new hop to the path.

## Decision

Publish a 300 ms `p95` SLO for search responses, measured at the edge, including ranking. Alert on the SLO and treat ranking timeouts as degradation, not errors.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A 500 ms SLO | More ranking headroom | A weaker product promise |
| Best-effort latency | No constraint | No way to tell whether search works |

## Consequences

### Positive

- Search performance has one shared target

### Negative

- Ranking complexity is bounded by the SLO

## Relations

- [Rank products with a Python ranking service](rank-products-with-a-python-ranking-service_b078dd80-a94f-4fe8-add5-a0d41f14b895.md) – Defines how search results are ranked.
