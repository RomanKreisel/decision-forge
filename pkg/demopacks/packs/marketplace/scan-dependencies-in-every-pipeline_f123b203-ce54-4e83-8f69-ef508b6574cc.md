---
id: f123b203-ce54-4e83-8f69-ef508b6574cc
status: accepted
supersededBy: ""
date: 2026-07-24
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Scan dependencies in every pipeline

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A vulnerable transitive package shipped for six weeks because only one team ran a scanner.

## Decision

Run dependency and container scanning in every pipeline, fail on high-severity findings, and keep an exception list with owner and expiry.

## Consequences

### Positive

- No team can skip the scan

### Negative

- High-severity findings can block an unrelated release
