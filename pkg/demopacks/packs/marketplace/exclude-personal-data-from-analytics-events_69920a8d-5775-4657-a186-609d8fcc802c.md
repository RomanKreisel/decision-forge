---
id: 69920a8d-5775-4657-a186-609d8fcc802c
status: accepted
supersededBy: ""
date: 2025-07-12
decision-makers:
  - name: Hasso Sigbjörnson
    email: hasso.sigbjornson@schnelle-raumverbände.example
    stance: agree
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
---

# Exclude personal data from analytics events

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Clickstream events contained email addresses and free-text search queries, which ended up in the warehouse and in experiment dashboards.

## Decision

Analytics events carry opaque user and session ids only. Free-text queries are hashed or truncated, and **no event may contain an email, address, or payment detail**.

## Consequences

### Positive

- Analytics cannot leak personal data by accident

### Negative

- Some support investigations need a separate, audited path

## Relations

- [Keep feature flags in env-driven JSON](keep-feature-flags-in-env-driven-json_77f85703-e28c-48e2-bf09-2be226722c15.md) – Defines how rollout and experiments are switched.
- [Expose a GDPR data export endpoint](expose-a-gdpr-data-export-endpoint_c64c12b6-a475-4706-ac85-20572160a685.md) – Defines the personal data export process.
