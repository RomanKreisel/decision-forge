---
id: 4b647bff-bd1e-4765-ae42-e9ec6f1e067c
status: rejected
supersededBy: ""
date: 2025-11-16
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Seven of Nine
    email: seven.of.nine@united-federation-of-plants.example
    stance: agree
---

# Use GraphQL for all clients

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A GraphQL gateway was proposed to let web and mobile request exactly the fields they need.

## Decision

Do not add GraphQL. The client needs are a small number of fixed documents, and the latency budget does not tolerate an extra parsing and planning hop in the hot path.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| GraphQL gateway | Flexible client queries | Extra hop, caching complexity, and query-cost controls |

## Consequences

### Positive

- The hot path stays one hop shorter

### Negative

- Clients cannot trim payloads freely
