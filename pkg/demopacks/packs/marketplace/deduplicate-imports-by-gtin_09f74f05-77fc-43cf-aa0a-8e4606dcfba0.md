---
id: 09f74f05-77fc-43cf-aa0a-8e4606dcfba0
status: accepted
supersededBy: ""
date: 2024-11-24
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Deduplicate imports by GTIN

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The same product arrived twice with different seller ids and split reviews and stock across listings.

## Decision

Use `GTIN` as the dedupe key within a seller account during import. Cross-seller duplicates remain separate listings; the catalog does not merge sellers.

## Consequences

### Positive

- Repeated imports update instead of duplicating

### Negative

- Sellers without GTIN fall back to SKU matching
