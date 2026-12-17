---
id: 129a1e0a-d72e-4cc9-a68a-5e48b124a82c
status: accepted
supersededBy: ""
date: 2025-11-01
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
---

# Keep per-match subscribers in each instance memory

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The fan-out layer needs to know which connection wants which match without a network hop per event.

## Decision

Maintain a per-instance registry of subscribers keyed by match, and subscribe to `Redis` channels only while at least one local connection needs them. Unsubscribe when the last listener leaves.

## Consequences

### Positive

- No per-event lookup service
- Channel subscriptions follow actual demand

### Negative

- Rebalancing connections changes which instance holds a subscription

## Relations

- [Fan out score updates through Redis pub/sub](fan-out-score-updates-through-redis-pub-sub_1f499c31-9464-40c6-a5ce-4a48aca54667.md) – Defines how updates reach each instance.
