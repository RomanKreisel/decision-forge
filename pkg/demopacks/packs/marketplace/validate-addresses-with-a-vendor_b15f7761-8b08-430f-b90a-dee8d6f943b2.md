---
id: b15f7761-8b08-430f-b90a-dee8d6f943b2
status: accepted
supersededBy: ""
date: 2026-01-07
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Validate addresses with a vendor

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Undeliverable addresses caused returns and disputes, especially in newly opened markets.

## Decision

Validate and normalize addresses at checkout with a vendor, letting the buyer confirm the suggested form. Store both the entered and the normalized address.

## Consequences

### Positive

- Fewer undeliverable parcels

### Negative

- A vendor call in the checkout path and per-lookup cost
