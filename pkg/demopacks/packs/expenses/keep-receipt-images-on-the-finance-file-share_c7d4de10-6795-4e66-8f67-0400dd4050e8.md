---
id: c7d4de10-6795-4e66-8f67-0400dd4050e8
status: superseded
supersededBy: "store-receipt-images-in-object-storage-with-immutable-retention_7b33a746-cba0-4ad1-9389-2814a8382a23.md"
date: 2026-01-01
decision-makers:
  - name: Han Solo
    email: han.solo@new-republic.example
    stance: agree
  - name: Nyota Uhura
    email: nyota.uhura@united-federation-of-plants.example
    stance: agree
---

# Keep receipt images on the finance file share

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Finance already archives receipts on a managed SMB share with seven-year retention, and the first prototype simply wrote there.

## Decision

Upload submitted receipt images to the finance file share through a service account. Keep the image path in Postgres.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Object storage with object lock | Immutable retention and API access | A new bucket policy and lifecycle process |
| Store images in Postgres | One backup boundary | Database bloat and poor large-object handling |

## Consequences

### Positive

- Retention and backup follow the existing finance process

### Negative

- The backend needs SMB access from the container network
- The share has no per-object immutability

## Relations

- [Store receipt images in object storage with immutable retention](store-receipt-images-in-object-storage-with-immutable-retention_7b33a746-cba0-4ad1-9389-2814a8382a23.md) – Superseded by this decision.
- [Scan receipts on the device with ML Kit instead of cloud OCR](scan-receipts-on-the-device-with-ml-kit-instead-of-cloud-ocr_92f2e89b-3395-4d38-8fc0-7d97bc1bd294.md) – Defines how receipts are read.
