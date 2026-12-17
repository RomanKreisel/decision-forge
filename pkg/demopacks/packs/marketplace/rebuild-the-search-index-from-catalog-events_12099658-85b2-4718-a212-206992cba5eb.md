---
id: 12099658-85b2-4718-a212-206992cba5eb
status: accepted
supersededBy: ""
date: 2025-02-02
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Rebuild the search index from catalog events

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Search was rebuilt by crawling the database every night, which took hours and missed same-day changes.

## Decision

Consume catalog events to update the search index incrementally, and keep a full rebuild path for mapping changes. The database remains the source of truth.

## Consequences

### Positive

- Search reflects same-day changes
- A rebuild is a recovery tool, not the normal path

### Negative

- Consumer lag becomes visible in search

## Relations

- [Adopt OpenSearch for product search](adopt-opensearch-for-product-search_449c721b-596d-49d5-a08e-df04710f7c4c.md) – Defines the search backend.
- [Use Mapperly for DTO mapping](use-mapperly-for-dto-mapping_109fbf6e-a30b-480b-a0e7-9b89cf183576.md) – Defines the mapping approach.
