---
id: c64c12b6-a475-4706-ac85-20572160a685
status: accepted
supersededBy: ""
date: 2026-06-03
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Expose a GDPR data export endpoint

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Data requests arrived by email and were assembled by hand from five systems.

## Decision

Provide an authenticated export of the requester personal data with a machine-readable manifest and a download expiry. Keep a record that the export was produced, not its contents.

## Consequences

### Positive

- Requests are handled consistently

### Negative

- Every new personal data store must join the export

## Relations

- [Delete accounts while retaining legally required records](delete-accounts-while-retaining-legally-required-records_740cfb1d-8825-42db-a259-b12527c29cb8.md) – Export and deletion share the same retention rules.
- [Exclude personal data from analytics events](exclude-personal-data-from-analytics-events_69920a8d-5775-4657-a186-609d8fcc802c.md) – Both reduce personal data spread.
