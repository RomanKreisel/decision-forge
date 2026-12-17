---
id: 83dcc5fc-c769-4e28-af31-ddf2063e328a
status: accepted
supersededBy: ""
date: 2025-07-18
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
---

# Validate feed sequences with a per-match state machine

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Out-of-order events produced goals before kickoff and final scores that reverted. The vendor does not guarantee ordering.

## Decision

Keep a per-match state machine that rejects impossible transitions and buffers events for a short window. Flag matches that stay inconsistent instead of publishing a wrong score.

## Consequences

### Positive

- Clients never see impossible match states

### Negative

- Buffering adds a small latency cost on out-of-order events
