---
id: 079dd664-5c33-4129-b084-82abfdbf9b08
status: deprecated
supersededBy: ""
date: 2026-02-15
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
  - name: Seven of Nine
    email: seven.of.nine@united-federation-of-plants.example
    stance: agree
---

# Send email digests of final scores

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Before push was reliable, a nightly email digest was the only way to bring users back after a matchday.

## Decision

Keep the digest running for existing subscribers but stop promoting it, because per-match push covers the same need with better timing. Remove it when the subscriber count falls below the support cost.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Push notifications only | Better timing and lower cost | Users without push lose the recap |
| A weekly digest instead of nightly | Less mail volume | Still outside the moment users care about |

## Consequences

### Positive

- A fallback channel remains for users without push

### Negative

- A scheduled job and an email template to maintain for a shrinking audience

## Relations

- [Make push alerts opt-in per match](make-push-alerts-opt-in-per-match_64eaf6e4-bfbd-46e4-997e-1d2070f08139.md) – Push replaced the digest as the primary channel.
