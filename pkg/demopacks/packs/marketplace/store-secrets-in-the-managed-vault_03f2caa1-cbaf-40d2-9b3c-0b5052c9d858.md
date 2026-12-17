---
id: 03f2caa1-cbaf-40d2-9b3c-0b5052c9d858
status: accepted
supersededBy: ""
date: 2026-06-28
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Store secrets in the managed vault

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Connection strings and provider keys lived in pipeline variables that every team could read.

## Decision

Store every secret in the managed vault and inject it at runtime through the workload identity. **No secret is readable from a pipeline log or a repository**.

## Consequences

### Positive

- Secrets are centralized and rotated

### Negative

- Local development needs a vault-backed path
