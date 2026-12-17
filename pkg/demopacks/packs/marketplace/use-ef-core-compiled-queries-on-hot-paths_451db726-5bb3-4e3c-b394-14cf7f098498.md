---
id: 451db726-5bb3-4e3c-b394-14cf7f098498
status: accepted
supersededBy: ""
date: 2024-04-21
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Use EF Core compiled queries on hot paths

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Product pages and order lookups spent measurable time compiling the same LINQ queries under load.

## Decision

Use compiled queries for the read paths that run per request, and keep ordinary LINQ for admin and reporting queries. Measure before adding a compiled query.

## Consequences

### Positive

- Lower per-request query compilation cost

### Negative

- Compiled queries are less composable and harder to change
