---
id: 319c14cb-75fe-471d-86ad-1573ef40a902
status: proposed
supersededBy: ""
date: 2026-08-12
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Moderate seller document images on device

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Document images are uploaded before the `KYC` vendor sees them, and a leaked preview endpoint could expose identity documents.

## Decision

Proposal: run an on-device quality and tamper check in the seller app before upload, so obviously invalid documents never reach storage. Keep the vendor as the legal verifier.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Vendor-side checks only | No app release for model changes | Invalid documents reach storage |
| Server-side scanning after upload | One implementation | Sensitive images already at rest |

## Consequences

### Positive

- Fewer low-quality uploads and less sensitive data at rest

### Negative

- An app release for every model change

## Relations

- [Verify seller identity with a KYC vendor](verify-seller-identity-with-a-kyc-vendor_746d0b64-b177-4523-bf70-c17b739e7d0d.md) – Defines seller identity verification.
