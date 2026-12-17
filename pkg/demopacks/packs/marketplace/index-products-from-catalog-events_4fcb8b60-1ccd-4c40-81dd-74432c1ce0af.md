---
id: 4fcb8b60-1ccd-4c40-81dd-74432c1ce0af
status: accepted
supersededBy: ""
date: 2025-07-31
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Index products from catalog events

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Dual writes drifted whenever the index call failed after the database commit, and a nightly repair job kept finding mismatches.

## Decision

Project the search index from catalog events only. The indexer is idempotent, tracks offsets, and can rebuild the whole index from the event log.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Dual writes from the application | Immediate visibility | The stores drift on partial failure |
| Nightly full reindex | Simple recovery | Same-day changes are missing |

## Consequences

### Positive

- One writer per store and a replayable pipeline

### Negative

- Search changes lag by the event pipeline

## Relations

- [Adopt OpenSearch for product search](adopt-opensearch-for-product-search_449c721b-596d-49d5-a08e-df04710f7c4c.md) – Defines the search backend.
