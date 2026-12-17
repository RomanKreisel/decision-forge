---
id: 7051bf0b-2777-41b8-bad6-92274cd24309
status: superseded
supersededBy: "rank-products-with-a-python-ranking-service_b078dd80-a94f-4fe8-add5-a0d41f14b895.md"
date: 2025-04-26
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Rank products with a nightly warehouse job

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Popularity ordering missed category context and seasonal demand, and the nightly score was the first step toward learned ranking.

## Decision

Compute per-category popularity scores in the warehouse and load them into the search index every night.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| An online ranking service | Reacts to query and stock | A new runtime in the search path |
| Ranking rules in the search query | No batch job | Rules become unmaintainable |

## Consequences

### Positive

- Category-aware ordering

### Negative

- A full day of lag and no query context

## Relations

- [Rank products with a Python ranking service](rank-products-with-a-python-ranking-service_b078dd80-a94f-4fe8-add5-a0d41f14b895.md) – Superseded by this decision.
- [Adopt OpenSearch for product search](adopt-opensearch-for-product-search_449c721b-596d-49d5-a08e-df04710f7c4c.md) – Defines the search backend.
