---
id: f4f1ea6b-52d9-4966-b2ff-4897129d853a
status: accepted
supersededBy: ""
date: 2026-09-25
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Serve responsive images from the image CDN

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Full-size seller photos were downloaded on phones and dominated page weight.

## Decision

Request width-appropriate variants from the image `CDN` with srcset and lazy loading. **Never serve an original upload in a listing card**.

## Consequences

### Positive

- Page weight scales with the device

### Negative

- A variant pipeline and cache purge path

## Relations

- [Keep card data out of scope with hosted fields](keep-card-data-out-of-scope-with-hosted-fields_462501a5-90d0-4f50-9c21-e1add697cfd4.md) – Defines the payment data boundary.
