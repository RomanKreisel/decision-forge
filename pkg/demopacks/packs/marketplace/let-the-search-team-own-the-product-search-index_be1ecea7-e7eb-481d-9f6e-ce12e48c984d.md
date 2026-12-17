---
id: be1ecea7-e7eb-481d-9f6e-ce12e48c984d
status: accepted
supersededBy: ""
date: 2025-03-25
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Let the search team own the product search index

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The index was owned by whoever changed the mapping last, which led to incompatible analyzers between environments.

## Decision

The search team owns index mappings, analyzers, and rebuild tooling. Catalog teams emit events; they do not write to the index directly.

## Consequences

### Positive

- One owner for mappings and relevance
- No cross-team writes to the index

### Negative

- Index changes need coordination with catalog teams

## Relations

- [Adopt OpenSearch for product search](adopt-opensearch-for-product-search_449c721b-596d-49d5-a08e-df04710f7c4c.md) – Defines the search backend.
- [Use Mapperly for DTO mapping](use-mapperly-for-dto-mapping_109fbf6e-a30b-480b-a0e7-9b89cf183576.md) – Defines the mapping approach.
