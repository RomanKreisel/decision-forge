---
id: 5ff79d2f-4659-4ff2-aabc-ec07c65759b5
status: accepted
supersededBy: ""
date: 2024-08-20
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Let the platform team own CI templates

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Each domain team maintained its own pipeline YAML and security scanning drifted between them.

## Decision

The platform team owns reusable pipeline templates for build, test, container scan, and deploy. Domain teams consume the template and may add steps but not replace the security stages.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Each team owns its pipeline | Full local control | Security gates drift |
| A third-party CI service | Managed runners | Another vendor and migration |

## Consequences

### Positive

- Security gates are uniform
- One place to fix a pipeline bug

### Negative

- A platform change can affect every team at once
