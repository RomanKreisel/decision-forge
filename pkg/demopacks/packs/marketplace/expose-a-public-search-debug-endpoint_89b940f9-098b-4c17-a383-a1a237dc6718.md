---
id: 89b940f9-098b-4c17-a383-a1a237dc6718
status: deprecated
supersededBy: ""
date: 2025-08-26
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Expose a public search debug endpoint

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The debug endpoint returned raw query plans and scores for support investigations and was reachable by any authenticated user.

## Decision

Restrict the endpoint to platform administrators with an audit reason and plan to remove it once the search team has a proper explanation tool.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Logged query plans only | No live endpoint | Slower investigations |

## Consequences

### Positive

- Support keeps a diagnostic tool during the transition

### Negative

- A powerful internal endpoint stays reachable
