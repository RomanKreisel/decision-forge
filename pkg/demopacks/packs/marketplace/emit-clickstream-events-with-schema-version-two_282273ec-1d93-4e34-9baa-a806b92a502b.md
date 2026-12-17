---
id: 282273ec-1d93-4e34-9baa-a806b92a502b
status: accepted
supersededBy: ""
date: 2025-06-29
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Emit clickstream events with schema version two

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first clickstream lacked query ids and ranking positions, so experiment analysis could not attribute clicks to a ranking.

## Decision

Emit clickstream events with schema version two, including query id, experiment assignment, ranking position, and listing id. Version the schema and keep old events readable.

## Consequences

### Positive

- Ranking and experiments are measurable

### Negative

- A stricter event contract for every client

## Relations

- [Rank products with a Python ranking service](rank-products-with-a-python-ranking-service_b078dd80-a94f-4fe8-add5-a0d41f14b895.md) – Defines how search results are ranked.
- [Keep feature flags in env-driven JSON](keep-feature-flags-in-env-driven-json_77f85703-e28c-48e2-bf09-2be226722c15.md) – Defines how rollout and experiments are switched.
