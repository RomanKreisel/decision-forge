---
id: aa63323a-2fdb-42a0-95c3-bf5806b1a09c
status: accepted
supersededBy: ""
date: 2025-05-09
decision-makers:
  - name: Jean-Luc Picard
    email: jean-luc.picard@united-federation-of-plants.example
    stance: agree
informed:
  - name: Ed Mercer
    email: ed.mercer@union.example
---

# Ship a responsive PWA instead of native apps

<!-- DEMO CONTENT (recipe-box): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Cooking happens in a browser tab next to other recipes, and the team has no mobile release pipeline. A native app would double the surface before retention is proven.

## Decision

Ship a responsive web app with an installable manifest and an offline read-only cache of saved recipes. **Do not build native apps in the first year**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Native iOS and Android apps | Store presence and better offline behavior | Two codebases, review cycles, and a team that does not exist |

## Consequences

### Positive

- One codebase and one release process
- Users can install the planner without an app store

### Negative

- Offline writes are unreliable on iOS
- No store presence for discovery

## Relations

- [Add full-text search in the first release](add-full-text-search-in-the-first-release_e8c8c7f3-3caa-4c0d-9130-3ab157ba5668.md) – Both were deferred to keep the first release small.
