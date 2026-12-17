---
id: fbf45b32-85dc-4bb5-a98b-fcc78e1f3e2f
status: accepted
supersededBy: ""
date: 2025-12-25
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Allow overselling with a backorder flag

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Sellers sometimes prefer to accept orders and ship later rather than lose a sale, and strict reservations blocked that.

## Decision

Let a seller opt into backorders per listing. Backordered lines are marked explicitly at checkout and can extend the promised shipping date.

## Consequences

### Positive

- Sellers can choose their risk

### Negative

- Buyer expectations need a clear backorder message

## Relations

- [Buy a tax engine instead of building one](buy-a-tax-engine-instead-of-building-one_752ad95b-68eb-4bc1-8f5d-3f1c3259aa0f.md) – Defines how tax is calculated.
