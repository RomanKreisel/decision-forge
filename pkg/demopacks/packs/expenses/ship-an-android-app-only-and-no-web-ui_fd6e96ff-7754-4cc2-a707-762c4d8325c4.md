---
id: fd6e96ff-7754-4cc2-a707-762c4d8325c4
status: accepted
supersededBy: ""
date: 2025-01-13
decision-makers:
  - name: Benjamin Sisko
    email: benjamin.sisko@united-federation-of-plants.example
    stance: agree
informed:
  - name: Han Solo
    email: han.solo@new-republic.example
notes: |
  This is a product-scope decision, not a statement that a web UI is technically undesirable.
---

# Ship an Android app only and no web UI

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The pilot group is 4,200 field technicians who photograph receipts in vans and warehouses. They already carry a managed Android phone; almost none of them open a laptop during a shift.

A web UI was the default assumption until finance reported that the existing intranet form is used by 6% of the field staff and by most of the office staff who do not own the expense process.

## Decision

Build the employee experience as an **Android app only**. Do not ship a web UI in v1. Office staff continue to use the existing SAP transaction for corrections; a web view for approvers is explicitly out of scope.

Revisit the decision only if approver volume or a second device fleet makes the app insufficient.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Web app only | One codebase, no store distribution | No camera flow, no offline capture, poor field adoption |
| Android plus a small approver web UI | Covers both personas | Doubles the UI surface before the employee flow is validated |
| Cross-platform framework | One codebase for iOS later | The fleet is Android-only and the team knows Kotlin |

## Consequences

### Positive

- One UI to design, test, and support
- Camera, offline storage, and MDM integration are native

### Negative

- Approvers must use SAP or a desktop
- A future iOS fleet needs a second app

### Neutral

- The API is designed so a web client could be added later

## Relations

- [Build the Android app with Kotlin and Jetpack Compose](build-the-android-app-with-kotlin-and-jetpack-compose_bbeed1f8-1221-4159-90d3-01e9445af474.md) – The single client is built with this stack.
- [Distribute through Managed Google Play](distribute-through-managed-google-play_7069e726-e4f0-4dc8-b241-b8d2829a70f7.md) – Distribution follows from the Android-only scope.
