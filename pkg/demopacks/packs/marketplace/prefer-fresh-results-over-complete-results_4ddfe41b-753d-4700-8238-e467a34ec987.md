---
id: 4ddfe41b-753d-4700-8238-e467a34ec987
status: accepted
supersededBy: ""
date: 2025-05-28
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Prefer fresh results over complete results

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Index lag showed sold-out products and hid new listings during peak hours.

## Decision

Accept eventual completeness: publish catalog changes to search first, and tolerate a brief window where a listing is missing rather than showing stale stock. Monitor lag as an SLO.

## Consequences

### Positive

- Search reflects stock changes quickly

### Negative

- New listings can briefly be unfindable
