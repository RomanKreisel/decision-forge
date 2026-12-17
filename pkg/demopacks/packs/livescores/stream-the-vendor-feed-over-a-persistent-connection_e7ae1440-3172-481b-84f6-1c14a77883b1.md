---
id: e7ae1440-3172-481b-84f6-1c14a77883b1
status: superseded
supersededBy: "use-vendor-push-as-primary-with-a-polling-fallback_293d7f3c-9c92-4d74-9730-4d7079c54f6e.md"
date: 2025-04-19
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
---

# Stream the vendor feed over a persistent connection

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The two-second SLO made polling unusable, and the vendor shipped a websocket stream with the same entitlement.

## Decision

Consume the vendor websocket stream as the primary transport, reconnect with backoff, and keep the last seen event id to resume without gaps.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Use signed vendor webhooks as primary | A different delivery path than the socket | Signature rotation and a new endpoint |
| Keep polling with a shorter interval | No new protocol | Cannot meet the latency promise |

## Consequences

### Positive

- Latency drops to the vendor push interval
- No per-match polling cost

### Negative

- Reconnects and gaps become the team problem
- One long-lived connection per feed shard

## Relations

- [Use vendor push as primary with a polling fallback](use-vendor-push-as-primary-with-a-polling-fallback_293d7f3c-9c92-4d74-9730-4d7079c54f6e.md) – Superseded by this decision.
- [Promise a two-second latency SLO](promise-a-two-second-latency-slo_3db28f69-ed44-4985-ab8b-2ec4801884e7.md) – Defines the latency promise this decision must meet.
- [Serve live lists with SSE and the match tracker with WebSockets](serve-live-lists-with-sse-and-the-match-tracker-with-websockets_5bfa395a-1725-47df-b79e-a7dd27de637b.md) – Defines the client delivery transport.
