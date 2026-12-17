---
id: be3fef65-d40d-4d06-b322-a5bf388ff1c7
status: accepted
supersededBy: ""
date: 2025-12-01
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# Drop stale score frames under backpressure

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

During a busy matchday, slow consumers accumulated frames until memory grew and every subscriber on the instance slowed down.

## Decision

Keep only the latest state per match per connection. When a send buffer is full, drop intermediate frames instead of queueing them, and let the client resync from the current state on reconnect.

## Consequences

### Positive

- One slow client cannot exhaust instance memory
- Slow clients see the latest score, not a backlog

### Negative

- A client may miss an intermediate event
- Clients must tolerate gaps and resync

## Relations

- [Promise a two-second latency SLO](promise-a-two-second-latency-slo_3db28f69-ed44-4985-ab8b-2ec4801884e7.md) – Defines the latency promise this decision must meet.
