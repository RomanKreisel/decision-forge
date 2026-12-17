---
id: 947edc23-978f-48e0-bd0e-6da5b15963e5
status: accepted
supersededBy: ""
date: 2024-04-15
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Store timestamps as UTC DateTimeOffset

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Mixed local times and naive DateTime values caused orders to appear on the wrong day around daylight-saving changes.

## Decision

Store every instant as UTC `DateTimeOffset`, render in the user timezone, and validate that incoming values carry an offset. **Never store a wall-clock time without a zone**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Naive UTC DateTime | Simpler type | The offset is lost at the boundary |
| Epoch milliseconds | Compact and unambiguous | Poor readability in SQL and logs |

## Consequences

### Positive

- One unambiguous representation in the database
- Timezone bugs surface at the boundary

### Negative

- Every DTO exposes an offset
- Reporting still needs an explicit reporting timezone
