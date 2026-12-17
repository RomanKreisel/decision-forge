---
id: c73e5b23-1d20-412d-8032-f5d93e846c0a
status: rejected
supersededBy: ""
date: 2026-10-03
decision-makers:
  - name: Kelly Grayson
    email: kelly.grayson@union.example
    stance: agree
  - name: Benjamin Sisko
    email: benjamin.sisko@united-federation-of-plants.example
    stance: agree
---

# Use Flutter so one codebase covers Android and iOS

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A stakeholder suggested Flutter to prepare for iOS and to reuse the UI across platforms. The corporate fleet is Android-only through 2028, and the hard parts of the app are camera, MDM, and background upload.

## Decision

**Do not adopt Flutter**. Keep the native Kotlin app and revisit only after an iOS fleet is approved and funded.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Flutter | Potential iOS reuse | Plugin gaps for MDM and CameraX, a second runtime, no current iOS demand |

## Consequences

### Positive

- No rewrite and no new runtime

### Negative

- An iOS app would still be a separate project if it ever happens

## Relations

- [Build the Android app with Kotlin and Jetpack Compose](build-the-android-app-with-kotlin-and-jetpack-compose_bbeed1f8-1221-4159-90d3-01e9445af474.md) – Keeps the native client instead of this option.
- [Ship an Android app only and no web UI](ship-an-android-app-only-and-no-web-ui_fd6e96ff-7754-4cc2-a707-762c4d8325c4.md) – iOS reuse was the only argument for Flutter.
