---
id: 0fee4811-aa77-48c8-a76f-f4d1c4c8b568
status: rejected
supersededBy: ""
date: 2025-02-17
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
---

# Collect scores directly from club APIs

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Several clubs publish undocumented JSON endpoints. Scraping them looked cheaper than a data contract.

## Decision

**Do not build crawlers against club endpoints**. They change without notice, carry no redistribution rights, and cannot guarantee coverage or corrections.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Crowd-source scores from users | Cheap coverage | Unverifiable data and moderation load |

## Consequences

### Positive

- No maintenance burden for dozens of brittle scrapers

### Negative

- The team pays for data it could sometimes see for free

## Relations

- [Fan out score updates through Redis pub/sub](fan-out-score-updates-through-redis-pub-sub_1f499c31-9464-40c6-a5ce-4a48aca54667.md) – Defines how updates reach each instance.
- [Publish score corrections as timestamped updates](publish-score-corrections-as-timestamped-updates_cdfe13c4-9361-430a-a8b7-d91559ed7854.md) – Defines how corrections are presented.
