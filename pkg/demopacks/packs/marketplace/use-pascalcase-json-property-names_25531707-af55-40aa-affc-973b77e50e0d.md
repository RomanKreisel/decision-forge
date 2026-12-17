---
id: 25531707-af55-40aa-affc-973b77e50e0d
status: superseded
supersededBy: "use-camelcase-json-property-names_ef099c13-3123-4b21-95c4-cf0da6ee3617.md"
date: 2024-04-02
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Use PascalCase JSON property names

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first API used the serializer default, so properties kept their C# names.

## Decision

Serialize with PascalCase property names and let clients adapt.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| camelCase | Matches client conventions | A breaking change for shipped clients |
| snake_case | Common in data tooling | Unusual for C# and TypeScript |

## Consequences

### Positive

- No serializer configuration

### Negative

- Every JavaScript client needed a mapping layer

## Relations

- [Use camelCase JSON property names](use-camelcase-json-property-names_ef099c13-3123-4b21-95c4-cf0da6ee3617.md) – Superseded by this decision.
