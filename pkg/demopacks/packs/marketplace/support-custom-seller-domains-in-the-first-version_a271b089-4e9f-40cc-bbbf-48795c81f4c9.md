---
id: a271b089-4e9f-40cc-bbbf-48795c81f4c9
status: deprecated
supersededBy: ""
date: 2025-01-08
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Support custom seller domains in the first version

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Custom domains were built for five pilot sellers and required per-domain TLS certificates and routing.

## Decision

Keep existing custom domains resolving but do not onboard new ones. Seller storefronts live on the marketplace domain path.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Subdomains per seller | Simpler certificates | Wildcard DNS and TLS automation |

## Consequences

### Positive

- Existing pilot sellers keep their links

### Negative

- Certificate automation and routing stay in the platform
