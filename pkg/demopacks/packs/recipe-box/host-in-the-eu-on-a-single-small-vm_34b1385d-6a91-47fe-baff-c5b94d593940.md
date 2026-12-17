---
id: 34b1385d-6a91-47fe-baff-c5b94d593940
status: accepted
supersededBy: ""
date: 2025-02-15
decision-makers:
  - name: Jean-Luc Picard
    email: jean-luc.picard@united-federation-of-plants.example
    stance: agree
  - name: Leia Organa
    email: leia.organa@new-republic.example
    stance: agree
---

# Host in the EU on a single small VM

<!-- DEMO CONTENT (recipe-box): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Most early users are in Germany and the Netherlands, and the product stores dietary preferences, which are health-adjacent data. A US region would need extra contractual work.

## Decision

Run the application and the database in an EU region on one small VM plus a managed database. **Do not add multi-region failover** before there is a paying customer outside the EU.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Host in the US on the cheapest region | Lower monthly cost | Data residency and latency problems for the target market |
| Multi-region from day one | Regional failover | Cost and complexity before there is revenue |

## Consequences

### Positive

- Data residency is easy to explain in the privacy notice
- Latency for the target market stays low

### Negative

- A regional outage takes the product down
- Growth requires a planned migration

## Relations

- [Store recipe images in S3-compatible object storage](store-recipe-images-in-s3-compatible-object-storage_c51984a8-3f3a-4f2b-97f9-f500f984e9d1.md) – Keeps user content in the same region as the application.
- [Use SQLite for the first release](use-sqlite-for-the-first-release_700c4f4e-3ec4-4c30-b2bb-b96b18599382.md) – Nightly backups leave the VM for object storage.
