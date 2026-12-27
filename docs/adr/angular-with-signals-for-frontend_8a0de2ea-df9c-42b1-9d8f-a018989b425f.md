---
id: 8a0de2ea-df9c-42b1-9d8f-a018989b425f
status: accepted
supersededBy: ""
date: 2026-05-16
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Technology
  - UX
  - Operations
---

# Angular with Signals for Frontend

## Context

The frontend needs to provide a modern web UI for creating, editing, browsing, and reviewing ADRs. The primary developer has a lot of experience with Angular and TypeScript. The framework should support large application structure and provide built-in routing, forms, an HTTP client, and dependency injection. It should not require third-party libraries for core functionality.

## Decision

Use **Angular** (with Signals) as the frontend framework, with **TypeScript**.

Angular 17+ Signals remove the previous complexity around change detection and zone.js. The framework provides a complete, opinionated toolkit for building the ADR management UI: router, reactive forms, HTTP client, DI container, and CLI tooling. This reduces the number of choices a solo developer must make.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| React + TanStack Router | Largest ecosystem; flexible | No built-in structure; too many library choices; hooks complexity |
| Vue 3 (Composition API) | A good middle ground; less boilerplate | Angular offers more built-in structure and enterprise features |
| Svelte 5 (Runes) | Minimal code; no virtual DOM; fast bundles | Young ecosystem; less IDE tooling; fewer UI libraries |

## Consequences

### Positive

- Developer is immediately productive — no framework learning curve
- Signals make reactivity explicit and performant
- Built-in router, forms, HTTP, and DI reduce third-party dependencies
- Strong typing end-to-end with TypeScript

### Negative

- Larger initial bundle size compared to Svelte or Solid
- Angular's opinionated structure can make certain patterns (such as form validation, state management) more verbose

### Neutral

- Migration away from Angular would be costly, but this is not a current concern

## Relations

- [serverless-first-backend-architecture](serverless-first-backend-architecture_d315dae6-64f2-4bc2-8792-3c59de480764.md) – Go backend architecture and RESTful API
- [openid-connect-authentication-with-bff-pattern](openid-connect-authentication-with-bff-pattern_af5489ce-918b-43cd-ad23-869b2e9bb7d3.md) – BFF pattern for secure authentication
