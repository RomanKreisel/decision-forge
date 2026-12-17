---
id: 08912dc2-2f90-4ab3-b9ba-da8b9570bdbf
status: superseded
supersededBy: "run-both-services-as-containers-on-one-orchestrator_8a405e04-c89a-4281-a415-78c2e6c192dd.md"
date: 2026-04-01
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# Split ingest and delivery into two deployments

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A deploy during a matchday restarted the public API because a push worker change shipped in the same binary.

## Decision

Split the binary into an ingest service and a delivery service with separate deployments and scaling policies. They share the internal event schema and the Postgres database.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Keep one monolith and scale it horizontally | One deployment | Ingest spikes still restart public traffic |
| Extract only push into a worker | Smaller first split | A third deployment soon after |

## Consequences

### Positive

- Ingest changes no longer restart public traffic
- Each service scales on its own signal

### Negative

- Two deployments and two runbooks

## Relations

- [Run both services as containers on one orchestrator](run-both-services-as-containers-on-one-orchestrator_8a405e04-c89a-4281-a415-78c2e6c192dd.md) – Superseded by this decision.
