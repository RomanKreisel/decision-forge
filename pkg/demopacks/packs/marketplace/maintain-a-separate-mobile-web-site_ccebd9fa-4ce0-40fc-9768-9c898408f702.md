---
id: ccebd9fa-4ce0-40fc-9768-9c898408f702
status: superseded
supersededBy: "serve-one-responsive-site-to-every-device_77af929f-faae-4549-9ef8-c25f7e3202c0.md"
date: 2026-09-13
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Maintain a separate mobile web site

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Most early traffic came from phones, and a dedicated mobile site was the fastest way to improve it.

## Decision

Build and maintain a separate mobile-optimized site with its own templates.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| One responsive site | One implementation of every flow | Heavy pages need low-end device discipline |
| A PWA on the main domain | Installable and cached | Not a separate site by design |

## Consequences

### Positive

- Fast mobile-specific iteration

### Negative

- Two implementations of every feature

## Relations

- [Serve one responsive site to every device](serve-one-responsive-site-to-every-device_77af929f-faae-4549-9ef8-c25f7e3202c0.md) – Superseded by this decision.
