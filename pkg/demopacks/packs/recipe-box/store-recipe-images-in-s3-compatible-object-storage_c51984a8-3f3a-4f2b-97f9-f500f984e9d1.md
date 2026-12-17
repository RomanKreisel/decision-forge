---
id: c51984a8-3f3a-4f2b-97f9-f500f984e9d1
status: accepted
supersededBy: ""
date: 2025-03-28
decision-makers:
  - name: Leia Organa
    email: leia.organa@new-republic.example
    stance: agree
  - name: Ed Mercer
    email: ed.mercer@union.example
    stance: agree
---

# Store recipe images in S3-compatible object storage

<!-- DEMO CONTENT (recipe-box): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Recipe photos dominate storage and were initially written to the application disk. That made deployments stateful and backups slow.

## Decision

Upload images directly to an S3-compatible bucket in the EU, store only keys in the database, and serve resized variants through a `CDN`. The application server keeps no user uploads.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Application disk | No extra service | Stateful deployments, slow backups |

## Consequences

### Positive

- Deployments are stateless again
- Image traffic no longer touches the application server

### Negative

- Deleting an account now requires a storage cleanup job

## Relations

- [Ship a responsive PWA instead of native apps](ship-a-responsive-pwa-instead-of-native-apps_aa63323a-2fdb-42a0-95c3-bf5806b1a09c.md) – Image variants keep the installable app light on mobile.
- [Host in the EU on a single small VM](host-in-the-eu-on-a-single-small-vm_34b1385d-6a91-47fe-baff-c5b94d593940.md) – Sets the data residency rule this decision follows.
