---
id: d7d9bbd1-aca8-4e1d-be79-5dc8d084cf74
status: accepted
supersededBy: ""
date: 2026-07-04
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Grant least-privilege access to production data

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Every engineer had read access to the production database, and a copied table ended up in an analytics notebook.

## Decision

Grant production data access by named role and time-bound approval. Analytics and support use the warehouse or redacted views, never the primary database.

## Consequences

### Positive

- Production data access is attributable

### Negative

- Investigations take an approval step
