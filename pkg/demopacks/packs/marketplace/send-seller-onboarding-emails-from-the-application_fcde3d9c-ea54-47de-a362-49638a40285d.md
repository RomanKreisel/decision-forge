---
id: fcde3d9c-ea54-47de-a362-49638a40285d
status: accepted
supersededBy: ""
date: 2025-02-09
decision-makers:
  - name: Isaac
    email: isaac@union.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Send seller onboarding emails from the application

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Onboarding relies on timely reminders, and marketing already runs a campaign tool for buyer communication.

## Decision

Send seller onboarding emails from the application using the transactional email provider, keyed by onboarding state. Buyer marketing stays in the campaign tool.

## Consequences

### Positive

- Onboarding reminders follow the state machine

### Negative

- Two email systems with separate suppression lists
