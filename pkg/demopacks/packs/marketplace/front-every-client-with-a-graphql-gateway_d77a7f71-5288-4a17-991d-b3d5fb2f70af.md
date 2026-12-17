---
id: d77a7f71-5288-4a17-991d-b3d5fb2f70af
status: rejected
supersededBy: ""
date: 2024-07-07
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Front every client with a GraphQL gateway

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Buyer web and mobile wanted different fields from the same resources, and GraphQL looked like a way to avoid three REST variants.

## Decision

Do not add a GraphQL gateway. Keep purpose-built REST endpoints and a BFF for the web client; the query flexibility did not justify query-cost controls and caching complexity.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| gRPC with a web proxy | Strong contracts | Browser support and tooling overhead |

## Consequences

### Positive

- HTTP caching and rate limiting stay simple

### Negative

- Clients cannot shape responses freely
