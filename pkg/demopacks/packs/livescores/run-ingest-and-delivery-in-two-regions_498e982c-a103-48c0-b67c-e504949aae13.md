---
id: 498e982c-a103-48c0-b67c-e504949aae13
status: accepted
supersededBy: ""
date: 2026-05-01
decision-makers:
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
informed:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
---

# Run ingest and delivery in two regions

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The EU launch went well and US traffic arrived through shared links. A single EU region could not meet the two-second SLO for US users during the final of a major tournament.

The vendor delivers events once, so multi-region means one ingest region and read replicas rather than active-active ingest.

## Decision

**Keep ingest in one region as the single writer**, replicate events to a US read region, and run delivery in both regions. Route users to the nearest delivery region and accept a short replication delay for US users.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| One EU region | Cheap and simple | SLO breach for US users |
| Active-active ingest in both regions | No replication lag | Conflict resolution for a single-writer vendor feed |

## Consequences

### Positive

- US users meet the latency SLO
- Ingest correctness stays single-writer

### Negative

- Replication lag shows as a small delay outside the EU
- Two delivery regions double the operational surface

### Neutral

- The event schema needs a replication timestamp

## Relations

- [Launch in the EU before the United States](launch-in-the-eu-before-the-united-states_d76d23e7-6e94-4565-8b2c-6d4a309080dd.md) – The second delivery region supports the US launch.
- [Promise a two-second latency SLO](promise-a-two-second-latency-slo_3db28f69-ed44-4985-ab8b-2ec4801884e7.md) – Defines the latency promise this decision must meet.
