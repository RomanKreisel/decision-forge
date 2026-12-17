---
id: b68ae503-fb22-4455-8a3b-33bc5dee9422
status: accepted
supersededBy: ""
date: 2025-07-28
decision-makers:
  - name: Han Solo
    email: han.solo@new-republic.example
    stance: agree
  - name: Cliff Allister McLane
    email: cliff.mclane@schnelle-raumverbände.example
    stance: agree
---

# Use Postgres with Flyway migrations

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The data is relational: employees, trips, receipts, approval steps, and cost centers. The platform team already operates Postgres with point-in-time recovery.

## Decision

Use Postgres as the only system of record and `Flyway` for every schema change. No ORM schema generation; migrations are reviewed like code.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| SQL Server with EF migrations | Familiar Microsoft tooling | Licensing cost and no existing operations runbook |
| Postgres with schema managed by the ORM | No separate migration tool | Implicit schema changes that are hard to review |

## Consequences

### Positive

- Point-in-time recovery and familiar backup tooling
- Schema history is explicit

### Negative

- Every schema change needs a forward migration

## Relations

- [Store receipt images in object storage with immutable retention](store-receipt-images-in-object-storage-with-immutable-retention_7b33a746-cba0-4ad1-9389-2814a8382a23.md) – Image keys and hashes live in this database.
