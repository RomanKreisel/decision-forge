---
id: e8652e36-f125-4db0-9fc0-27d469e4adbb
status: accepted
supersededBy: ""
date: 2025-09-05
decision-makers:
  - name: Han Solo
    email: han.solo@new-republic.example
    stance: agree
  - name: Kelly Grayson
    email: kelly.grayson@union.example
    stance: agree
---

# Treat OpenAPI as the contract and generate the Kotlin client

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Backend and app are developed by different people, and a field app cannot be updated on the same schedule as the API.

## Decision

Publish an `OpenAPI` document from the backend build, generate the Kotlin client from it, and fail CI when the generated client differs from the committed one. Version the API in the path.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Hand-written client | Full control | Drifts silently and duplicates model knowledge |
| Shared serialization library | No codegen step | Couples app releases to backend refactors |

## Consequences

### Positive

- Breaking changes surface at build time
- The contract is reviewable before implementation

### Negative

- Generated code is noisy in reviews
- Codegen must support the app toolchain

## Relations

- [Build the Android app with Kotlin and Jetpack Compose](build-the-android-app-with-kotlin-and-jetpack-compose_bbeed1f8-1221-4159-90d3-01e9445af474.md) – Defines the client stack.
