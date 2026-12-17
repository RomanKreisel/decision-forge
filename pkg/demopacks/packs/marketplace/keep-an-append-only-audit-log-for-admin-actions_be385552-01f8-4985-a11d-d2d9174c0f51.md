---
id: be385552-01f8-4985-a11d-d2d9174c0f51
status: accepted
supersededBy: ""
date: 2026-06-15
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Keep an append-only audit log for admin actions

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Admin actions were visible only in application logs that rotated after thirty days.

## Decision

Write every privileged action to an append-only audit log with actor, target, reason code, and timestamp. **Retention is one year and the log is not editable from the app**.

## Consequences

### Positive

- Privileged actions are reviewable

### Negative

- An audit storage and query surface to operate

## Relations

- [Require reason codes for admin actions](require-reason-codes-for-admin-actions_c5518601-20b6-485a-80bc-b7d0905e9fde.md) – Reason codes are what the audit log records.
- [Store secrets in the managed vault](store-secrets-in-the-managed-vault_03f2caa1-cbaf-40d2-9b3c-0b5052c9d858.md) – Vault access changes are audited through the same log.
