---
id: c38153de-2b0e-48b6-8f90-4795537a01c4
status: accepted
supersededBy: ""
date: 2025-03-04
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
---

# Normalize vendor events into one internal schema

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The vendor payload mixes transport details with domain events and uses league-specific field names. Clients should not learn the vendor format.

## Decision

Define one internal event schema for match state changes and translate at the ingest boundary. **Persist internal events, not vendor payloads**, as the input to fan-out.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Expose the vendor payload to clients | No translation layer | Every client learns vendor quirks |
| Translate inside each client | No shared schema | Duplicated mapping logic per platform |

## Consequences

### Positive

- A second vendor becomes an adapter instead of a rewrite
- Client contracts stay stable

### Negative

- Every vendor quirk needs an explicit mapping

## Relations

- [Key ingest by the vendor event id for idempotency](key-ingest-by-the-vendor-event-id-for-idempotency_46cdc315-21cb-4c9c-a787-a1516f29c08c.md) – Normalized events carry the vendor key.
- [Treat vendor corrections as new events](treat-vendor-corrections-as-new-events_e495f824-dadd-4a06-b6b5-d762c7d48685.md) – Corrections are normalized like any other event.
