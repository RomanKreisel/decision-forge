---
id: a3f20061-d817-42f1-b35d-368c6e2e6bdf
status: accepted
supersededBy: ""
date: 2026-07-01
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
---

# Instrument every service with OpenTelemetry

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Latency debugging required correlating three log formats and guessing where time went between ingest, `Redis`, and the client.

## Decision

Use [OpenTelemetry](https://opentelemetry.io/docs/) traces, metrics, and structured logs with one trace id from vendor event to client delivery. Propagate context through `Redis` messages where possible.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Vendor agent only | No instrumentation code | No broker context and vendor lock-in |
| Structured logs only | Cheap and simple | No end-to-end latency attribution |

## Consequences

### Positive

- End-to-end latency is attributable
- One correlation id across services

### Negative

- Tracing adds overhead and a collector to operate

## Relations

- [Promise a two-second latency SLO](promise-a-two-second-latency-slo_3db28f69-ed44-4985-ab8b-2ec4801884e7.md) – The trace measures this SLO end to end.
- [Fan out score updates through Redis pub/sub](fan-out-score-updates-through-redis-pub-sub_1f499c31-9464-40c6-a5ce-4a48aca54667.md) – Defines how updates reach each instance.
