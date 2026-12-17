---
id: 6ab94184-e5b4-4340-a47b-4603930b35f0
status: superseded
supersededBy: "buy-a-tax-engine-instead-of-building-one_752ad95b-68eb-4bc1-8f5d-3f1c3259aa0f.md"
date: 2025-11-04
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Hard-code VAT rates per country

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

At launch the marketplace sold in three countries with simple standard rates.

## Decision

Store a rate per country and category in configuration and compute tax in the order service.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Buy a tax engine | Rules maintained by specialists | Per-transaction cost |
| A finance-maintained rate table | No vendor | Still wrong for category exceptions |

## Consequences

### Positive

- No vendor and no per-transaction fee

### Negative

- Category exceptions and rate changes need a deploy
- A wrong rate is a compliance issue

## Relations

- [Buy a tax engine instead of building one](buy-a-tax-engine-instead-of-building-one_752ad95b-68eb-4bc1-8f5d-3f1c3259aa0f.md) – Superseded by this decision.
