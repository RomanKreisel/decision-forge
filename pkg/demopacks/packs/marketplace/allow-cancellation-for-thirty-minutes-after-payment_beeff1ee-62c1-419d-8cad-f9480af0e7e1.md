---
id: beeff1ee-62c1-419d-8cad-f9480af0e7e1
status: accepted
supersededBy: ""
date: 2026-01-19
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Allow cancellation for thirty minutes after payment

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Sellers needed time to pick and pack, but buyers expected a short change-of-mind window.

## Decision

Allow the buyer to cancel within thirty minutes of payment while the order is not yet packed. After that, cancellation becomes a seller-approved return.

## Consequences

### Positive

- A predictable window for both sides

### Negative

- A time-based state transition to test and explain
