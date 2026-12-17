---
id: b078dd80-a94f-4fe8-add5-a0d41f14b895
status: accepted
supersededBy: ""
date: 2025-05-03
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Rank products with a Python ranking service

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Offline scores could not react to the query or to inventory, and a stale ranking showed sold-out products near the top during flash events.

## Decision

Serve ranking from a Python service that scores candidates returned by `OpenSearch` using query, category, price, and availability features. Fall back to popularity when the service is unavailable.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Keep the nightly warehouse score | No online service | No reaction to query or stock |
| Rank inside the search query with SQL rules | One hop less | Rules become unmaintainable |

## Consequences

### Positive

- Ranking reacts to the query and stock
- Model changes do not require a marketplace deploy

### Negative

- A second runtime and a latency budget in the search path
- A fallback path that must stay correct

## Relations

- [Serve ranking features from a feature store](serve-ranking-features-from-a-feature-store_e0831e45-1435-47e0-8521-e42d8f25535f.md) – Online features feed this scoring service.
- [Run relevance experiments behind feature flags](run-relevance-experiments-behind-feature-flags_ead9bc64-eb42-4f26-86c0-efb9f96cb63d.md) – Experiments change the ranking used on this path.
