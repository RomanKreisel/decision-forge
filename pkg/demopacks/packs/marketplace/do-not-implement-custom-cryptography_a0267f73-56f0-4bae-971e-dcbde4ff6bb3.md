---
id: a0267f73-56f0-4bae-971e-dcbde4ff6bb3
status: accepted
supersededBy: ""
date: 2026-07-17
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Do not implement custom cryptography

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A team proposed a custom field-level encryption scheme for seller bank details.

## Decision

Use provider encryption and the vault for keys. **Do not write custom crypto primitives** or key derivation; use the platform libraries and document the data classification instead.

## Consequences

### Positive

- No home-grown crypto to review

### Negative

- Field-level requirements may need provider features

## Relations

- [Buy a tax engine instead of building one](buy-a-tax-engine-instead-of-building-one_752ad95b-68eb-4bc1-8f5d-3f1c3259aa0f.md) – Defines how tax is calculated.
