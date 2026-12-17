---
id: 4ab1e2fb-4b88-4dd9-8467-750b95f8c27c
status: accepted
supersededBy: ""
date: 2025-08-02
decision-makers:
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
  - name: Seven of Nine
    email: seven.of.nine@united-federation-of-plants.example
    stance: agree
---

# Store match times in UTC only

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

League schedules, user timezones, and daylight-saving transitions produced duplicate "today" groupings in the first UI.

## Decision

Store every instant in UTC with a timezone identifier for the venue, and render local times on the client. Never store local wall-clock times as the source of truth.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Store local time plus a timezone | Readable without conversion | Ambiguous around daylight-saving changes |
| Store epoch milliseconds | Unambiguous and compact | Loses the timezone identifier for display |

## Consequences

### Positive

- One representation across leagues and clients

### Negative

- The client must handle locale and timezone display
