---
id: ef099c13-3123-4b21-95c4-cf0da6ee3617
status: accepted
supersededBy: ""
date: 2024-04-08
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Use camelCase JSON property names

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The TypeScript and Kotlin clients expect camelCase, and every client had a translation layer for the server PascalCase naming.

## Decision

Serialize JSON with camelCase property names everywhere, including error bodies and webhooks. Keep the C# property names unchanged.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| PascalCase | Matches C# property names | A mapping layer in every client |
| snake_case | Common in data pipelines | Unusual for C# and TypeScript clients |

## Consequences

### Positive

- No client-side renaming layer
- One naming convention across clients

### Negative

- A breaking change for the two internal clients that shipped first
