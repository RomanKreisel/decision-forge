---
id: 735bdbfa-a320-456e-a6aa-a018302d00b6
status: superseded
supersededBy: "fingerprint-devices-for-account-and-payment-risk_7c93947d-1208-4cee-bce4-cabe7bcc437e.md"
date: 2026-04-25
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Verify accounts with email only

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first signup flow verified an email address and treated that as sufficient account proof.

## Decision

Require email verification before an account can buy or sell, with no device or phone checks.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Phone verification | Harder to create throwaway accounts | Carrier cost and privacy questions |
| Device fingerprinting | Links related accounts | A new privacy surface |

## Consequences

### Positive

- Lowest possible signup friction

### Negative

- Throwaway accounts are cheap to create

## Relations

- [Fingerprint devices for account and payment risk](fingerprint-devices-for-account-and-payment-risk_7c93947d-1208-4cee-bce4-cabe7bcc437e.md) – Superseded by this decision.
- [Verify seller identity with a KYC vendor](verify-seller-identity-with-a-kyc-vendor_746d0b64-b177-4523-bf70-c17b739e7d0d.md) – Defines seller identity verification.
