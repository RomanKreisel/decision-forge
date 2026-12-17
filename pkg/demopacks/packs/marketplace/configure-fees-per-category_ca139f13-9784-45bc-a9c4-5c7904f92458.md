---
id: ca139f13-9784-45bc-a9c4-5c7904f92458
status: accepted
supersededBy: ""
date: 2026-02-14
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Configure fees per category

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

One commission rate made low-margin categories unprofitable for sellers and high-margin categories underpriced.

## Decision

Configure a commission rate per category with effective dates, and store the applied rate on every order line. Changing a rate never rewrites historical orders.

## Consequences

### Positive

- Rates match category economics
- Historical orders keep their rate

### Negative

- Pricing discussions move into configuration
