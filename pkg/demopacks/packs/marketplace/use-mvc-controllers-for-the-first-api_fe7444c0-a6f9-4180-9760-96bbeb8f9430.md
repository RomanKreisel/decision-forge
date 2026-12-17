---
id: fe7444c0-a6f9-4180-9760-96bbeb8f9430
status: superseded
supersededBy: "use-minimal-apis-for-new-endpoints_a0ecf68f-8be9-4dcc-b204-a26e8f579703.md"
date: 2024-02-11
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Use MVC controllers for the first API

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first API was built by a team that had shipped MVC applications for years and needed conventions more than minimalism.

## Decision

Use attribute-routed MVC controllers with one controller per resource and model binding for request bodies.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Minimal APIs | Less ceremony per endpoint | New conventions for the team |
| FastEndpoints | Endpoint-per-feature model | A third-party framework with a smaller community |

## Consequences

### Positive

- Familiar conventions and tooling

### Negative

- Controller classes grew into catch-all files

## Relations

- [Use minimal APIs for new endpoints](use-minimal-apis-for-new-endpoints_a0ecf68f-8be9-4dcc-b204-a26e8f579703.md) – Superseded by this decision.
