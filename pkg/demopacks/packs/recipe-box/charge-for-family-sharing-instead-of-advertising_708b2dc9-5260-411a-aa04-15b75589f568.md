---
id: 708b2dc9-5260-411a-aa04-15b75589f568
status: accepted
supersededBy: ""
date: 2024-11-24
decision-makers:
  - name: Jean-Luc Picard
    email: jean-luc.picard@united-federation-of-plants.example
    stance: agree
  - name: Ed Mercer
    email: ed.mercer@union.example
    stance: agree
---

# Charge for family sharing instead of advertising

<!-- DEMO CONTENT (recipe-box): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Recipe traffic is seasonal and advertising revenue would depend on volume the product does not have. Households that plan meals together are also the households most likely to pay.

## Decision

Offer one paid family plan that covers up to five profiles. Keep recipe discovery free. **No ads, no upsells inside the planner**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Advertising | No payment friction | Low traffic, poor revenue, privacy cost |
| One-time purchase | Simple promise | No recurring revenue for hosting and support |

## Consequences

### Positive

- Revenue is predictable
- The product has no incentive to harvest data

### Negative

- Payment and subscription state become part of the domain

## Relations

- [Host in the EU on a single small VM](host-in-the-eu-on-a-single-small-vm_34b1385d-6a91-47fe-baff-c5b94d593940.md) – Billing data follows the same EU residency rule.
