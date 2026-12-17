---
id: 1dcb6054-85de-4073-a867-a8e2502910a3
status: accepted
supersededBy: ""
date: 2025-07-18
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Export nightly Parquet files to the warehouse

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Analysts queried the production replica directly and competed with buyer traffic.

## Decision

Export curated tables as Parquet to the warehouse every night, with a documented schema and freshness timestamp. Analysts do not connect to production.

## Consequences

### Positive

- Analytics load leaves production
- One schema for analysis

### Negative

- A nightly job and schema drift to manage
