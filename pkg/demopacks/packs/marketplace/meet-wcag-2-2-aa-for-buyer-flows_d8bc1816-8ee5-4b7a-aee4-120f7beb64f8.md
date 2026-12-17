---
id: d8bc1816-8ee5-4b7a-aee4-120f7beb64f8
status: accepted
supersededBy: ""
date: 2026-10-15
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Meet WCAG 2.2 AA for buyer flows

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Public-sector and accessibility-conscious buyers require an accessible checkout, and the first design failed focus and contrast checks.

## Decision

**Treat [WCAG 2.2 AA](https://www.w3.org/TR/WCAG22/) as a release gate** for buyer flows. Add automated checks and one manual screen-reader pass per release.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Treat accessibility as a later project | Faster first release | Retrofitting cost and excluded users |
| Target WCAG AAA | Strongest accessibility | Disproportionate effort for the first release |

## Consequences

### Positive

- Checkout works with assistive technology

### Negative

- Accessibility work affects component design and test time
