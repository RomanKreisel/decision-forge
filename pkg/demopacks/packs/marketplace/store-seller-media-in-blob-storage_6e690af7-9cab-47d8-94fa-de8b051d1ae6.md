---
id: 6e690af7-9cab-47d8-94fa-de8b051d1ae6
status: accepted
supersededBy: ""
date: 2024-10-17
decision-makers:
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Store seller media in blob storage

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Listing images were written to the web server disk, so every deploy needed a shared mount and image traffic competed with application requests.

## Decision

Upload images directly to blob storage with per-seller prefixes and serve resized variants through the image `CDN`. The application stores only blob keys and metadata.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Shared network disk | No storage service | Stateful deploys and slow backups |
| Store images inside the database | One backup boundary | Bloat and poor CDN behavior |

## Consequences

### Positive

- Stateless application instances
- Image bandwidth leaves the application

### Negative

- Upload authorization and cleanup are application work

## Relations

- [Generate image variants on upload](generate-image-variants-on-upload_1ec74c54-97bd-492a-8d39-789f65ebf68d.md) – Variants are written next to the original in storage.
