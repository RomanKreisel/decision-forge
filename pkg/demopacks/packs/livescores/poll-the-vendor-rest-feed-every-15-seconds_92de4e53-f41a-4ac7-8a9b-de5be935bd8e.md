---
id: 92de4e53-f41a-4ac7-8a9b-de5be935bd8e
status: superseded
supersededBy: "stream-the-vendor-feed-over-a-persistent-connection_e7ae1440-3172-481b-84f6-1c14a77883b1.md"
date: 2025-04-04
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
---

# Poll the vendor REST feed every 15 seconds

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The vendor offered a simple REST endpoint and the prototype needed a feed within a week.

## Decision

Poll every 15 seconds for all active matches, diff the response, and emit internal events.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Subscribe to the vendor push stream | Lower latency | Reconnect and gap handling |
| Poll more frequently | Simple change | Cost grows and the vendor rate-limits |

## Consequences

### Positive

- Simple to build and debug

### Negative

- Up to 15 seconds of latency
- Polling cost grows with the number of matches

## Relations

- [Stream the vendor feed over a persistent connection](stream-the-vendor-feed-over-a-persistent-connection_e7ae1440-3172-481b-84f6-1c14a77883b1.md) – Superseded by this decision.
