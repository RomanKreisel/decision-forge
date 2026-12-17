---
id: 81ca095a-7714-415e-a8a5-ca9b483135e0
status: accepted
supersededBy: ""
date: 2025-11-29
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Score fraud with a vendor in the first version

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Manual review caught obvious fraud but could not score thousands of orders a day, and the team had no labeled history.

## Decision

Use a fraud scoring vendor for payment and account signals, with a marketplace-owned threshold policy and a manual review queue for the gray zone.

## Consequences

### Positive

- Scoring from day one without training data

### Negative

- Per-decision cost and a vendor in the checkout path

## Relations

- [Fingerprint devices for account and payment risk](fingerprint-devices-for-account-and-payment-risk_7c93947d-1208-4cee-bce4-cabe7bcc437e.md) – Device signals are part of the scoring input.
- [Review flagged orders within four hours](review-flagged-orders-within-four-hours_c94a571c-1ab1-4827-90a6-03a3fc80e826.md) – The vendor score feeds this review queue.
