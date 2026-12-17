---
id: 5d2689dc-3ad5-4b32-9452-cec88f31bc5f
status: superseded
supersededBy: "keep-an-append-only-ledger_7b05c4cc-ddb8-4386-b55f-34f383f36245.md"
date: 2025-09-01
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Keep account balances in a table

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first payout process read a balance column that was updated by every order and refund.

## Decision

Maintain one balance row per seller and update it inside the same transaction as the money movement.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Append-only ledger | Full history and reconstructible balances | More rows per money movement |
| Event sourcing for accounts | Rich history | Projection infrastructure for a solved problem |

## Consequences

### Positive

- Cheap reads for the payout job

### Negative

- Every new money path must update the same row
- No history of how a balance was reached

## Relations

- [Keep an append-only ledger](keep-an-append-only-ledger_7b05c4cc-ddb8-4386-b55f-34f383f36245.md) – Superseded by this decision.
- [Derive balances from the ledger](derive-balances-from-the-ledger_dad32e5f-2582-486a-8e51-e5e8ae1e314e.md) – Defines the money model this decision relies on.
- [Pay sellers weekly](pay-sellers-weekly_16fe60b5-cfdc-4606-a93a-e24a5f4734be.md) – Defines the payout schedule.
