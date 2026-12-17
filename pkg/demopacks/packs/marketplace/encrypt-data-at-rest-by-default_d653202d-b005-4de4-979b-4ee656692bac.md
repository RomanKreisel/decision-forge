---
id: d653202d-b005-4de4-979b-4ee656692bac
status: accepted
supersededBy: ""
date: 2026-07-11
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Encrypt data at rest by default

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Encryption was optional per storage account, and one bucket with seller documents was created without it.

## Decision

Enable provider-managed encryption at rest for every store by policy and assert it in infrastructure tests. Customer-managed keys remain a per-tenant option, not the default.

## Consequences

### Positive

- No store can be created unencrypted

### Negative

- Key management is a platform responsibility
