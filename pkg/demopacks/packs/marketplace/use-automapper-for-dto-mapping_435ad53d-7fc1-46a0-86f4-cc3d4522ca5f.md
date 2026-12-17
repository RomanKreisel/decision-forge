---
id: 435ad53d-7fc1-46a0-86f4-cc3d4522ca5f
status: superseded
supersededBy: "use-mapperly-for-dto-mapping_109fbf6e-a30b-480b-a0e7-9b89cf183576.md"
date: 2024-03-07
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Use AutoMapper for DTO mapping

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first API had many similar DTOs and the team wanted to avoid hand-written mapping code.

## Decision

Use `AutoMapper` profiles with convention-based mapping between entities and response DTOs.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Mapperly source generators | Compile-time errors and no reflection | Generated code in diffs |
| Hand-written mapping | No dependency | Boilerplate grows with the API |

## Consequences

### Positive

- Fast to add a new DTO

### Negative

- Mapping errors appear at runtime
- Profiles became hard to reason about

## Relations

- [Use Mapperly for DTO mapping](use-mapperly-for-dto-mapping_109fbf6e-a30b-480b-a0e7-9b89cf183576.md) – Superseded by this decision.
