---
id: 9b7cf55c-95b3-44c5-a459-d30330d00864
status: accepted
supersededBy: ""
date: 2024-10-30
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Limit the category tree to four levels

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Category depth grew organically and search filters became inconsistent below the third level.

## Decision

Allow at most four levels, require every listing to sit on a leaf category, and migrate existing deeper branches during the next catalog import.

## Consequences

### Positive

- Filters and breadcrumbs stay predictable

### Negative

- Some sellers must remap deep categories
