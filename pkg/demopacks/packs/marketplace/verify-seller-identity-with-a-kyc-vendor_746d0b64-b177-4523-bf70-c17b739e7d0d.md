---
id: 746d0b64-b177-4523-bf70-c17b739e7d0d
status: accepted
supersededBy: ""
date: 2024-09-21
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Verify seller identity with a KYC vendor

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Manual document review did not scale past a few hundred sellers and produced inconsistent decisions between reviewers.

## Decision

Use a `KYC` vendor for document capture, liveness, and sanctions checks. The marketplace **stores the decision and a reference, not the documents themselves**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Manual document review | Cheap at low volume | Inconsistent and does not scale |
| Verification through the payout provider | One vendor relationship | Weaker identity guarantees |

## Consequences

### Positive

- Consistent verification and an audit trail

### Negative

- Per-verification cost and vendor dependency

## Relations

- [Complete KYC before the first payout](complete-kyc-before-the-first-payout_7328fa0e-c390-4555-b329-9a4b0d4a4b6f.md) – The payout gate requires this verification result.
- [Screen sanctions and adverse media with a vendor](screen-sanctions-and-adverse-media-with-a-vendor_e957d0ae-5989-4978-8cdc-c21a7346b9b1.md) – Both checks run on the same seller identity.
