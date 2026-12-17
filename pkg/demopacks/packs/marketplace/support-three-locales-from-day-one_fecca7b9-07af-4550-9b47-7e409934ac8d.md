---
id: fecca7b9-07af-4550-9b47-7e409934ac8d
status: accepted
supersededBy: ""
date: 2026-10-21
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Support three locales from day one

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Sellers in three markets expect their own language and currency formatting, and retrofitting translations is expensive.

## Decision

Externalize every string from day one and ship English, German, and Dutch. Keep translation key sets identical across locales.

## Consequences

### Positive

- No hard-coded strings to find later

### Negative

- Every new string needs three translations

## Relations

- [Meet WCAG 2.2 AA for buyer flows](meet-wcag-2-2-aa-for-buyer-flows_d8bc1816-8ee5-4b7a-aee4-120f7beb64f8.md) – Every locale ships through the same accessibility gate.
