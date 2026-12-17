---
id: 7328fa0e-c390-4555-b329-9a4b0d4a4b6f
status: accepted
supersededBy: ""
date: 2026-02-08
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Complete KYC before the first payout

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Payouts to unverified accounts were blocked by the bank, which turned a compliance check into a failed transfer.

## Decision

Require completed `KYC` before the first payout, not only at registration. A seller may list before verification but cannot receive money.

## Consequences

### Positive

- No payout to an unverifiable account

### Negative

- A seller can do work before discovering a verification problem

## Relations

- [Pay sellers weekly](pay-sellers-weekly_16fe60b5-cfdc-4606-a93a-e24a5f4734be.md) – Defines the payout schedule.
- [Verify seller identity with a KYC vendor](verify-seller-identity-with-a-kyc-vendor_746d0b64-b177-4523-bf70-c17b739e7d0d.md) – Defines seller identity verification.
