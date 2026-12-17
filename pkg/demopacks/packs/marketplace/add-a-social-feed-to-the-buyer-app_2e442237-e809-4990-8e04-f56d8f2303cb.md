---
id: 2e442237-e809-4990-8e04-f56d8f2303cb
status: deprecated
supersededBy: ""
date: 2026-11-09
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Add a social feed to the buyer app

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A feed of followed sellers was added to increase repeat visits and engagement.

## Decision

Keep the feed read-only for existing followers and remove posting and comments. Moderation cost exceeded engagement, and the feed duplicated notifications.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Notifications only | No moderation surface | Less repeat engagement |
| A seller-only announcement feed | Useful updates | Still a moderation path |

## Consequences

### Positive

- Moderation load stops growing

### Negative

- A read-only feed still needs a data source
