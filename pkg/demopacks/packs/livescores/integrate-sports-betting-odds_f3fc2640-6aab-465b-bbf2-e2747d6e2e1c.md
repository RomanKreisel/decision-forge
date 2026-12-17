---
id: f3fc2640-6aab-465b-bbf2-e2747d6e2e1c
status: rejected
supersededBy: ""
date: 2024-12-04
decision-makers:
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
  - name: Mario de Monti
    email: mario.de.monti@schnelle-raumverbände.example
    stance: agree
notes: |
  Revisited once after the first sponsorship quarter; the answer did not change.
---

# Integrate sports betting odds

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Betting integrations pay well, and two affiliates approached the team. Several target markets restrict advertising gambling products to minors, and the score product is used in schools.

## Decision

**Do not integrate odds, betting affiliates, or gambling placements**. Keep the product free of betting content regardless of revenue.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Odds behind an age gate on a separate site | Keeps the score product clean | A second brand and licensing regime |

## Consequences

### Positive

- No gambling licensing or age-gating work

### Negative

- A meaningful revenue stream is left on the table

## Relations

- [Sell sponsorship slots per league](sell-sponsorship-slots-per-league_1d968bbe-1bcf-458b-8110-1cc8a1b17c75.md) – Both are revenue options; only sponsorship was accepted.
- [Give the free tier away with advertising](give-the-free-tier-away-with-advertising_d6b15a9b-4a0e-4c8a-850f-fdee814c9748.md) – Betting would change the free product promise.
