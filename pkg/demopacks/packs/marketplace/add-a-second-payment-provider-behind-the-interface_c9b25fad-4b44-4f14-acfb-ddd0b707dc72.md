---
id: c9b25fad-4b44-4f14-acfb-ddd0b707dc72
status: accepted
supersededBy: ""
date: 2025-10-03
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Add a second payment provider behind the interface

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A provider outage during a promotion blocked checkout for four hours, and local payment methods in two markets needed a second provider.

## Decision

Add a second provider for the affected markets and for failover. Route by market and card type with a deterministic rule, and reconcile both providers into the same ledger.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Stay with one provider | One reconciliation source | A provider outage stops checkout |
| Three providers with routing | More local coverage | Two more contracts and integrations |

## Consequences

### Positive

- A single provider outage no longer stops checkout
- Local payment methods become possible

### Negative

- Two reconciliation sources and two webhook contracts

## Relations

- [Keep card data out of scope with hosted fields](keep-card-data-out-of-scope-with-hosted-fields_462501a5-90d0-4f50-9c21-e1add697cfd4.md) – Both providers use hosted fields.
- [Require idempotency keys for payment calls](require-idempotency-keys-for-payment-calls_ab54c60c-75c3-42ba-ae22-f93b12b64d4d.md) – Routing a retry to either provider relies on these keys.
