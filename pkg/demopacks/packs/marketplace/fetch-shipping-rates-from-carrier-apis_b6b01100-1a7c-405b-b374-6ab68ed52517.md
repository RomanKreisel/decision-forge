---
id: b6b01100-1a7c-405b-b374-6ab68ed52517
status: accepted
supersededBy: ""
date: 2025-12-31
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Fetch shipping rates from carrier APIs

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Flat shipping rates overcharged small parcels and lost money on bulky items, and sellers wanted their negotiated carrier rates.

## Decision

Fetch rates from carrier APIs at checkout with a timeout and a cached fallback. Show the carrier and service level, not only a price.

## Consequences

### Positive

- Rates reflect the actual parcel and carrier

### Negative

- Checkout depends on third-party latency
