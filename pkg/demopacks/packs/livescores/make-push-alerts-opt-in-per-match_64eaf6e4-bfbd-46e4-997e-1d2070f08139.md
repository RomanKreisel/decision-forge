---
id: 64eaf6e4-bfbd-46e4-997e-1d2070f08139
status: accepted
supersededBy: ""
date: 2025-01-18
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
  - name: Seven of Nine
    email: seven.of.nine@united-federation-of-plants.example
    stance: agree
---

# Make push alerts opt-in per match

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Global alert settings produced notification fatigue in the prototype: users turned everything off after one noisy matchday.

## Decision

Let users follow individual matches and teams, with per-follow alert choices for kickoff, goals, and final score. **Never send marketing or league-wide pushes** through the match alert channel.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Global alerts with a mute switch | One setting to build | Notification fatigue drives uninstalls |
| Team-level follows only | Fewer settings | Users cannot follow a single match |

## Consequences

### Positive

- Fewer uninstalls from notification fatigue
- Per-match intent is measurable

### Negative

- More subscription state and per-device fan-out

## Relations

- [Send push notifications through FCM and APNs directly](send-push-notifications-through-fcm-and-apns-directly_b8cd67ed-731c-4262-b57f-5fc8e6fa6294.md) – Alerts are delivered through these providers.
- [Ship without user accounts in the first version](ship-without-user-accounts-in-the-first-version_884b3927-86ab-4ccb-aa89-32d8f46c637d.md) – Follows live on the device without an account.
