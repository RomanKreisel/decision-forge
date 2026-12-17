---
id: 027af43c-4384-48c4-8754-ed0f1ba3d2d1
status: deprecated
supersededBy: ""
date: 2026-01-31
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# Serve partner data through a public v1 REST API

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Three media partners wanted scores for their widgets, and a public API was the fastest integration path.

## Decision

Keep the v1 partner API available to existing keys only. New partners use the signed event export, and the v1 API is removed when the last contract ends.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| No partner API at all | Smallest surface | Media partners cannot embed scores |

## Consequences

### Positive

- Existing widgets keep working during the transition

### Negative

- A public, unversioned consumer of internal fields remains in the attack surface
