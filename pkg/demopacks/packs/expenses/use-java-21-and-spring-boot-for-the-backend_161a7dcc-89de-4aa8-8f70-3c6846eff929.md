---
id: 161a7dcc-89de-4aa8-8f70-3c6846eff929
status: accepted
supersededBy: ""
date: 2025-02-21
decision-makers:
  - name: Han Solo
    email: han.solo@new-republic.example
    stance: agree
  - name: Benjamin Sisko
    email: benjamin.sisko@united-federation-of-plants.example
    stance: agree
---

# Use Java 21 and Spring Boot for the backend

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The platform team runs Java services on Spring Boot and already has hardened base images, logging, and vulnerability processes. Kotlin was proposed for symmetry with the app.

## Decision

Implement the backend in Java 21 with Spring Boot 3. Use **Kotlin only in the Android app**. Shared API types come from the `OpenAPI` contract, not from a shared language runtime.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Kotlin on the backend | Same language as the app | New runtime conventions, fewer internal reviewers |

## Consequences

### Positive

- Operations and security reviews reuse existing patterns
- Backend hiring is easier

### Negative

- Two languages and two build toolchains

## Relations

- [Treat OpenAPI as the contract and generate the Kotlin client](treat-openapi-as-the-contract-and-generate-the-kotlin-client_e8652e36-f125-4db0-9fc0-27d469e4adbb.md) – The contract is the only shared artifact between backend and app.
- [Authenticate with Entra ID through OIDC and no local passwords](authenticate-with-entra-id-through-oidc-and-no-local-passwords_04acbbb1-94d6-4224-a001-b312abf6faa9.md) – The backend validates the tokens issued here.
