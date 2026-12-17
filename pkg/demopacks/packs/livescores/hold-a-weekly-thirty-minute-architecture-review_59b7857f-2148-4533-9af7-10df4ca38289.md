---
id: 59b7857f-2148-4533-9af7-10df4ca38289
status: accepted
supersededBy: ""
date: 2026-09-29
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
---

# Hold a weekly thirty-minute architecture review

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Decisions were made in pull request comments and rediscovered weeks later. A short recurring slot was cheaper than a review board.

## Decision

Hold one thirty-minute review per week for open proposed ADRs and cross-team changes, with a written agenda and a decision or explicit deferral for each item.

## Consequences

### Positive

- Proposed ADRs do not stall silently

### Negative

- A recurring meeting on a small team

## Relations

- [Promise a two-second latency SLO](promise-a-two-second-latency-slo_3db28f69-ed44-4985-ab8b-2ec4801884e7.md) – Defines the latency promise this decision must meet.
- [Fan out score updates through Redis pub/sub](fan-out-score-updates-through-redis-pub-sub_1f499c31-9464-40c6-a5ce-4a48aca54667.md) – Defines how updates reach each instance.
