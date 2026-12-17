---
id: 16fe60b5-cfdc-4606-a93a-e24a5f4734be
status: accepted
supersededBy: ""
date: 2025-10-16
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Pay sellers weekly

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Sellers asked for predictable cash flow, and daily payouts multiplied provider fees.

## Decision

Run payout batches once a week per currency, after the settlement window closes. Show the next payout date and the amount on the seller dashboard.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Daily payouts | Faster cash flow | Provider fees per transfer |
| Monthly payouts | Lowest fees | Sellers wait too long |

## Consequences

### Positive

- Predictable cash flow and lower fees

### Negative

- A seller cannot be paid immediately after a sale
