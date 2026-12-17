---
id: 7c93947d-1208-4cee-bce4-cabe7bcc437e
status: accepted
supersededBy: ""
date: 2026-05-02
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Fingerprint devices for account and payment risk

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Fraud rings created many email-verified accounts from the same device and reused stolen cards.

## Decision

Collect a privacy-reviewed device fingerprint at signup and payment, and use it as a risk signal, never as a sole block. Document the data and its retention in the privacy notice.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Email verification only | Lowest friction | Throwaway accounts are cheap |
| Phone verification | Harder to automate | Carrier cost and privacy questions |

## Consequences

### Positive

- Linked accounts become visible to fraud scoring

### Negative

- A new privacy surface and a consent review

## Relations

- [Score fraud with a vendor in the first version](score-fraud-with-a-vendor-in-the-first-version_81ca095a-7714-415e-a8a5-ca9b483135e0.md) – Defines the fraud scoring path.
- [Keep card data out of scope with hosted fields](keep-card-data-out-of-scope-with-hosted-fields_462501a5-90d0-4f50-9c21-e1add697cfd4.md) – Defines the payment data boundary.
