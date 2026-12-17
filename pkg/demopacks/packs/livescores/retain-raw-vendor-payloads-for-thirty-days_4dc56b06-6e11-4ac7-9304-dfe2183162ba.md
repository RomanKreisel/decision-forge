---
id: 4dc56b06-6e11-4ac7-9304-dfe2183162ba
status: accepted
supersededBy: ""
date: 2025-07-03
decision-makers:
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# Retain raw vendor payloads for thirty days

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

When a score looked wrong, the team could not prove whether the vendor sent a bad event or the mapping lost information.

## Decision

Write every raw vendor payload to object storage with a thirty-day lifecycle and the vendor event id as the key. Keep it out of the hot path and out of client responses.

## Consequences

### Positive

- Disputes and mapping bugs are diagnosable

### Negative

- Storage and access control for a second copy of the data

## Relations

- [Normalize vendor events into one internal schema](normalize-vendor-events-into-one-internal-schema_c38153de-2b0e-48b6-8f90-4795537a01c4.md) – Defines the internal event contract.
- [Shed load at eighty percent CPU](shed-load-at-eighty-percent-cpu_33279a03-327d-4b42-8407-8149fc5e8924.md) – Defines the overload behavior.
