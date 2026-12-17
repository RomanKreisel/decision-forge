---
id: 1d36c12c-e193-41bd-973e-d619b62fae8e
status: accepted
supersededBy: ""
date: 2026-01-13
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Allow guest checkout

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Account creation was required before the first order, and the checkout funnel lost a third of buyers at the password step.

## Decision

Allow guest checkout with an email address and a one-time order link. **Offer account creation after purchase, never before**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Require an account | One identity per buyer | A third of buyers abandon at the password step |
| Social login only | Fast for some users | Excludes buyers without those accounts |

## Consequences

### Positive

- Shorter funnel and fewer abandoned carts

### Negative

- Guest orders need a separate support and history path
