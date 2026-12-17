---
id: 1f49e9a5-692e-4fc9-93fa-af986247308b
status: deprecated
supersededBy: ""
date: 2026-10-27
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Ship no dark mode in the first version

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Dark mode was requested repeatedly, and the first implementation duplicated every color token.

## Decision

Keep the light theme only and remove the half-finished dark theme to avoid shipping inconsistent contrast. Revisit with a token-based theme.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Ship dark mode with token-based theming | Meets user expectations | Contrast and accessibility testing for two themes |
| Follow the system theme only | Less UI work | Half the users get a theme nobody designed |

## Consequences

### Positive

- One theme to test for contrast and accessibility

### Negative

- Dark-mode users are disappointed
