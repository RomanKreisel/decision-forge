---
id: e495f824-dadd-4a06-b6b5-d762c7d48685
status: accepted
supersededBy: ""
date: 2025-08-17
decision-makers:
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# Treat vendor corrections as new events

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The vendor sometimes corrects a scorer, a minute, or a score after the fact. Overwriting the previous row erased the history users had already seen.

## Decision

Ingest corrections as new events with a correction flag and a reference to the corrected event. Clients render the latest state and show a short correction notice.

## Consequences

### Positive

- The history matches what users saw
- Corrections are auditable

### Negative

- Every client must understand correction events

## Relations

- [Publish score corrections as timestamped updates](publish-score-corrections-as-timestamped-updates_cdfe13c4-9361-430a-a8b7-d91559ed7854.md) – Defines how corrections are presented.
