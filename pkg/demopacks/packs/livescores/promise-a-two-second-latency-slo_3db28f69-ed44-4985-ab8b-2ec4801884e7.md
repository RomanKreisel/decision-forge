---
id: 3db28f69-ed44-4985-ab8b-2ec4801884e7
status: accepted
supersededBy: ""
date: 2025-01-03
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
informed:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
---

# Promise a two-second latency SLO

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Users compare the app with television, which is often ahead of streaming. A vague "live" claim invites churn on the first visible delay.

## Decision

Publish and measure an end-to-end [SLO](https://sre.google/workbook/implementing-slos/): **95% of score changes visible within two seconds** of the vendor event. Alert on the SLO, not on CPU. Treat a breach as a product incident, not only an infrastructure one.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Best-effort latency | No engineering constraint | No way to tell whether the product is working |

## Consequences

### Positive

- Latency becomes a shared, measurable goal
- Degradations are visible before users complain

### Negative

- Every new feature must fit the budget
- The vendor can breach the SLO without the team controlling it

## Example

```promql
histogram_quantile(0.95,
  sum by (le) (rate(score_visible_seconds_bucket[5m]))) < 2
```

## Relations

- [Use vendor push as primary with a polling fallback](use-vendor-push-as-primary-with-a-polling-fallback_293d7f3c-9c92-4d74-9730-4d7079c54f6e.md) – The ingest transport exists to meet this SLO.
- [Serve live lists with SSE and the match tracker with WebSockets](serve-live-lists-with-sse-and-the-match-tracker-with-websockets_5bfa395a-1725-47df-b79e-a7dd27de637b.md) – The delivery split is measured against this SLO.
