---
id: 35c4e0d8-1a34-4496-b675-4366acdc2973
status: accepted
supersededBy: ""
date: 2025-06-18
decision-makers:
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# Partition the scores table by match date

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Retention deletes by match date were scanning the whole table and blocking autovacuum. Old matches are read rarely but must stay queryable for a season.

## Decision

Partition events and scores by match date with monthly partitions. Drop or archive partitions older than the retention window instead of deleting rows.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Delete old rows with a nightly job | No partition management | Deletes scan the table and block autovacuum |
| Archive to object storage only | Cheap long-term storage | Historical queries leave the database |

## Consequences

### Positive

- Retention is a partition drop
- Recent-match queries touch one partition

### Negative

- Partition creation must run ahead of time
- Cross-season queries need explicit ranges
