---
id: 64456c18-1da7-446d-928d-47f7d3ab2d1a
status: rejected
supersededBy: ""
date: 2025-08-19
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Build our own search engine

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A custom inverted index was proposed to avoid operating a search cluster and to control relevance code end to end.

## Decision

Do not build a search engine. `OpenSearch` covers analyzers, facets, and relevance tooling; a home-grown index would become an unbounded infrastructure project.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A managed search service | Less operations | Per-query cost |

## Consequences

### Positive

- The team ships catalog features instead of search internals

### Negative

- Some relevance ideas need OpenSearch workarounds

## Relations

- [Adopt OpenSearch for product search](adopt-opensearch-for-product-search_449c721b-596d-49d5-a08e-df04710f7c4c.md) – Defines the search backend.
- [Rank products with a Python ranking service](rank-products-with-a-python-ranking-service_b078dd80-a94f-4fe8-add5-a0d41f14b895.md) – Defines how search results are ranked.
