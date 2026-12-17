---
id: 18f7de7b-7213-4c53-996f-1e7d429302dc
status: deprecated
supersededBy: ""
date: 2025-03-19
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Retire the legacy seller SOAP API

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first integrations used a SOAP endpoint with a WSDL that only two partners can consume.

## Decision

Keep the SOAP endpoint available to its two partners and accept no new integrations. Remove it when both partners move to the REST API.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Keep SOAP forever | No partner migration | A legacy protocol in the attack surface |
| Rewrite SOAP as REST for the same partners | A modern contract | Partner work without business value |

## Consequences

### Positive

- Existing partners keep working during migration

### Negative

- A legacy protocol stays in the surface until both migrations finish
