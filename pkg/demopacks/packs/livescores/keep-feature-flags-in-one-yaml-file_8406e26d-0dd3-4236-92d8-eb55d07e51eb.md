---
id: 8406e26d-0dd3-4236-92d8-eb55d07e51eb
status: accepted
supersededBy: ""
date: 2026-07-31
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
---

# Keep feature flags in one YAML file

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Flags were spread across environment variables and hard-coded dates, which made it impossible to know what was enabled in production.

## Decision

Keep every flag in one versioned YAML file per environment, load it at startup, and log the effective values. Use flags for rollout and kill switches, not for configuration.

## Consequences

### Positive

- The effective configuration is one reviewable file

### Negative

- Changing a flag requires a deploy
- The file grows into a graveyard without cleanup rules

## Relations

- [Shed load at eighty percent CPU](shed-load-at-eighty-percent-cpu_33279a03-327d-4b42-8407-8149fc5e8924.md) – Defines the overload behavior.
