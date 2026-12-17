---
id: 700c4f4e-3ec4-4c30-b2bb-b96b18599382
status: superseded
supersededBy: "move-from-sqlite-to-managed-postgres_80cf0d54-ccf4-4ad1-9c5f-0de637ba013a.md"
date: 2024-10-13
decision-makers:
  - name: Leia Organa
    email: leia.organa@new-republic.example
    stance: agree
  - name: Jean-Luc Picard
    email: jean-luc.picard@united-federation-of-plants.example
    stance: agree
---

# Use SQLite for the first release

<!-- DEMO CONTENT (recipe-box): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first release serves a few hundred households, mostly reads, on a single small VM. A managed Postgres instance costs more than the server itself before there is any revenue.

## Decision

Ship on SQLite in [WAL mode](https://sqlite.org/wal.html) with **nightly file backups** to object storage. Revisit when concurrent writes start to matter.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Managed Postgres | Real concurrency and point-in-time recovery | Monthly cost and a second service to operate |

## Consequences

### Positive

- No database service to operate
- Development and production use the same engine

### Negative

- Nightly backups lose up to a day of plans
- Schema migrations lock the whole database

## Example

```sql
PRAGMA journal_mode = WAL;
.backup '/var/backups/recipe-box.sqlite'
```

## Relations

- [Move from SQLite to managed Postgres](move-from-sqlite-to-managed-postgres_80cf0d54-ccf4-4ad1-9c5f-0de637ba013a.md) – Superseded by this decision.
- [Store recipe images in S3-compatible object storage](store-recipe-images-in-s3-compatible-object-storage_c51984a8-3f3a-4f2b-97f9-f500f984e9d1.md) – Defines where user images live.
