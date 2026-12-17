---
id: dad32e5f-2582-486a-8e51-e5e8ae1e314e
status: accepted
supersededBy: ""
date: 2025-09-14
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
informed:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
notes: |
  This is the most consequential decision in the payments domain; the reconciliation tooling is part of the decision, not a follow-up.
---

# Derive balances from the ledger

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Even with an append-only ledger, a cached balance column drifted whenever a writer failed between the ledger insert and the balance update.

Payouts, buyer refunds, seller fees, and tax withholding all write ledger entries, and each writer had its own idea of how to update the cached balance.

The ledger already contains everything needed to compute a balance. The cached column existed only for read speed.

## Decision

**Treat the ledger as the only source of truth** and derive every balance with a deterministic aggregation. Keep a materialized balance table only as a cache that can be rebuilt from the ledger at any time.

A payout reads the materialized balance inside the payout transaction and re-verifies it against the ledger sum before committing.

Every ledger entry carries an idempotency key, the account, the direction, the amount in minor units, the currency, and the correlation id of the business operation that caused it.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Cached balance column | Fast reads | Drifts on partial failure and hides history |
| Event-sourced account aggregate | Rich history | Projection infrastructure for a problem the ledger already solves |
| External ledger service | Vendor guarantees | Cost, integration, and data residency concerns |

## Consequences

### Positive

- A balance can always be explained by its entries
- A broken cache is rebuilt instead of reconciled by hand
- Refunds, fees, and holds use one money model
- Auditors can replay a seller account from the first entry
- Payout jobs can verify the cache before moving money
- A failed write cannot leave a balance ahead of the ledger

### Negative

- Balance queries aggregate more rows as history grows
- Every writer must use the ledger API, not direct SQL
- Backfills need a rebuild window and a verification step
- Historical currencies require storing the original currency and rate
- The team owns reconciliation tooling instead of trusting a vendor

### Neutral

- The materialized cache can be replaced without changing business logic
- Ledger entries are immutable, so schema changes are additive
- Reporting reads the ledger, not the operational tables

## Ledger Invariants

- Every business operation produces a balanced set of entries whose sum is zero.

- Entry amounts are integers in minor units and never negative; direction is explicit.

- An entry is never updated or deleted; a correction is a new entry that references the corrected one.

- The idempotency key is unique per business operation and account, so a retry cannot double-post.

- A payout entry and its fee entries share one correlation id and one settlement date.

- Currency is stored per entry; cross-currency operations store the rate used and its source.

- A seller account cannot be closed while its ledger sum is non-zero.

## Migration Plan

1. Create the ledger tables next to the existing balance column and dual-write every money path behind a flag.

2. Compare the ledger sum with the cached balance for every active seller and report mismatches without failing writes.

3. Backfill historical orders, refunds, and payouts from the operational tables into ledger entries with a deterministic idempotency key.

4. Switch reads to the derived balance for one internal seller cohort and compare payout outcomes.

5. Enable ledger-derived balances for all sellers and keep the old column read-only for one month.

6. Remove the balance writer, then drop the column after the next reconciliation cycle is clean.

7. Add a nightly check that recomputes balances and alerts on any difference above one minor unit.

## Failure Modes

- A process crashes between the ledger insert and the cache update. Recovery recomputes the cache from the ledger, and the cache is never authoritative.

- A retried payment callback posts twice. The idempotency key rejects the second entry and the caller receives the original result.

- A refund is issued for more than the captured amount. The ledger rejects the entry because the account would go below zero without an explicit overdraft record.

- A currency rate changes between authorization and capture. The capture stores the rate and the original amount; the difference is an explicit ledger entry, not silent rounding.

- A payout batch runs while a refund is in flight. The payout re-verifies the balance inside its transaction and defers the seller to the next batch.

## Rollout and Rollback

- Ship dual writes first; reads stay on the old balance column until reconciliation is clean for two weeks.

- Keep the old balance column updated during the transition so a rollback is a flag change, not a data restore.

- Roll back on any reconciliation difference above one minor unit that cannot be explained by a known operation.

- Remove the rollback path only after the first quarter close with an audited ledger.

## Example

```sql
ALTER TABLE ledger_entries
  ADD CONSTRAINT ledger_entries_non_zero
  CHECK (amount_minor <> 0);

SELECT account_id, sum(direction * amount_minor) AS balance_minor
FROM ledger_entries
GROUP BY account_id;
```

## Relations

- [Record refunds as ledger entries](record-refunds-as-ledger-entries_dcdf7b70-7f32-460a-b225-f143e9efd3f6.md) – Refunds are one of the money movements the ledger derives from.
- [Pay sellers weekly](pay-sellers-weekly_16fe60b5-cfdc-4606-a93a-e24a5f4734be.md) – Payouts read and verify the derived balance.
