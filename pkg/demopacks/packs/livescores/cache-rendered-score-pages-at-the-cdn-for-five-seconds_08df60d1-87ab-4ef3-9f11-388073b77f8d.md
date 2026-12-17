---
id: 08df60d1-87ab-4ef3-9f11-388073b77f8d
status: accepted
supersededBy: ""
date: 2025-10-02
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Seven of Nine
    email: seven.of.nine@united-federation-of-plants.example
    stance: agree
---

# Cache rendered score pages at the CDN for five seconds

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Most traffic arrives in the first seconds after a goal. Serving every request from origin made the latency SLO depend on database load.

## Decision

Cache rendered score pages at the `CDN` for five seconds with a stale-while-revalidate window. Invalidate by match id on correction events, and keep personalized content out of the cached document.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| No CDN caching | Always fresh | Every goal spike hits the origin |
| Cache API responses for one second | Fresher data | Still origin-bound and harder to invalidate |

## Consequences

### Positive

- Traffic spikes become cache hits
- Origin load is predictable on matchdays

### Negative

- Up to five seconds of staleness on a cold cache
- Invalidation is an extra correctness path

## Relations

- [Serve live lists with SSE and the match tracker with WebSockets](serve-live-lists-with-sse-and-the-match-tracker-with-websockets_5bfa395a-1725-47df-b79e-a7dd27de637b.md) – Cached pages and live streams serve different paths.
- [Promise a two-second latency SLO](promise-a-two-second-latency-slo_3db28f69-ed44-4985-ab8b-2ec4801884e7.md) – Defines the latency promise this decision must meet.
