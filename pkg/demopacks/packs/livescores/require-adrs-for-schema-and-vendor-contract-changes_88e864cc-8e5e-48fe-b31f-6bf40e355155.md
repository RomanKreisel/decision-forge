---
id: 88e864cc-8e5e-48fe-b31f-6bf40e355155
status: accepted
supersededBy: ""
date: 2026-09-14
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
---

# Require ADRs for schema and vendor contract changes

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A schema change once broke the partner widget, and a vendor contract change silently removed a league for two days. Neither had a written decision.

## Decision

Require an accepted ADR before changing the internal event schema, a vendor contract, or a public API. Small bug fixes and cosmetic changes do not need one.

## Consequences

### Positive

- Cross-team consequences get written down before the change

### Negative

- An extra step for changes that affect multiple teams
