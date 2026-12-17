---
id: 7069e726-e4f0-4dc8-b241-b8d2829a70f7
status: accepted
supersededBy: ""
date: 2025-06-19
decision-makers:
  - name: Cliff Allister McLane
    email: cliff.mclane@schnelle-raumverbände.example
    stance: agree
  - name: Kelly Grayson
    email: kelly.grayson@union.example
    stance: agree
---

# Distribute through Managed Google Play

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Devices are corporate-owned and enrolled in MDM. A public Play Store listing would expose an internal finance app and bypass installation control.

## Decision

Publish a private app to Managed Google Play and let MDM assign it to the field fleet. Keep the package id stable and version by store track.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Public Play Store listing | Simpler publishing | Exposes an internal finance app and bypasses MDM assignment |
| Direct APK distribution | No store dependency | No managed updates and a weaker security posture |

## Consequences

### Positive

- No public listing and no sideloading
- Updates are pushed by MDM policy

### Negative

- Every rollout depends on the MDM team
- Testing tracks require managed test devices
