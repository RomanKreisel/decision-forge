---
id: 421ea074-3d8d-438c-9ac6-a00ba8fd5a13
status: superseded
supersededBy: "return-problemdetails-for-every-error_68b1fe0f-71ab-49dd-a7bf-a8d11653541b.md"
date: 2024-03-20
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Return plain-text error strings

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first endpoints returned a short text message with the status code, which was enough for a single client.

## Decision

Write a human-readable message to the response body and log the exception separately.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| ProblemDetails | A machine-readable contract | Every error site supplies a type |
| A custom JSON error envelope | Full control of fields | Clients need a bespoke parser |

## Consequences

### Positive

- Trivial to implement

### Negative

- Clients parse prose
- No stable error codes

## Relations

- [Return ProblemDetails for every error](return-problemdetails-for-every-error_68b1fe0f-71ab-49dd-a7bf-a8d11653541b.md) – Superseded by this decision.
