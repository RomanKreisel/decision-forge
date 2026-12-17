---
id: 873e05ac-bd3f-4d2a-8fb2-acd591113408
status: superseded
supersededBy: "keep-feature-flags-in-env-driven-json_77f85703-e28c-48e2-bf09-2be226722c15.md"
date: 2024-06-11
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Keep feature flags in configuration transforms

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The deployment pipeline already had per-environment transforms and adding a flag was a one-line change.

## Decision

Express flags as configuration keys in the environment transform and read them through the options pattern.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| One JSON file per environment | A single reviewable flag set | No runtime changes |
| A hosted feature-flag service | Runtime targeting | A vendor in the request path |

## Consequences

### Positive

- No new mechanism

### Negative

- No single view of active flags
- A flag cannot be changed without a deploy

## Relations

- [Keep feature flags in env-driven JSON](keep-feature-flags-in-env-driven-json_77f85703-e28c-48e2-bf09-2be226722c15.md) – Superseded by this decision.
