---
id: 68b1fe0f-71ab-49dd-a7bf-a8d11653541b
status: accepted
supersededBy: ""
date: 2024-03-27
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Return ProblemDetails for every error

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Clients parsed error strings by matching substrings, and one localization change broke the seller portal error handling.

## Decision

Return [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) `ProblemDetails` for every 4xx and 5xx response, with a stable type URI and a trace id. **Do not include stack traces** or internal identifiers in production responses.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A custom JSON error envelope | Full control of fields | Every client needs a bespoke parser |
| Plain-text messages | Trivial to implement | Clients parse prose |

## Consequences

### Positive

- One machine-readable error contract
- Support can correlate a response with a trace

### Negative

- Every error site must supply a meaningful type and title

## Example

```json
{
  "type": "https://mercato.example/problems/out-of-stock",
  "title": "Out of stock",
  "status": 409,
  "traceId": "4bf92f3577b34da6"
}
```

## Relations

- [Use camelCase JSON property names](use-camelcase-json-property-names_ef099c13-3123-4b21-95c4-cf0da6ee3617.md) – Error bodies follow the same naming policy as success bodies.
