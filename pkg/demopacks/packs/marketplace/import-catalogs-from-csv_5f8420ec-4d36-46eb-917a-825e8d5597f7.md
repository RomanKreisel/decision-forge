---
id: 5f8420ec-4d36-46eb-917a-825e8d5597f7
status: accepted
supersededBy: ""
date: 2024-11-18
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Import catalogs from CSV

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Large sellers maintain their catalog in spreadsheets and asked for a bulk path before the API was ready.

## Decision

Support CSV import with a fixed column set, a dry-run validation report, and a per-row error list. Imports run as a background job and never partially apply without reporting.

## Consequences

### Positive

- Large sellers onboard without an integration project

### Negative

- CSV format compatibility becomes a contract
