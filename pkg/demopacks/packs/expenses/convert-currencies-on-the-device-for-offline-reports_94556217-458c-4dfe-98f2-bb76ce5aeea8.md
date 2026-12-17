---
id: 94556217-458c-4dfe-98f2-bb76ce5aeea8
status: proposed
supersededBy: ""
date: 2026-11-12
decision-makers:
  - name: Kelly Grayson
    email: kelly.grayson@union.example
    stance: agree
  - name: Nyota Uhura
    email: nyota.uhura@united-federation-of-plants.example
    stance: agree
---

# Convert currencies on the device for offline reports

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Field staff in border regions file reports while offline and currently cannot see the home-currency amount until the report syncs. Finance is concerned about rate accuracy and audit.

## Decision

Proposal: cache the daily ECB reference rates with the app and show a provisional conversion labeled as provisional. The backend re-converts with the posting-date rate on submission.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Server-side conversion only | One source of truth | No offline feedback for the employee |

## Consequences

### Positive

- Employees can sanity-check amounts before submitting

### Negative

- Provisional and posted amounts may differ

## Relations

- [Capture expenses offline first with Room and WorkManager](capture-expenses-offline-first-with-room-and-workmanager_7a643f81-56fc-4e20-a796-f922cc85e937.md) – Defines the offline capture model.
