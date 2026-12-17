---
id: 9a1b8d74-f895-45a4-997b-3e8c4118562e
status: accepted
supersededBy: ""
date: 2025-01-14
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Issue scoped seller API keys

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Integrations used the seller session token, so a leaked token gave full portal access and could not be revoked per integration.

## Decision

Issue seller API keys with explicit scopes, per-key revocation, and last-used timestamps. **Portal sessions and API keys never share a credential**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Seller session tokens for API calls | No second credential type | A leaked token grants portal access |
| OAuth client credentials per integration | Standard protocol | More setup for small sellers |

## Consequences

### Positive

- A leaked integration key has limited scope
- Revocation is per integration

### Negative

- Scope design and rotation become product surface
