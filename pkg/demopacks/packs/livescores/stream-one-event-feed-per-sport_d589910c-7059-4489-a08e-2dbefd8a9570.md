---
id: d589910c-7059-4489-a08e-2dbefd8a9570
status: accepted
supersededBy: ""
date: 2025-12-16
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
---

# Stream one event feed per sport

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Leagues within a sport share schedule changes and vendor identifiers, and a per-league feed duplicated most of the traffic.

## Decision

Publish one event feed per sport and let clients filter by league. Keep channels for matches separate so fan-out still scales with actual interest.

## Consequences

### Positive

- Fewer channels and less duplicated fan-out

### Negative

- A noisy sport can dominate one feed

## Relations

- [Fan out score updates through Redis pub/sub](fan-out-score-updates-through-redis-pub-sub_1f499c31-9464-40c6-a5ce-4a48aca54667.md) – Defines how updates reach each instance.
