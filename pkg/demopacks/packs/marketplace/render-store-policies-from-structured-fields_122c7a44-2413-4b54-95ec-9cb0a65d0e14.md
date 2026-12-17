---
id: 122c7a44-2413-4b54-95ec-9cb0a65d0e14
status: accepted
supersededBy: ""
date: 2024-12-13
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Render store policies from structured fields

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Return and shipping policies were free text, so buyers could not compare sellers and disputes had no machine-readable terms.

## Decision

Store return window, shipping regions, and handling time as structured fields. Render the policy page from them and use the same fields in dispute handling.

## Consequences

### Positive

- Policies become comparable and enforceable

### Negative

- Less freedom for unusual seller policies
