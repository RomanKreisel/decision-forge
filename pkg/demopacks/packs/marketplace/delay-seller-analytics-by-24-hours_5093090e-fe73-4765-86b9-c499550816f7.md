---
id: 5093090e-fe73-4765-86b9-c499550816f7
status: accepted
supersededBy: ""
date: 2024-12-20
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
---

# Delay seller analytics by 24 hours

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Seller dashboards queried the transactional database on every page load and slowed checkout during peak hours.

## Decision

Serve seller analytics from a nightly aggregate that is up to 24 hours old and label the data as such. Real-time order counts remain available on the orders page.

## Consequences

### Positive

- Dashboards cannot slow checkout

### Negative

- Sellers see yesterday numbers on the analytics page
