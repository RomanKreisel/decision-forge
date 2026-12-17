---
id: 84dfade2-955d-4766-abe8-0a2fabda7422
status: rejected
supersededBy: ""
date: 2025-08-13
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
---

# Build a custom recommendation model for the first version

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A recommendation model was proposed for the home page before the marketplace had enough session data.

## Decision

Do not build a recommendation model in the first version. Use category popularity and recently viewed listings until there is enough data to evaluate a model.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A vendor recommendation service | Works from day one | Per-request cost and data sharing |

## Consequences

### Positive

- No cold-start model to tune

### Negative

- The home page is less personalized
