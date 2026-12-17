---
id: 8e3d5230-2073-456d-9448-b54d1cf601a2
status: superseded
supersededBy: "use-opentelemetry-for-traces-and-metrics_f66c618b-184e-48cd-b61d-95820f4ceedf.md"
date: 2024-05-29
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Use Application Insights as the only telemetry

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first services used the hosting platform default and sent requests, dependencies, and exceptions to one vendor.

## Decision

Rely on the platform agent for traces and metrics and do not add a second telemetry stack.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| OpenTelemetry | Broker trace context and vendor neutrality | A collector to operate |
| Prometheus plus plain logs | Cheap | No end-to-end trace |

## Consequences

### Positive

- No instrumentation code in the services

### Negative

- No trace context across the broker
- Vendor-specific query language

## Relations

- [Use OpenTelemetry for traces and metrics](use-opentelemetry-for-traces-and-metrics_f66c618b-184e-48cd-b61d-95820f4ceedf.md) – Superseded by this decision.
