---
id: 59f27a16-c258-43da-a85e-a439246e8a3c
status: rejected
supersededBy: ""
date: 2026-03-24
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Accept cryptocurrency payments

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A crypto payment provider offered integration with no setup fee and promised lower chargebacks.

## Decision

Do not accept crypto payments. Volatility, sanctions screening, and refund handling cannot be supported by the current ledger and support model.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A crypto payment provider with fiat settlement | No crypto in the ledger | Sanctions and volatility still apply |

## Consequences

### Positive

- No new asset class in the ledger

### Negative

- A small buyer segment cannot pay

## Relations

- [Derive balances from the ledger](derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md) – Defines the money model this decision relies on.
- [Record refunds as ledger entries](record-refunds-as-ledger-entries_dcdf7b70-7f32-460a-b225-f143e9efd3f6.md) – Defines how refunds enter the ledger.
