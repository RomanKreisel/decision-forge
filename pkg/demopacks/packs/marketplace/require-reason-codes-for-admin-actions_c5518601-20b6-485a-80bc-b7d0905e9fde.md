---
id: c5518601-20b6-485a-80bc-b7d0905e9fde
status: accepted
supersededBy: ""
date: 2026-06-22
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Require reason codes for admin actions

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Support could suspend sellers or release payouts with a free-text note that was often empty.

## Decision

Require a reason code from a fixed list for every privileged action, plus an optional note. The audit log stores the code; the UI suggests the most common codes.

## Consequences

### Positive

- Admin behavior is analyzable

### Negative

- An incomplete code list forces "other"

## Relations

- [Pay sellers weekly](pay-sellers-weekly_16fe60b5-cfdc-4606-a93a-e24a5f4734be.md) – Defines the payout schedule.
