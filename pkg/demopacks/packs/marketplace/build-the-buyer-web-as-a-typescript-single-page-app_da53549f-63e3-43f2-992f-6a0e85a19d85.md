---
id: da53549f-63e3-43f2-992f-6a0e85a19d85
status: accepted
supersededBy: ""
date: 2026-08-18
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Build the buyer web as a TypeScript single-page app

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The buyer web is highly interactive: filters, cart, and checkout. Server-rendered pages were slow to iterate and the team had deep TypeScript experience.

## Decision

Build the buyer web as an Angular single-page app with a BFF, **server-side rendering for product pages**, and route-level code splitting.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| A server-rendered application only | Simple SEO and caching | Weak interactivity for cart and filters |
| Blazor WebAssembly | One language with the backend | Heavy payload and a smaller hiring pool |

## Consequences

### Positive

- Rich interactions with one language for the team

### Negative

- SEO depends on the SSR path being correct

## Relations

- [Server-render product pages for search engines](server-render-product-pages-for-search-engines_75924ef5-6a4c-44be-8699-2ec5a4d401b2.md) – SSR covers the SEO gap of the SPA.
- [Meet WCAG 2.2 AA for buyer flows](meet-wcag-2-2-aa-for-buyer-flows_d8bc1816-8ee5-4b7a-aee4-120f7beb64f8.md) – Buyer flows are the accessibility gate.
