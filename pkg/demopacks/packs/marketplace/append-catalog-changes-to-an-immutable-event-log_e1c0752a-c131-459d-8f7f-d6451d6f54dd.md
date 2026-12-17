---
id: e1c0752a-c131-459d-8f7f-d6451d6f54dd
status: accepted
supersededBy: ""
date: 2025-01-27
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Append catalog changes to an immutable event log

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The catalog had no history, so reverting a bad bulk import required reconstructing data from backups.

## Decision

Append every catalog mutation as an immutable event with actor, timestamp, and correlation id. Current state is a projection maintained in the same transaction.

## Consequences

### Positive

- Bulk imports are reversible
- Search and analytics consume the same events

### Negative

- Event schema evolution needs discipline

## Relations

- [Index products from catalog events](index-products-from-catalog-events_4fcb8b60-1ccd-4c40-81dd-74432c1ce0af.md) – The index consumes this log through the broker.
- [Rebuild the search index from catalog events](rebuild-the-search-index-from-catalog-events_12099658-85b2-4718-a212-206992cba5eb.md) – A full rebuild replays the same log.
