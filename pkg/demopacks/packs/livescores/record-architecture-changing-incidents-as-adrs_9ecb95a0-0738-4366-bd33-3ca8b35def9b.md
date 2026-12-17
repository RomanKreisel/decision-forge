---
id: 9ecb95a0-0738-4366-bd33-3ca8b35def9b
status: accepted
supersededBy: ""
date: 2026-11-14
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# Record architecture-changing incidents as ADRs

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Two incidents changed the ingest design, but the reasoning lived only in postmortems and chat threads.

## Decision

When an incident changes an architectural rule, open an ADR that captures the new rule and links the postmortem. Do not use ADRs for routine incident notes.

## Consequences

### Positive

- Incident-driven design changes keep their rationale

### Negative

- Every serious incident now has a documentation follow-up
