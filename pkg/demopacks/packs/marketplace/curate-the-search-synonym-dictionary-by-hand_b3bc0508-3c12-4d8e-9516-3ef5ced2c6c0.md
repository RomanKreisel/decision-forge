---
id: b3bc0508-3c12-4d8e-9516-3ef5ced2c6c0
status: accepted
supersededBy: ""
date: 2025-06-10
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Curate the search synonym dictionary by hand

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Sellers and buyers use different words for the same product, and automatic synonym mining produced unsafe matches.

## Decision

Maintain a reviewed synonym list per locale, owned by the search team, with a maximum of ten terms per group. No automatic expansion in production.

## Consequences

### Positive

- Predictable synonym behavior

### Negative

- A manual review queue for language changes
