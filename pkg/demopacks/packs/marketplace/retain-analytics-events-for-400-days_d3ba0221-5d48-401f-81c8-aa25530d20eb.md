---
id: d3ba0221-5d48-401f-81c8-aa25530d20eb
status: accepted
supersededBy: ""
date: 2025-07-06
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Retain analytics events for 400 days

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Seasonal comparison needs more than a year of history, while the privacy notice promises bounded retention.

## Decision

Retain raw analytics events for 400 days and delete them automatically. Aggregates may live longer and must not be re-identifiable.

## Consequences

### Positive

- Year-over-year analysis without indefinite retention

### Negative

- Longer retention periods need a new decision
