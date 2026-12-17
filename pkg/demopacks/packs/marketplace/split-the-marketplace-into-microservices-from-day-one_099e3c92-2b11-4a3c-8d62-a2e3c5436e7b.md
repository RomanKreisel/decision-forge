---
id: 099e3c92-2b11-4a3c-8d62-a2e3c5436e7b
status: rejected
supersededBy: ""
date: 2024-06-24
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Split the marketplace into microservices from day one

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A platform consultant proposed one service per domain with independent databases before the first seller signed up.

## Decision

Do not start with microservices. **Build a modular monolith with enforced module boundaries** and split only when a module has a measured scaling, ownership, or release-cadence reason.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Microservices first | Independent deploys and scaling | Distributed transactions and operational load before product fit |

## Consequences

### Positive

- One transaction boundary and one deployment

### Negative

- A later split is real work
