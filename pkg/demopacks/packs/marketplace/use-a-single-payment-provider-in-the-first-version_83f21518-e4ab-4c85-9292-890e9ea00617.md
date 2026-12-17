---
id: 83f21518-e4ab-4c85-9292-890e9ea00617
status: superseded
supersededBy: "add-a-second-payment-provider-behind-the-interface_c9b25fad-4b44-4f14-acfb-ddd0b707dc72.md"
date: 2025-09-27
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Use a single payment provider in the first version

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first checkout integrated one provider with hosted fields and a single settlement currency.

## Decision

Use one payment provider for cards and one settlement account. Do not build a routing layer before there is a business reason.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Two providers from day one | Failover and local methods | Double integration before revenue |
| Provider-hosted checkout page | Least code | Less control of the checkout experience |

## Consequences

### Positive

- One integration and one reconciliation source

### Negative

- A provider outage blocks all card payments

## Relations

- [Add a second payment provider behind the interface](add-a-second-payment-provider-behind-the-interface_c9b25fad-4b44-4f14-acfb-ddd0b707dc72.md) – Superseded by this decision.
- [Keep card data out of scope with hosted fields](keep-card-data-out-of-scope-with-hosted-fields_462501a5-90d0-4f50-9c21-e1add697cfd4.md) – Defines the payment data boundary.
