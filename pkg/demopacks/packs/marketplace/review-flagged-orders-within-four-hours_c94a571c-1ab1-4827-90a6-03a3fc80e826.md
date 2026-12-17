---
id: c94a571c-1ab1-4827-90a6-03a3fc80e826
status: accepted
supersededBy: ""
date: 2025-12-06
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Review flagged orders within four hours

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Flagged orders sat in a queue for days, and buyers cancelled while their money was held.

## Decision

Commit to a four-hour review SLA during business hours and eight hours overnight. Auto-release low-risk flags after the SLA; escalate high-value flags to a second reviewer.

## Consequences

### Positive

- Buyers get a bounded hold time
- The queue cannot silently grow

### Negative

- Staffing must cover evenings and weekends
