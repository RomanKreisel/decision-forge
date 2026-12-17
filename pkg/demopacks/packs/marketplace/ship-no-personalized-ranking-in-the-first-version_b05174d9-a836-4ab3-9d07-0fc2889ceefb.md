---
id: b05174d9-a836-4ab3-9d07-0fc2889ceefb
status: accepted
supersededBy: ""
date: 2025-05-22
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Ship no personalized ranking in the first version

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Personalization needs account history, consent, and an evaluation set the marketplace does not have at launch.

## Decision

Rank with query and catalog signals only. Revisit personalization after twelve months of clickstream data and an explicit consent story.

## Consequences

### Positive

- No cross-device profile before consent exists

### Negative

- Repeat buyers get generic results

## Relations

- [Rank products with a Python ranking service](rank-products-with-a-python-ranking-service_b078dd80-a94f-4fe8-add5-a0d41f14b895.md) – Defines how search results are ranked.
