---
id: 449c721b-596d-49d5-a08e-df04710f7c4c
status: accepted
supersededBy: ""
date: 2025-04-07
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Adopt OpenSearch for product search

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Full-text search could not express relevance boosts, synonyms, or per-category analyzers, and query latency grew with catalog size.

## Decision

Move product search to [OpenSearch](https://opensearch.org/) with one index per locale, analyzers owned by the search team, and an event-driven index pipeline. **The database remains the source of truth**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Stay on SQL Server full-text | No new service | No relevance controls or analyzers |
| A managed search service | Less operations | Per-query cost and less control |

## Consequences

### Positive

- Relevance tuning and facets become possible
- Search load leaves the transactional database

### Negative

- A search cluster to operate and rebuild

## Relations

- [Rank products with a Python ranking service](rank-products-with-a-python-ranking-service_b078dd80-a94f-4fe8-add5-a0d41f14b895.md) – Ranking reorders the candidates OpenSearch returns.
- [Paginate search results with a cursor](paginate-search-results-with-a-cursor_88d58190-d9e4-44e6-a047-16f777c726e7.md) – Cursors encode a position in the ranked result set.
