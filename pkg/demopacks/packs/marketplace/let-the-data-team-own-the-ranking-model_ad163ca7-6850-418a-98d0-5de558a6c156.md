---
id: ad163ca7-6850-418a-98d0-5de558a6c156
status: accepted
supersededBy: ""
date: 2025-04-14
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Let the data team own the ranking model

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Ranking rules were edited by backend engineers in SQL, so nobody could evaluate a change or explain a ranking.

## Decision

The data team owns ranking features, model changes, and evaluation. The marketplace exposes a ranking interface, not SQL ordering rules.

## Consequences

### Positive

- Ranking changes are measurable
- One owner for relevance quality

### Negative

- Ranking changes depend on the data team roadmap

## Relations

- [Rank products with a Python ranking service](rank-products-with-a-python-ranking-service_b078dd80-a94f-4fe8-add5-a0d41f14b895.md) – Defines how search results are ranked.
