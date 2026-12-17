---
id: a2442105-bbfe-4c9b-bdbd-48662d5f4c83
status: superseded
supersededBy: "store-seller-media-in-blob-storage_6e690af7-9cab-47d8-94fa-de8b051d1ae6.md"
date: 2024-10-10
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Store seller media on the web server disk

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first seller upload form wrote images to a shared disk mounted on every application instance.

## Decision

Write uploads to the shared disk and serve them through the application.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Blob storage with signed uploads | Stateless application instances | A storage policy to manage |
| A shared network file system | No new service | State and a single point of failure |

## Consequences

### Positive

- No storage service to configure

### Negative

- Deploys depend on the shared mount
- Backups copy user content with the app

## Relations

- [Store seller media in blob storage](store-seller-media-in-blob-storage_6e690af7-9cab-47d8-94fa-de8b051d1ae6.md) – Superseded by this decision.
