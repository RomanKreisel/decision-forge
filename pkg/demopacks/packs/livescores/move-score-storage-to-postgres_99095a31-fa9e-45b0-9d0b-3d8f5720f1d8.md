---
id: 99095a31-fa9e-45b0-9d0b-3d8f5720f1d8
status: superseded
supersededBy: "partition-the-scores-table-by-match-date_35c4e0d8-1a34-4496-b675-4366acdc2973.md"
date: 2025-06-03
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
---

# Move score storage to Postgres

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The event table reached a billion rows, and the team needed better JSON indexing, partitioning, and logical replication.

## Decision

Migrate matches and events to Postgres, keep `Redis` for fan-out only, and use logical replication for the read path.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Stay on MySQL | No migration | Weak JSON and partitioning for the event volume |

## Consequences

### Positive

- Event queries and retention jobs are simpler

### Negative

- A live migration with a dual-write window

## Relations

- [Partition the scores table by match date](partition-the-scores-table-by-match-date_35c4e0d8-1a34-4496-b675-4366acdc2973.md) – Superseded by this decision.
- [Use MySQL for score storage](use-mysql-for-score-storage_9fb83ae8-0d0b-4fc6-a36c-5a3e650eab38.md) – Replaces MySQL.
- [Fan out score updates through Redis pub/sub](fan-out-score-updates-through-redis-pub-sub_1f499c31-9464-40c6-a5ce-4a48aca54667.md) – Defines how updates reach each instance.
