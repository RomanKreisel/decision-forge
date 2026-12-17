---
id: 1f499c31-9464-40c6-a5ce-4a48aca54667
status: accepted
supersededBy: ""
date: 2025-10-17
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
---

# Fan out score updates through Redis pub/sub

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Every API instance needs the same event stream, and polling Postgres from each instance would multiply load with the number of pods.

## Decision

Publish internal events to `Redis` channels keyed by match and league, and let each instance subscribe to the channels its connections need. Redis is not the system of record; a missed message is recovered from Postgres on reconnect.

## Consequences

### Positive

- Fan-out cost is independent of subscriber count
- Instances scale without database fan-out

### Negative

- Redis is another availability dependency
- Pub/sub has no replay, so reconnect logic matters

## Example

```go
pubsub := rdb.Subscribe(ctx, "match:"+matchID)
defer pubsub.Close()
for msg := range pubsub.Channel() {
    publish(msg.Payload)
}
```

## Relations

- [Serve live lists with SSE and the match tracker with WebSockets](serve-live-lists-with-sse-and-the-match-tracker-with-websockets_5bfa395a-1725-47df-b79e-a7dd27de637b.md) – Defines the client delivery transport.
- [Shed load at eighty percent CPU](shed-load-at-eighty-percent-cpu_33279a03-327d-4b42-8407-8149fc5e8924.md) – Defines the overload behavior.
