---
id: 14b6410c-c8d4-4953-8a2f-e551e2c7d1e9
status: deprecated
supersededBy: ""
date: 2026-08-25
decision-makers:
  - name: Han Solo
    email: han.solo@new-republic.example
    stance: agree
  - name: Benjamin Sisko
    email: benjamin.sisko@united-federation-of-plants.example
    stance: agree
---

# Deprecate the legacy SOAP import endpoint

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The pilot used a SOAP endpoint to import travel bookings from the old travel agency. The agency contract ends and the replacement writes to the new API.

## Decision

Freeze the SOAP endpoint, keep it read-only until the last agency integration is retired, then remove it. No new clients are accepted.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Keep SOAP supported indefinitely | No partner migration work | A legacy protocol in the attack surface forever |
| Rewrite the endpoint as REST for the same partner | A modern contract | Partner work without a business reason |

## Consequences

### Positive

- The old integration keeps working during migration

### Negative

- An unused protocol stays in the attack surface until retirement

## Relations

- [Treat OpenAPI as the contract and generate the Kotlin client](treat-openapi-as-the-contract-and-generate-the-kotlin-client_e8652e36-f125-4db0-9fc0-27d469e4adbb.md) – Defines the client contract.
