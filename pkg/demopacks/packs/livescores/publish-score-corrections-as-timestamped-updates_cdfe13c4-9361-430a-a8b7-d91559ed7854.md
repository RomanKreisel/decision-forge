---
id: cdfe13c4-9361-430a-a8b7-d91559ed7854
status: accepted
supersededBy: ""
date: 2025-09-02
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
---

# Publish score corrections as timestamped updates

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A goal that disappears without explanation looks like a bug. Users screenshot the score and complain when it changes.

## Decision

When a correction arrives, keep the previous value in the event history and render a timestamped "corrected" marker on the match page for ten minutes. Do not silently rewrite the visible score.

## Consequences

### Positive

- Corrections are explainable
- Support has an audit trail

### Negative

- More state in the match view
- A correction can briefly confuse casual users
