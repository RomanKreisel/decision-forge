---
id: b84d2b83-ebb2-43c6-9340-7bee3027548a
status: superseded
supersededBy: "ship-a-pwa-before-native-mobile-apps_5c749faf-6293-4b04-bb66-89af0db0dff8.md"
date: 2026-08-31
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Build native iOS and Android apps first

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The founding plan assumed app-store presence was required for a marketplace to feel legitimate.

## Decision

Build native apps before the web experience and treat the browser as a marketing site.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A PWA first | One codebase and instant updates | Limited iOS background behavior |
| Flutter for both apps | One mobile codebase | A second UI stack and plugin risk |

## Consequences

### Positive

- Store presence and native performance

### Negative

- Two codebases and review cycles before the marketplace is validated

## Relations

- [Ship a PWA before native mobile apps](ship-a-pwa-before-native-mobile-apps_5c749faf-6293-4b04-bb66-89af0db0dff8.md) – Superseded by this decision.
