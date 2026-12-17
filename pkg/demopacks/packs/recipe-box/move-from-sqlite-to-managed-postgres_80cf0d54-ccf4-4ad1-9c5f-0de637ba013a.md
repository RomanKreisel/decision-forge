---
id: 80cf0d54-ccf4-4ad1-9c5f-0de637ba013a
status: accepted
supersededBy: ""
date: 2025-01-04
decision-makers:
  - name: Leia Organa
    email: leia.organa@new-republic.example
    stance: agree
informed:
  - name: Jean-Luc Picard
    email: jean-luc.picard@united-federation-of-plants.example
notes: |
  Split-brain between local SQLite and managed Postgres was the main risk; migrations are the only supported schema path for both.
---

# Move from SQLite to managed Postgres

<!-- DEMO CONTENT (recipe-box): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

By January the planner writes on every page interaction and the nightly backup window became visible. Two family members editing the same week also hit SQLite database locks.

The schema and queries were written with portability in mind, so the migration is mostly operational.

## Decision

Move production to a managed Postgres instance in the same EU region. Keep SQLite for local development and tests, with the schema owned by migrations that run on both engines.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Stay on SQLite and shard by household | Cheapest storage | Application complexity for a problem Postgres already solves |

## Consequences

### Positive

- Concurrent edits no longer block each other
- Restores are point-in-time instead of nightly

### Negative

- A second production dependency and bill
- Two database engines in the test matrix

### Neutral

- The Laravel query layer needed no rewrite

## Example

```sql
CREATE INDEX CONCURRENTLY idx_plans_household_week
  ON meal_plans (household_id, week_start);
```

## Relations

- [Host in the EU on a single small VM](host-in-the-eu-on-a-single-small-vm_34b1385d-6a91-47fe-baff-c5b94d593940.md) – Sets the data residency rule this decision follows.
