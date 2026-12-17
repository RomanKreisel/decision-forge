---
id: f524a3cf-b340-4279-a553-35c6fb7095bf
status: accepted
supersededBy: ""
date: 2025-11-23
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Store no card data in the marketplace

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Even tokenized flows tempted the team to store last-four digits and expiry for support display.

## Decision

Store only the provider token and the card brand and last four returned by the provider. Do not store expiry or any field that could reconstruct a card.

## Consequences

### Positive

- No card data to breach

### Negative

- Support cannot verify a card beyond brand and last four

## Relations

- [Keep card data out of scope with hosted fields](keep-card-data-out-of-scope-with-hosted-fields_462501a5-90d0-4f50-9c21-e1add697cfd4.md) – Defines the payment data boundary.
