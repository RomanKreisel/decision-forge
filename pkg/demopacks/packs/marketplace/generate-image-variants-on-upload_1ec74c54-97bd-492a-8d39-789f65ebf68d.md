---
id: 1ec74c54-97bd-492a-8d39-789f65ebf68d
status: accepted
supersededBy: ""
date: 2024-10-23
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Generate image variants on upload

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Sellers uploaded multi-megabyte photos that were downscaled in the browser on every page view.

## Decision

Generate thumbnail, card, and detail variants once on upload, store them next to the original, and let the `CDN` serve the right variant. Never resize on request.

## Consequences

### Positive

- Predictable page weight
- No per-request image processing

### Negative

- A worker and storage for every variant

## Relations

- [Keep card data out of scope with hosted fields](keep-card-data-out-of-scope-with-hosted-fields_462501a5-90d0-4f50-9c21-e1add697cfd4.md) – Defines the payment data boundary.
