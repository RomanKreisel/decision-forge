---
id: cd0e17d8-986a-46b7-b62c-b3203181ab05
status: rejected
supersededBy: ""
date: 2025-02-28
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Run OCR on seller documents in-house

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A custom OCR pipeline was proposed to avoid the `KYC` vendor per-document fee.

## Decision

Do not build OCR or document forensics in-house. The vendor provides liveness, tamper checks, and compliance guarantees that a model wrapper cannot match.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Manual review only | No model pipeline | Does not scale and is inconsistent |

## Consequences

### Positive

- No document data pipeline to secure

### Negative

- The per-verification fee stays

## Relations

- [Verify seller identity with a KYC vendor](verify-seller-identity-with-a-kyc-vendor_746d0b64-b177-4523-bf70-c17b739e7d0d.md) – Defines seller identity verification.
