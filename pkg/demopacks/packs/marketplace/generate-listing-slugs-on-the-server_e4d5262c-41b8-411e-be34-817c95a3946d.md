---
id: e4d5262c-41b8-411e-be34-817c95a3946d
status: accepted
supersededBy: ""
date: 2024-11-05
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Generate listing slugs on the server

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Seller-supplied slugs produced duplicates, reserved words, and links that changed when a title changed.

## Decision

Generate slugs from the title plus a short id suffix, never accept a seller-supplied slug, and keep the slug stable across title edits so shared links keep working.

## Consequences

### Positive

- No slug collisions and stable links

### Negative

- A title change does not improve the slug
