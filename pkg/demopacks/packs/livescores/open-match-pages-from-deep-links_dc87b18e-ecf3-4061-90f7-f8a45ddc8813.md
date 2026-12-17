---
id: dc87b18e-ecf3-4061-90f7-f8a45ddc8813
status: accepted
supersededBy: ""
date: 2026-01-15
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
  - name: Seven of Nine
    email: seven.of.nine@united-federation-of-plants.example
    stance: agree
---

# Open match pages from deep links

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Shared links to a match are the main acquisition channel, but the first mobile build sent every link to the match list.

## Decision

Map every public match URL to a deep link that opens the match page when the app is installed and falls back to the web page otherwise. Keep the link stable for the life of the match.

## Consequences

### Positive

- Shared links open the useful page

### Negative

- Link routing depends on app version and platform behavior
