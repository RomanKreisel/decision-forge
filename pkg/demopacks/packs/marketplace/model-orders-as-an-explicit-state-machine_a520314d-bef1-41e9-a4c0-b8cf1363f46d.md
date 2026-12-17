---
id: a520314d-bef1-41e9-a4c0-b8cf1363f46d
status: accepted
supersededBy: ""
date: 2025-12-12
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Model orders as an explicit state machine

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Order status was a free-text column, and a refunded order could still be marked as shipped by a late warehouse event.

## Decision

Define the order lifecycle as a state machine with allowed transitions and reject events that do not fit. Keep a transition history with actor and timestamp.

## Consequences

### Positive

- Late or duplicate events cannot corrupt status
- Support sees how an order reached its state

### Negative

- Every new order feature updates the state machine

## Relations

- [Record refunds as ledger entries](record-refunds-as-ledger-entries_dcdf7b70-7f32-460a-b225-f143e9efd3f6.md) – Defines how refunds enter the ledger.
