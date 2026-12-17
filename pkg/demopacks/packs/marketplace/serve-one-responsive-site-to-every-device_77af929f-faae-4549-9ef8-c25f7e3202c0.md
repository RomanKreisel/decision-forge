---
id: 77af929f-faae-4549-9ef8-c25f7e3202c0
status: accepted
supersededBy: ""
date: 2026-09-19
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Serve one responsive site to every device

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The separate mobile site had its own templates and lagged the desktop experience by weeks.

## Decision

Serve one responsive application to every device and retire the separate mobile site. Test the three breakpoints in CI screenshots.

## Consequences

### Positive

- One implementation of every flow

### Negative

- Heavy pages need discipline on low-end devices
