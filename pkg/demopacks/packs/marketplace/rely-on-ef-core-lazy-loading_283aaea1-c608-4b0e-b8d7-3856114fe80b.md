---
id: 283aaea1-c608-4b0e-b8d7-3856114fe80b
status: superseded
supersededBy: "disable-ef-core-lazy-loading_3218f00e-d09a-4f7a-ab84-68677bd32032.md"
date: 2024-04-27
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Rely on EF Core lazy loading

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first data model enabled lazy loading to keep query code short.

## Decision

Enable lazy loading proxies and let navigation properties load on first access.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Explicit Includes | Query shape visible at the call site | More code per query |
| Projection-only queries | No entity graph | Read models diverge from the domain model |

## Consequences

### Positive

- Short query code

### Negative

- N+1 queries in list endpoints
- Serialization can trigger database calls

## Relations

- [Disable EF Core lazy loading](disable-ef-core-lazy-loading_3218f00e-d09a-4f7a-ab84-68677bd32032.md) – Superseded by this decision.
