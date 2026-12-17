---
id: a3a734d8-f64a-41d5-8c04-7e14acfcc0ac
status: proposed
supersededBy: ""
date: 2025-03-13
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Offer optional seller subscription plans

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Professional sellers ask for lower fees in exchange for a monthly plan. The team lacks data on how plan revenue compares with commission revenue.

## Decision

Proposal: test one professional plan for a quarter with a fixed monthly fee and a reduced commission, limited to sellers above a revenue threshold. Compare net revenue, not signups.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Commission only | Revenue follows sales | No recurring revenue or plan upsell |
| Listing fees per category | Predictable revenue | Punishes sellers with slow stock |

## Consequences

### Positive

- A recurring revenue stream next to commission

### Negative

- Cannibalizes commission from the sellers who list most
