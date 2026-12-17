---
id: 0e3bf0e0-5bbf-4f82-8b51-4c886213493a
status: accepted
supersededBy: ""
date: 2026-05-21
decision-makers:
  - name: Jadzia Dax
    email: jadzia.dax@united-federation-of-plants.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Classify prohibited content automatically

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Manual moderation could not keep up with listing volume, and prohibited categories slipped through during nights and weekends.

## Decision

Run an automated classifier on every new listing and image, block high-confidence violations, and route uncertain results to human review. Log every decision with the model version.

## Consequences

### Positive

- Coverage outside business hours

### Negative

- False positives block legitimate listings
