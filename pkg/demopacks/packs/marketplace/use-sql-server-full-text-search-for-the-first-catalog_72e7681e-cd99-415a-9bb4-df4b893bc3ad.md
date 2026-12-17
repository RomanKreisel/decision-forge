---
id: 72e7681e-cd99-415a-9bb4-df4b893bc3ad
status: superseded
supersededBy: "adopt-opensearch-for-product-search_449c721b-596d-49d5-a08e-df04710f7c4c.md"
date: 2025-04-01
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Use SQL Server full-text search for the first catalog

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first catalog had fewer than fifty thousand listings and the database already existed.

## Decision

Use SQL Server full-text indexes for title and description search and keep facets in ordinary indexed columns.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Adopt OpenSearch immediately | Relevance tooling from day one | A cluster before the catalog needs it |
| Application-side scanning | No index | Unusable beyond a few thousand listings |

## Consequences

### Positive

- No new search service

### Negative

- Poor ranking controls and no relevance tooling

## Relations

- [Adopt OpenSearch for product search](adopt-opensearch-for-product-search_449c721b-596d-49d5-a08e-df04710f7c4c.md) – Superseded by this decision.
