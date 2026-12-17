---
id: a0ecf68f-8be9-4dcc-b204-a26e8f579703
status: accepted
supersededBy: ""
date: 2024-02-17
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Use minimal APIs for new endpoints

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Most new endpoints are small and request-scoped. Controller classes added indirection and made vertical slices harder to read.

## Decision

Build new endpoints as minimal APIs grouped by feature. Keep the existing MVC controllers until they are touched for another reason; do not mix both styles inside one slice.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| MVC controllers | Familiar to most .NET developers | Class-per-controller ceremony for small endpoints |

## Consequences

### Positive

- A slice is one file plus its handler
- Startup wiring stays next to the endpoint

### Negative

- Two endpoint styles during the migration

## Relations

- [Organize code by vertical slice](organize-code-by-vertical-slice_57178dfe-7654-4e47-8172-de12198d4941.md) – Endpoints are grouped by slice.
- [Return ProblemDetails for every error](return-problemdetails-for-every-error_68b1fe0f-71ab-49dd-a7bf-a8d11653541b.md) – Minimal APIs return this error contract.
