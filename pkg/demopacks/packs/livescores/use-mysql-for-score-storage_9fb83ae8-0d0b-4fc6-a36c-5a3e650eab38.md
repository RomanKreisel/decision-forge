---
id: 9fb83ae8-0d0b-4fc6-a36c-5a3e650eab38
status: superseded
supersededBy: "move-score-storage-to-postgres_99095a31-fa9e-45b0-9d0b-3d8f5720f1d8.md"
date: 2025-05-19
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
---

# Use MySQL for score storage

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first prototype reused the team MySQL instance because it already existed.

## Decision

Store matches, events, and current scores in MySQL and read them directly from the API.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Postgres | Better JSON, partitioning, and replication | A migration project |
| A time-series database | Efficient append-heavy storage | A second query language and operational model |

## Consequences

### Positive

- No new database to operate

### Negative

- JSON handling for event payloads is awkward
- Partitioning and logical replication are limited

## Relations

- [Move score storage to Postgres](move-score-storage-to-postgres_99095a31-fa9e-45b0-9d0b-3d8f5720f1d8.md) – Superseded by this decision.
