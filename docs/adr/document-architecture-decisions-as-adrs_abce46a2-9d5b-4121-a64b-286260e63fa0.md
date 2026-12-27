---
id: abce46a2-9d5b-4121-a64b-286260e63fa0
status: accepted
supersededBy: ""
date: 2026-05-16
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Process
  - Data
---

# Document Architecture Decisions as ADRs

## Context

The project needs a structured way to record architectural decisions. Without a consistent format, decisions are made implicitly or not documented at all. They end up in meeting notes and chat messages. Future contributors, or the same developer months later, cannot see why a decision was made or what constraints applied.

## Decision

The DecisionForge project documents all architectural decisions as Architecture Decision Records (ADRs). They follow the template in `docs/adr/templates/adr-template.md`. Each ADR covers:

- The **context** that led to the decision
- The **decision** itself
- **Alternatives considered** with the reason each was rejected
- **Consequences** (positive, negative, and neutral)

ADRs are stored in `docs/adr/`. Filenames follow the convention `<kebab-case-title>_<uuid>.md`. ADRs are version-controlled alongside the code.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Informal documentation (wiki, README) | Low friction; no format constraints | Not versioned; easily outdated; no structure; hard to find |
| No documentation | Zero effort | Knowledge loss; repeated debates; onboarding friction |
| Decision log in issue tracker | Chronological; linked to work items | Not co-located with code; hard to reference; no structure |

## Consequences

### Positive

- Decisions can be traced with their rationale and context
- Alternatives and trade-offs are explicitly recorded
- ADRs are versioned alongside the code. A checkout at any point shows the decisions in effect
- The pattern scales from one developer to a whole team

### Negative

- Writing ADRs takes time that could be spent coding
- A decision documented after implementation may not match what was actually built

### Neutral

- ADR maintenance becomes part of the development workflow
- Not every decision needs an ADR — only architectural or consequential ones
