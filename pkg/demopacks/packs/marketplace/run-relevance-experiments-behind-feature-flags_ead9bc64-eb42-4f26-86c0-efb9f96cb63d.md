---
id: ead9bc64-eb42-4f26-86c0-efb9f96cb63d
status: accepted
supersededBy: ""
date: 2025-05-16
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Run relevance experiments behind feature flags

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Ranking changes were evaluated by opinion, and a rollback required a deploy.

## Decision

Assign users to ranking experiments at the edge, log the assignment with the query, and keep the ability to disable an experiment without a deploy.

## Consequences

### Positive

- Ranking changes are measured
- A bad experiment is one flag away from rollback

### Negative

- Experiment assignment and analysis tooling

## Relations

- [Rank products with a Python ranking service](rank-products-with-a-python-ranking-service_b078dd80-a94f-4fe8-add5-a0d41f14b895.md) – Defines how search results are ranked.
- [Keep feature flags in env-driven JSON](keep-feature-flags-in-env-driven-json_77f85703-e28c-48e2-bf09-2be226722c15.md) – Defines how rollout and experiments are switched.
