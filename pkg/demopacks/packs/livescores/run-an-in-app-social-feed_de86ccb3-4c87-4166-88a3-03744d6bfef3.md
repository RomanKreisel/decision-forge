---
id: de86ccb3-4c87-4166-88a3-03744d6bfef3
status: deprecated
supersededBy: ""
date: 2026-03-02
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
---

# Run an in-app social feed

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A match comment feed was added to increase session length. Moderation cost grew faster than engagement, and abuse reports landed on the two-person support team.

## Decision

Freeze the social feed in read-only mode for existing threads and remove posting. Do not add social features to the roadmap without a moderation plan and staffing.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Match notifications without comments | Engagement without moderation | Less session time |
| A moderated community only for verified fans | Higher quality discussion | Identity checks and moderator staffing |

## Consequences

### Positive

- Moderation load stops growing

### Negative

- Existing threads become a read-only archive

## Relations

- [Send push notifications through FCM and APNs directly](send-push-notifications-through-fcm-and-apns-directly_b8cd67ed-731c-4262-b57f-5fc8e6fa6294.md) – Notifications cover engagement without moderation.
