---
id: 3218f00e-d09a-4f7a-ab84-68677bd32032
status: accepted
supersededBy: ""
date: 2024-05-04
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Disable EF Core lazy loading

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Lazy loading produced N+1 queries on the seller dashboard and failed in serializers after the DbContext was disposed.

## Decision

Disable lazy loading globally, load required navigation properties explicitly with Include or projection, and **treat a missing Include as a bug** rather than a performance surprise.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Keep lazy loading with profiling | No query rewrites | Hidden N+1 queries return under load |
| Explicit loading in repositories | One place to control includes | Repository methods grow per use case |

## Consequences

### Positive

- Query shape is visible at the call site
- No hidden database calls during serialization

### Negative

- More explicit Includes and projections

## Relations

- [Use EF Core compiled queries on hot paths](use-ef-core-compiled-queries-on-hot-paths_451db726-5bb3-4e3c-b394-14cf7f098498.md) – Both keep query shape explicit on the read path.
