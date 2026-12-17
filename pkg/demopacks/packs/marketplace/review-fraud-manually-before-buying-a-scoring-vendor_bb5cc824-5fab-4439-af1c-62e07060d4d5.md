---
id: bb5cc824-5fab-4439-af1c-62e07060d4d5
status: superseded
supersededBy: "use-fraud-scoring-from-a-vendor_39b9c4c0-8605-4221-933d-14da52add3a5.md"
date: 2026-04-12
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Review fraud manually before buying a scoring vendor

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

At launch, order volume was low enough for one person to inspect every flagged payment.

## Decision

Review flagged orders manually using rules based on amount, country, and account age.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Rules-only scoring | No vendor | Rules go stale and cannot weigh signals |
| A chargeback guarantee from the provider | Transfers liability | A higher per-transaction fee |

## Consequences

### Positive

- No vendor and human judgment on every flag

### Negative

- Does not scale past a few hundred orders a day
- Decisions are inconsistent between reviewers

## Relations

- [Use fraud scoring from a vendor](use-fraud-scoring-from-a-vendor_39b9c4c0-8605-4221-933d-14da52add3a5.md) – Superseded by this decision.
- [Score fraud with a vendor in the first version](score-fraud-with-a-vendor-in-the-first-version_81ca095a-7714-415e-a8a5-ca9b483135e0.md) – Defines the fraud scoring path.
