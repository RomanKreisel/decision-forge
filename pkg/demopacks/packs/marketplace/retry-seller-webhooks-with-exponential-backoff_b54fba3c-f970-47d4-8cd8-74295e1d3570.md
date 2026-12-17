---
id: b54fba3c-f970-47d4-8cd8-74295e1d3570
status: accepted
supersededBy: ""
date: 2025-01-21
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Retry seller webhooks with exponential backoff

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A seller endpoint that was down for ten minutes lost every order event, and replay had to be done by hand.

## Decision

Retry webhook deliveries with exponential backoff for 24 hours, sign every request, and expose a delivery log with manual replay. Disable an endpoint after sustained failures.

## Consequences

### Positive

- Transient seller outages no longer lose events

### Negative

- A delivery log and replay UI to maintain
