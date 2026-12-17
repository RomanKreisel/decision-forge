---
id: e0831e45-1435-47e0-8521-e42d8f25535f
status: accepted
supersededBy: ""
date: 2025-05-09
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Serve ranking features from a feature store

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Training and serving computed the same features differently, and a feature change silently shifted online ranking.

## Decision

Define ranking features once in the feature store and use the same definitions for training and online serving. Online features must be available within a strict latency budget.

## Consequences

### Positive

- Training and serving agree on features

### Negative

- Feature store operations and freshness monitoring

## Relations

- [Rank products with a Python ranking service](rank-products-with-a-python-ranking-service_b078dd80-a94f-4fe8-add5-a0d41f14b895.md) – Defines how search results are ranked.
