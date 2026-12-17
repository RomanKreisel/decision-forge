---
id: 884b3927-86ab-4ccb-aa89-32d8f46c637d
status: accepted
supersededBy: ""
date: 2025-02-02
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
  - name: Seven of Nine
    email: seven.of.nine@united-federation-of-plants.example
    stance: agree
---

# Ship without user accounts in the first version

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Accounts add onboarding friction, password support, and privacy obligations. The first version only needs follows and alert preferences.

## Decision

Store follows and alert preferences locally on the device and register push tokens anonymously. Introduce accounts only when cross-device sync or personalization is funded.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Accounts at launch | Cross-device sync | Onboarding, recovery, and support cost before retention is proven |

## Consequences

### Positive

- No account system to build or secure
- GDPR surface stays small

### Negative

- Losing a device loses every follow
- No way to email or re-engage users

## Relations

- [Make push alerts opt-in per match](make-push-alerts-opt-in-per-match_64eaf6e4-bfbd-46e4-997e-1d2070f08139.md) – Device-local follows drive the alert settings.
