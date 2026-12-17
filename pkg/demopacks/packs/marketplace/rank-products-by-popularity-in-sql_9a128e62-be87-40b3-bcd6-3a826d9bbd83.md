---
id: 9a128e62-be87-40b3-bcd6-3a826d9bbd83
status: superseded
supersededBy: "rank-products-with-a-nightly-warehouse-job_7051bf0b-2777-41b8-bad6-92274cd24309.md"
date: 2025-04-20
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Rank products by popularity in SQL

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first search ordered by a simple sales counter because relevance tuning had no owner.

## Decision

Order search results by a popularity score stored on the listing and refreshed nightly.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A nightly warehouse score | Category context | A day of lag |
| No ranking at all | Neutral ordering | Poor search quality |

## Consequences

### Positive

- Trivial to implement and explain

### Negative

- Ignores query intent and freshness

## Relations

- [Rank products with a nightly warehouse job](rank-products-with-a-nightly-warehouse-job_7051bf0b-2777-41b8-bad6-92274cd24309.md) – Superseded by this decision.
- [Rank products with a Python ranking service](rank-products-with-a-python-ranking-service_b078dd80-a94f-4fe8-add5-a0d41f14b895.md) – Defines how search results are ranked.
