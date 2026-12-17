---
id: 1d968bbe-1bcf-458b-8110-1cc8a1b17c75
status: accepted
supersededBy: ""
date: 2026-08-15
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
---

# Sell sponsorship slots per league

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Advertisers wanted association with a league rather than a random match. Per-match inventory was hard to sell and impossible to report cleanly.

## Decision

Sell sponsorship by league and season with one slot per league page and match list. Keep match pages free of per-match sold placements.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Per-match sponsorship | Higher inventory granularity | Hard to sell and report cleanly |
| Programmatic advertising only | Less sales work | Lower rates and less brand control |

## Consequences

### Positive

- Inventory matches how sponsors buy

### Negative

- A league with low traffic is harder to sell

## Relations

- [Add an ad-free subscription tier](add-an-ad-free-subscription-tier_d13745d2-88b1-47c4-9482-a2da1248e8e0.md) – A subscription would reduce ad inventory.
- [Promise a two-second latency SLO](promise-a-two-second-latency-slo_3db28f69-ed44-4985-ab8b-2ec4801884e7.md) – Defines the latency promise this decision must meet.
