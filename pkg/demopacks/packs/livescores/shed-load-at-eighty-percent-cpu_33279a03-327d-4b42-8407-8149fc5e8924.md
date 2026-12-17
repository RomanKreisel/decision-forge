---
id: 33279a03-327d-4b42-8407-8149fc5e8924
status: accepted
supersededBy: ""
date: 2026-06-15
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# Shed load at eighty percent CPU

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

During a cup final the API accepted more work than it could finish, and every request became slow instead of a few failing fast.

## Decision

**Return 503 with Retry-After** when sustained CPU passes eighty percent, and keep health checks and static assets exempt. Shedding is preferable to a latency collapse across the whole instance.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Queue every request | No visible errors | Latency collapses for everyone |
| Autoscale on CPU only | More capacity | Scaling lags the spike and costs money |

## Consequences

### Positive

- Remaining requests keep meeting the SLO
- Clients can back off deliberately

### Negative

- Some users see an error while capacity remains

## Relations

- [Promise a two-second latency SLO](promise-a-two-second-latency-slo_3db28f69-ed44-4985-ab8b-2ec4801884e7.md) – Shedding protects the SLO for admitted requests.
- [Serve live lists with SSE and the match tracker with WebSockets](serve-live-lists-with-sse-and-the-match-tracker-with-websockets_5bfa395a-1725-47df-b79e-a7dd27de637b.md) – Defines the client delivery transport.
