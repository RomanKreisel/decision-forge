---
id: bef5cf40-2184-45a1-9062-f76f715de07d
status: rejected
supersededBy: ""
date: 2026-03-31
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Offer buy-now-pay-later in the first version

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A BNPL provider promised higher conversion, but its contract shifts dispute and fraud liability to the marketplace.

## Decision

Do not add buy-now-pay-later in the first version. Revisit after the fraud model and dispute process have a full year of data.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Installments through the existing provider | Reuses the integration | Provider still shifts some liability |

## Consequences

### Positive

- Dispute liability stays bounded

### Negative

- Some buyers abandon at the payment step

## Relations

- [Score fraud with a vendor in the first version](score-fraud-with-a-vendor-in-the-first-version_81ca095a-7714-415e-a8a5-ca9b483135e0.md) – Defines the fraud scoring path.
