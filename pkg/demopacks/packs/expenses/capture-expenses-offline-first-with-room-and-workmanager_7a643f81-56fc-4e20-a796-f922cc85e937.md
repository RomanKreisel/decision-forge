---
id: 7a643f81-56fc-4e20-a796-f922cc85e937
status: accepted
supersededBy: ""
date: 2025-11-23
decision-makers:
  - name: Kelly Grayson
    email: kelly.grayson@union.example
    stance: agree
  - name: Han Solo
    email: han.solo@new-republic.example
    stance: agree
---

# Capture expenses offline first with Room and WorkManager

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Technicians work in basements and rural sites with no reliable connection. Losing a captured receipt because an upload failed is the fastest way to lose trust in the app.

## Decision

**Persist drafts, images, and pending uploads in Room**. Use `WorkManager` with network constraints and exponential backoff to upload. The UI always reads from the local store and reconciles with the server when a sync succeeds.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Online-only forms | Simpler state model | Unusable exactly where the expenses happen |

## Consequences

### Positive

- Capture works without connectivity
- Drafts survive process death and restarts

### Negative

- The app owns a real sync state machine
- Server-side idempotency is mandatory

### Neutral

- Server timestamps remain authoritative for audit

## Example

```kotlin
@Entity
data class ReceiptDraft(
    @PrimaryKey val id: String,
    val capturedAt: Instant,
    val uploadState: UploadState,
)
```
