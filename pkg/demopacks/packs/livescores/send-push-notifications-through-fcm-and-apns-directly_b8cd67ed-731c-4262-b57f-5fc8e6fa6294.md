---
id: b8cd67ed-731c-4262-b57f-5fc8e6fa6294
status: accepted
supersededBy: ""
date: 2025-12-31
decision-makers:
  - name: Seven of Nine
    email: seven.of.nine@united-federation-of-plants.example
    stance: agree
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
---

# Send push notifications through FCM and APNs directly

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A notification aggregator would add per-message cost and another vendor in the critical path of a goal alert.

## Decision

Integrate FCM and APNs directly, keep the token registry in Postgres, and send from a dedicated worker so score ingest is never blocked by push latency.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Aggregator service | One API, less platform code | Per-message cost and an extra dependency |

## Consequences

### Positive

- Goal alerts do not pay per message
- Push retries stay inside the team boundary

### Negative

- Two SDKs and two credential rotations

## Relations

- [Make push alerts opt-in per match](make-push-alerts-opt-in-per-match_64eaf6e4-bfbd-46e4-997e-1d2070f08139.md) – Per-match settings feed the push worker.
