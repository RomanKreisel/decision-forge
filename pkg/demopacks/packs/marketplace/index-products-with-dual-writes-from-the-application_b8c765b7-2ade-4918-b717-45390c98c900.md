---
id: b8c765b7-2ade-4918-b717-45390c98c900
status: superseded
supersededBy: "index-products-from-catalog-events_4fcb8b60-1ccd-4c40-81dd-74432c1ce0af.md"
date: 2025-07-25
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Index products with dual writes from the application

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first search integration wrote to `OpenSearch` from the same request that saved a listing.

## Decision

Write to the database and the index in the same request, and retry the index write on failure.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Index from catalog events | One writer and a replayable pipeline | Eventual consistency |
| Nightly full reindex | Simple recovery | Same-day changes are missing |

## Consequences

### Positive

- Search changes are visible immediately

### Negative

- A failed index write leaves the two stores inconsistent
- Request latency includes the index

## Relations

- [Index products from catalog events](index-products-from-catalog-events_4fcb8b60-1ccd-4c40-81dd-74432c1ce0af.md) – Superseded by this decision.
- [Adopt OpenSearch for product search](adopt-opensearch-for-product-search_449c721b-596d-49d5-a08e-df04710f7c4c.md) – Defines the search backend.
