---
id: 40faae6f-4cc5-4870-9a0e-a7886486f56e
status: accepted
supersededBy: ""
date: 2024-09-15
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Model seller onboarding as a guided state machine

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Sellers dropped out between registration and first listing because each step was a separate form with no visible progress. Support could not tell where a seller was stuck.

## Decision

Model onboarding as an explicit state machine with named states, persisted timestamps, and **one next action per state**. The portal renders the current state; API clients can resume by state.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A sequence of independent forms | Simple pages | No resume point and no support visibility |
| A manual onboarding checklist for staff | Flexible for edge cases | Does not scale and hides progress from sellers |

## Consequences

### Positive

- Support sees exactly where onboarding stalled
- Resume works across devices

### Negative

- Every new step changes the state machine and its tests

## Relations

- [Verify seller identity with a KYC vendor](verify-seller-identity-with-a-kyc-vendor_746d0b64-b177-4523-bf70-c17b739e7d0d.md) – Verification is a state in the onboarding flow.
- [Verify business registration for high-risk categories](verify-business-registration-for-high-risk-categories_a1363457-d17f-41a5-bfaa-8d40d42aacaf.md) – High-risk verification extends the same flow.
