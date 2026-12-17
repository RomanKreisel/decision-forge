---
id: 739242df-81d9-4184-a3ef-c5c59da00535
status: accepted
supersededBy: ""
date: 2025-02-22
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Define one attribute schema per category

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Free-form attributes made filters unreliable and product comparison impossible.

## Decision

Each leaf category declares required, optional, and facet attributes with types and units. Listings validate against the schema; new attributes need a schema change.

## Consequences

### Positive

- Comparable products and reliable facets

### Negative

- Schema changes are a cross-team workflow
