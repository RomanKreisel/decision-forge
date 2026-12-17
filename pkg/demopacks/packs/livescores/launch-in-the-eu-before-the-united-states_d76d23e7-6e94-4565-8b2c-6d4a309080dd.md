---
id: d76d23e7-6e94-4565-8b2c-6d4a309080dd
status: accepted
supersededBy: ""
date: 2024-12-19
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
informed:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
---

# Launch in the EU before the United States

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The vendor contract grants EU redistribution first; US rights cost three times as much and require state-by-state legal review.

The team is in Berlin, the latency budget is easier to meet from one EU region, and the first sponsor sells in the DACH market.

## Decision

Launch with EU leagues and EU hosting. **Treat the United States as a separate market entry** with its own rights, legal, and latency plan rather than an extension of the EU deployment.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Global launch | One product story | Rights cost and legal review before any revenue |

## Consequences

### Positive

- Rights and hosting costs stay small
- One timezone and one legal regime at launch

### Negative

- US users arrive through VPNs and get a degraded experience
- A second launch is a second project

### Neutral

- The internal event schema is market-neutral from the start

## Relations

- [Run ingest and delivery in two regions](run-ingest-and-delivery-in-two-regions_498e982c-a103-48c0-b67c-e504949aae13.md) – The US launch is planned as a second delivery region.
- [License play-by-play data from one vendor](license-play-by-play-data-from-one-vendor_d6e1178f-46d9-4acc-8431-8ae86d141d9b.md) – Rights are granted per region.
