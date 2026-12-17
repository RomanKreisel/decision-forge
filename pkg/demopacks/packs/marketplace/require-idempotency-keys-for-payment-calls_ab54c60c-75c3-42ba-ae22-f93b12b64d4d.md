---
id: ab54c60c-75c3-42ba-ae22-f93b12b64d4d
status: accepted
supersededBy: ""
date: 2025-10-09
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Require idempotency keys for payment calls

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A network timeout after a successful authorization caused a second charge when the buyer retried.

## Decision

Require an idempotency key on every write to a provider and on every internal payment command. Store the key with the result and return the original response on retry.

## Consequences

### Positive

- Retries cannot double-charge

### Negative

- Every client must generate and reuse a key
