---
id: 7b33a746-cba0-4ad1-9389-2814a8382a23
status: accepted
supersededBy: ""
date: 2026-02-09
decision-makers:
  - name: Nyota Uhura
    email: nyota.uhura@united-federation-of-plants.example
    stance: agree
  - name: Han Solo
    email: han.solo@new-republic.example
    stance: agree
---

# Store receipt images in object storage with immutable retention

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The file share worked in the pilot, but finance auditors asked for object-level immutability and the platform team refused to expose SMB from the container network.

Object storage also removes the single file server from the availability path.

## Decision

Store submitted receipts in an S3-compatible bucket with **object lock and a seven-year retention rule**. Keep only keys and hashes in Postgres. The finance archive consumes an export instead of the live bucket.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Stay on the file share | No new integration | No immutability, SMB exposure, single server |

## Consequences

### Positive

- Auditors get immutable objects and a hash per receipt
- The backend no longer mounts a network share

### Negative

- Retention rules are easy to misconfigure
- Deletion requests need legal review before cleanup

## Relations

- [Keep receipt images on the finance file share](keep-receipt-images-on-the-finance-file-share_c7d4de10-6795-4e66-8f67-0400dd4050e8.md) – Replaces the file share with immutable objects.
- [Use Postgres with Flyway migrations](use-postgres-with-flyway-migrations_b68ae503-fb22-4455-8a3b-33bc5dee9422.md) – Only keys and hashes are stored relationally.
