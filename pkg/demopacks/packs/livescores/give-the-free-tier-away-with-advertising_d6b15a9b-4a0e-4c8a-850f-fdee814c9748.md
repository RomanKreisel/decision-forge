---
id: d6b15a9b-4a0e-4c8a-850f-fdee814c9748
status: accepted
supersededBy: ""
date: 2024-11-04
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
---

# Give the free tier away with advertising

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Live scores are a high-traffic, low-intent product. Charging for them before the audience exists would cap growth, and the first sponsor conversation already covered the infrastructure bill for a quarter.

## Decision

Keep scores free for everyone and fund the service with display advertising sold directly. **Do not build a subscription tier** until the audience and advertiser demand justify it.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Subscription from day one | Predictable revenue, no ad tech | Most users check scores a few times a week and will not pay |

## Consequences

### Positive

- No paywall in the acquisition funnel
- Sponsors can be sold per league

### Negative

- Ad-blocking directly reduces revenue
- Ad latency competes with the score latency budget

## Relations

- [Sell sponsorship slots per league](sell-sponsorship-slots-per-league_1d968bbe-1bcf-458b-8110-1cc8a1b17c75.md) – Advertising is sold through this inventory.
- [Add an ad-free subscription tier](add-an-ad-free-subscription-tier_d13745d2-88b1-47c4-9482-a2da1248e8e0.md) – An alternative revenue model that is still a proposal.
