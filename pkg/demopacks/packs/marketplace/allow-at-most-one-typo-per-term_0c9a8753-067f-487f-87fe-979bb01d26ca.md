---
id: 0c9a8753-067f-487f-87fe-979bb01d26ca
status: accepted
supersededBy: ""
date: 2025-06-16
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Allow at most one typo per term

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Aggressive fuzzy matching returned unrelated products and hid exact matches.

## Decision

Allow edit distance one for terms longer than four characters and none for shorter terms. Exact matches always rank above fuzzy matches.

## Consequences

### Positive

- Fewer irrelevant results

### Negative

- Two typos in a query return nothing
