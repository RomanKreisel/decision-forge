---
id: 5b68e0d4-c48e-4e1f-b174-67a5ae6c650f
status: accepted
supersededBy: ""
date: 2025-09-20
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Wrap payment providers behind one interface

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Payment code called provider SDK types directly from checkout handlers, which made a second provider or a sandbox swap a wide change.

## Decision

Define a small provider interface for authorization, capture, refund, and webhook verification. Domain code uses the interface; provider adapters own SDK types and retries.

## Consequences

### Positive

- Provider changes stay inside an adapter
- Checkout code is testable without a sandbox

### Negative

- The interface must not leak the lowest common denominator

## Relations

- [Record refunds as ledger entries](record-refunds-as-ledger-entries_dcdf7b70-7f32-460a-b225-f143e9efd3f6.md) – Defines how refunds enter the ledger.
- [Verify seller identity with a KYC vendor](verify-seller-identity-with-a-kyc-vendor_746d0b64-b177-4523-bf70-c17b739e7d0d.md) – Defines seller identity verification.
