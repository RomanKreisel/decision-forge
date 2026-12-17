---
id: ae84ba69-f0a7-4fbc-890a-e808429b7ab3
status: accepted
supersededBy: ""
date: 2025-12-19
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Reserve stock at checkout

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Stock was decremented only when the order was paid, so two buyers could pay for the last unit.

## Decision

Reserve stock when checkout starts, with a short expiry, and convert the reservation to a sale on payment. Release expired reservations in a background job.

## Consequences

### Positive

- No double sale of the last unit

### Negative

- Reservations can strand stock during a checkout outage

## Relations

- [Buy a tax engine instead of building one](buy-a-tax-engine-instead-of-building-one_752ad95b-68eb-4bc1-8f5d-3f1c3259aa0f.md) – Defines how tax is calculated.
