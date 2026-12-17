---
id: f66c618b-184e-48cd-b61d-95820f4ceedf
status: accepted
supersededBy: ""
date: 2024-06-05
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Use OpenTelemetry for traces and metrics

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Traces stopped at the HTTP boundary, so a slow checkout could not be attributed to a database call, a broker publish, or a downstream provider.

## Decision

Instrument every service with `OpenTelemetry`, propagate trace context across HTTP and broker messages, and export to the platform collector. Keep structured logs correlated by trace id.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Application Insights only | No instrumentation code | No broker trace context and vendor lock-in |
| Prometheus metrics plus plain logs | Cheap | No end-to-end trace of a checkout |

## Consequences

### Positive

- One trace across services and async work
- Vendor-neutral instrumentation

### Negative

- Collector and sampling configuration to own

## Relations

- [Promise a 300 ms search SLO](promise-a-300-ms-search-slo_e91b1e24-afe5-4098-b2ba-e04c7855e3ec.md) – Search latency is measured through this instrumentation.
- [Publish integration events through an outbox and a broker](publish-integration-events-through-an-outbox-and-a-broker_5a659577-6d66-4235-a165-539f44a7ca2a.md) – Defines the event delivery mechanism.
