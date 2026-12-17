---
id: 7ac4d64c-d2ef-4547-b92b-2894052e4908
status: accepted
supersededBy: ""
date: 2024-09-02
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Upgrade dependencies every quarter

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Dependency upgrades were deferred until a security advisory forced them, which turned a patch into a multi-day migration.

## Decision

Upgrade runtime, framework, and major dependencies every quarter in a dedicated week. Security patches still ship immediately.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Upgrade only on security advisories | Less planned work | Advisories force large migrations |
| Continuous automated upgrades | Small changes | Review load and frequent breakage |

## Consequences

### Positive

- Upgrades stay small and routine

### Negative

- A planned capacity cost every quarter
