---
id: 92f2e89b-3395-4d38-8fc0-7d97bc1bd294
status: accepted
supersededBy: ""
date: 2025-10-15
decision-makers:
  - name: Kelly Grayson
    email: kelly.grayson@union.example
    stance: agree
  - name: Cliff Allister McLane
    email: cliff.mclane@schnelle-raumverbände.example
    stance: agree
---

# Scan receipts on the device with ML Kit instead of cloud OCR

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Receipts contain merchant, amount, and sometimes card fragments. Uploading every image to a cloud OCR service before the employee has submitted the report widens the data footprint and adds per-page cost.

Cloud OCR is more accurate on crumpled thermal paper, which is common in the field.

## Decision

Run [ML Kit](https://developers.google.com/ml-kit) text recognition on the device, prefill amount, date, and merchant, and let the employee correct the result. **Send the image only when the report is submitted**. Revisit if correction rates stay above 30%.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Cloud OCR | Higher accuracy on poor images | Per-page cost and more personal data leaving the device |

## Consequences

### Positive

- Receipt data stays local until submission
- Works offline in poor coverage

### Negative

- More manual corrections for crumpled receipts
- The model ships with the app and ages

## Relations

- [Capture expenses offline first with Room and WorkManager](capture-expenses-offline-first-with-room-and-workmanager_7a643f81-56fc-4e20-a796-f922cc85e937.md) – OCR runs before the draft is queued.
