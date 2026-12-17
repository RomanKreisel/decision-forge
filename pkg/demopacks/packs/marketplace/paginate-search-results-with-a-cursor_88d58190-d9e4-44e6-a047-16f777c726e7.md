---
id: 88d58190-d9e4-44e6-a047-16f777c726e7
status: accepted
supersededBy: ""
date: 2025-06-04
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Paginate search results with a cursor

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Offset pagination duplicated and skipped results while the index changed under the user.

## Decision

Return an opaque cursor that encodes the ranking position and query, and reject deep pagination beyond a fixed limit. **Clients never construct cursors**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Offset pagination | Jump to any page | Duplicates and skips while the index changes |
| Keyset pagination on listing id | Simple and stable | Ignores ranking order |

## Consequences

### Positive

- Stable pagination under index changes

### Negative

- Cannot jump to an arbitrary page number

## Relations

- [Rank products with a Python ranking service](rank-products-with-a-python-ranking-service_b078dd80-a94f-4fe8-add5-a0d41f14b895.md) – Defines how search results are ranked.
