---
id: 75924ef5-6a4c-44be-8699-2ec5a4d401b2
status: accepted
supersededBy: ""
date: 2026-10-02
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Server-render product pages for search engines

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The SPA rendered an empty shell for crawlers, and product pages were not indexed.

## Decision

Server-render product and category pages with real content and structured data, and hydrate the same markup on the client. Account and checkout flows stay client-rendered.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Client-side rendering with prerendered snapshots | Simpler hosting | Stale content and weak structured data |
| Edge-side rendering | Fast global responses | Another platform and cache layer |

## Consequences

### Positive

- Product pages are indexable

### Negative

- SSR adds a server runtime and cache invalidation
