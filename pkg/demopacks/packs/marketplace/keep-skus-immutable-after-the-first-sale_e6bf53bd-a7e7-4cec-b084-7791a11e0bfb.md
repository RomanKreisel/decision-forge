---
id: e6bf53bd-a7e7-4cec-b084-7791a11e0bfb
status: accepted
supersededBy: ""
date: 2024-11-11
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Keep SKUs immutable after the first sale

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Sellers changed `SKU`s to fix typos and broke warehouse integrations and order references.

## Decision

Allow `SKU` edits only before the first order. Afterwards the SKU is immutable and a corrected identifier becomes a new SKU with an explicit relation.

## Consequences

### Positive

- Order and warehouse references stay valid

### Negative

- Sellers live with early typos or create a new SKU
