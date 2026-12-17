---
id: 5c749faf-6293-4b04-bb66-89af0db0dff8
status: accepted
supersededBy: ""
date: 2026-09-06
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Ship a PWA before native mobile apps

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Native apps were planned for launch, but the team had no mobile release pipeline and the core flows work in a browser.

## Decision

Ship an installable [PWA](https://web.dev/learn/pwa/) with offline product browsing and push notifications where supported. **Do not build native apps before retention is proven**.

## Consequences

### Positive

- One codebase and instant updates

### Negative

- iOS background behavior stays limited

## Relations

- [Build native iOS and Android apps first](build-native-ios-and-android-apps-first_b84d2b83-ebb2-43c6-9340-7bee3027548a.md) – Replaces the native-first plan.
- [Serve one responsive site to every device](serve-one-responsive-site-to-every-device_77af929f-faae-4549-9ef8-c25f7e3202c0.md) – Both rely on a single web codebase.
