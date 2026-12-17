---
id: 85a2423b-2996-4d6f-9cfd-dc35fcacf463
status: accepted
supersededBy: ""
date: 2024-12-01
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Moderate the first listings of a new seller

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

New accounts published prohibited items before any automated classifier had enough signals to act.

## Decision

Hold the first five listings of a new seller for manual moderation, then rely on automated classification plus sampling. Repeat offenders return to manual review.

## Consequences

### Positive

- A cheap gate against throwaway accounts

### Negative

- New sellers wait before their catalog goes live
