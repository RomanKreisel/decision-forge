---
id: bbeed1f8-1221-4159-90d3-01e9445af474
status: accepted
supersededBy: ""
date: 2025-04-01
decision-makers:
  - name: Kelly Grayson
    email: kelly.grayson@union.example
    stance: agree
  - name: Han Solo
    email: han.solo@new-republic.example
    stance: agree
---

# Build the Android app with Kotlin and Jetpack Compose

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The managed device fleet is Android 11 or newer. The app is a small number of forms plus a camera flow, and the team has Compose experience.

## Decision

Use Kotlin with `Jetpack Compose`, Room for local state, `WorkManager` for uploads, and CameraX for receipt capture. Target the managed device minimum, not the newest API level.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| XML views | More familiar to two team members | Slower iteration for the receipt list and form states |
| Flutter | Could cover iOS later | Adds a runtime and plugin surface for a single-platform app |

## Consequences

### Positive

- Declarative forms reduce boilerplate
- Camera and offline state are straightforward

### Negative

- Compose tooling is another upgrade path to manage

## Relations

- [Scan receipts on the device with ML Kit instead of cloud OCR](scan-receipts-on-the-device-with-ml-kit-instead-of-cloud-ocr_92f2e89b-3395-4d38-8fc0-7d97bc1bd294.md) – Camera capture feeds the OCR flow.
- [Capture expenses offline first with Room and WorkManager](capture-expenses-offline-first-with-room-and-workmanager_7a643f81-56fc-4e20-a796-f922cc85e937.md) – Compose screens read from the offline store.
