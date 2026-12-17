---
id: b4a49bb9-47ad-46ac-959f-693e23a7a81e
status: accepted
supersededBy: ""
date: 2025-01-01
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Round display amounts half-up

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Different clients rounded totals differently, and a one-cent mismatch on a receipt triggered support tickets.

## Decision

Round display amounts half-up in one shared formatting function per currency. **Never round intermediate ledger values; round only the final presentational number**.

## Consequences

### Positive

- One visible rounding rule

### Negative

- Some currencies need non-standard display precision

## Relations

- [Derive balances from the ledger](derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md) – Defines the money model this decision relies on.
