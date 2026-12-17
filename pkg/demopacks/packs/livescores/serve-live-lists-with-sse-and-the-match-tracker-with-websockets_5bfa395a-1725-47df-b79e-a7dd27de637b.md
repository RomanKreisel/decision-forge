---
id: 5bfa395a-1725-47df-b79e-a7dd27de637b
status: accepted
supersededBy: ""
date: 2025-09-17
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# Serve live lists with SSE and the match tracker with WebSockets

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The product has two very different clients: a list of dozens of matches that updates a few times a minute, and a single match tracker where a goal must appear immediately.

The first design used one transport for both, which either wasted sockets on list pages or made the tracker lag behind the list.

## Decision

Use [Server-Sent Events](https://html.spec.whatwg.org/multipage/server-sent-events.html) for score lists and other one-way feeds. Use `WebSockets` only for the in-page match tracker, where the client sends presence and subscription changes.

**Both transports consume the same internal event stream**, so the rendering logic does not depend on the transport.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| One transport everywhere | One client implementation | Either socket cost on list pages or lag on the tracker |
| Long polling | Works through every proxy | Worst latency and connection churn at scale |

## Consequences

### Positive

- List pages no longer hold a WebSocket per tab
- The tracker gets bidirectional control without affecting lists

### Negative

- Two transport implementations to monitor
- Corporate proxies still break SSE in a small number of cases

### Neutral

- The event schema is transport-independent

## Decision Drivers

- A goal must reach the tracker before a television stream does, so the tracker path cannot queue behind list traffic.

- A list page can hold twenty matches without paying for twenty bidirectional connections.

- Shared links open list pages on mobile networks where connection churn is high.

- Corporate proxies and old Android WebViews still mishandle one of the two transports, so a fallback must always exist.

- The team is small; every transport needs an owner, alerts, and a runbook.

- Mobile battery matters: a socket per visible match drains devices during a ninety-minute match.

- The vendor can deliver an event twice, so both transports must tolerate duplicates and out-of-order arrival.

- Cached list pages at the CDN must not depend on a per-user socket to render.

## Migration Plan

1. Add an SSE endpoint that replays the last known state for every subscribed match, keyed by match id and a `Last-Event-ID` cursor.

2. Switch the score list to SSE behind a per-route flag and compare frame counts with the existing polling path.

3. Keep long polling as the fallback for clients that fail the SSE handshake within five seconds.

4. Build the tracker WebSocket handler on the same internal event stream, with one subscription message and one presence message per match.

5. Run both transports in shadow mode for a week and alert when their rendered state diverges for more than two seconds.

6. Canary the tracker to five percent of traffic on one delivery instance, watching the SLO and the disconnect rate.

7. Add dashboards for open connections per instance, reconnect rate, buffer overflows, and frames dropped under backpressure.

8. Remove the long-polling list path only after two full matchdays with no fallback connections above one percent.

9. Load-test with ten thousand concurrent list connections and two thousand tracker sockets per instance before the next cup final.

10. Document the resume protocol for clients so a reconnect never shows a stale score without a timestamp.

## Failure Modes

- A proxy buffers SSE frames; the client sees nothing until the buffer flushes. Mitigation: heartbeat comment every fifteen seconds and a client-side staleness check.

- A browser reaches its per-origin connection limit because several tabs hold list streams. Mitigation: cap streams per tab, close inactive tabs streams on visibility change.

- A half-open WebSocket keeps the server registry entry but delivers nothing. Mitigation: server ping every twenty seconds and a reconnect on missing pong.

- Redis reconnects after a network blip and misses messages. Mitigation: resync from the current match state on every transport reconnect.

- A mobile app is backgrounded and the socket is suspended. Mitigation: reconnect with resume cursor and rely on push for goals while backgrounded.

- A token expires while the stream is open. Mitigation: bounded stream lifetime and a reconnect that refreshes the token.

- A correction event arrives out of order on one transport only. Mitigation: corrections carry the corrected event id and are applied idempotently.

- A CDN edge serves a cached page whose embedded stream token expired. Mitigation: tokens are short-lived and the page reloads the stream without a full reload.

## Rollout and Rollback

- Ship behind two independent flags, one for lists and one for the tracker, so a failure in one does not force the other back.

- Keep the polling implementation compiled in for one release after the rollout completes; rollback is a flag, not a deploy.

- Roll back automatically when the disconnect rate exceeds five percent for ten minutes on a single instance.

- Keep the tracker on WebSockets only after the fallback path has been exercised in production by real proxy failures.

- Record the final transport split in this ADR when the rollout closes, so the next reader does not have to reconstruct it from flags.

## Example

```go
w.Header().Set("Content-Type", "text/event-stream")
fmt.Fprintf(w, "id: %s\ndata: %s\n\n", evt.ID, evt.Payload)
flusher.Flush()
```

## Relations

- [Fan out score updates through Redis pub/sub](fan-out-score-updates-through-redis-pub-sub_1f499c31-9464-40c6-a5ce-4a48aca54667.md) – Both transports consume the same fan-out.
- [Drop stale score frames under backpressure](drop-stale-score-frames-under-backpressure_be3fef65-d40d-4d06-b322-a5bf388ff1c7.md) – The tracker path relies on dropping stale frames.
