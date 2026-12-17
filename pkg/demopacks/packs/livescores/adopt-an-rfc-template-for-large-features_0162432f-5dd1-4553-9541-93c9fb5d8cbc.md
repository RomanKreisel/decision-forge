---
id: 0162432f-5dd1-4553-9541-93c9fb5d8cbc
status: proposed
supersededBy: ""
date: 2026-10-14
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
---

# Adopt an RFC template for large features

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Large features currently start in chat and only become ADRs after the design is settled, which is too late for early architectural feedback.

## Decision

Proposal: add a lightweight RFC template for features that cross two or more services, and let the resulting decisions become ADRs. Keep RFCs out of the ADR corpus.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| ADRs only | One document type | Design feedback arrives after the expensive choices |

## Consequences

### Positive

- Design review starts before implementation

### Negative

- Two document types to maintain and teach
