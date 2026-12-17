---
id: fb34c7c5-debe-44d0-90fe-3a58610e7f8e
status: accepted
supersededBy: ""
date: 2026-10-08
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Use canonical URLs for product pages

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Filter and tracking parameters created duplicate product URLs that competed in search results.

## Decision

Emit one canonical URL per product and category, strip tracking parameters from the canonical link, and redirect known duplicate patterns.

## Consequences

### Positive

- Search ranking concentrates on one URL

### Negative

- A redirect map to maintain
