---
id: 8a405e04-c89a-4281-a415-78c2e6c192dd
status: superseded
supersededBy: "run-ingest-and-delivery-in-two-regions_498e982c-a103-48c0-b67c-e504949aae13.md"
date: 2026-04-16
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# Run both services as containers on one orchestrator

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Two hand-managed VM fleets drifted in configuration, and the team wanted one deployment descriptor for both services.

## Decision

Run both services as containers on the platform orchestrator with health checks, resource limits, and rolling updates. Keep the database and `Redis` outside the cluster.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Keep two VM fleets with configuration management | No new platform | Configuration drift and manual scaling |
| Use the managed container service | No cluster to operate | Less scheduling control |

## Consequences

### Positive

- One deployment model and one scaling API

### Negative

- A new platform dependency and a learning curve for a small team

## Relations

- [Run ingest and delivery in two regions](run-ingest-and-delivery-in-two-regions_498e982c-a103-48c0-b67c-e504949aae13.md) – Superseded by this decision.
- [Fan out score updates through Redis pub/sub](fan-out-score-updates-through-redis-pub-sub_1f499c31-9464-40c6-a5ce-4a48aca54667.md) – Defines how updates reach each instance.
