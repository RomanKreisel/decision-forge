---
id: e8e2b3d8-7a13-40ee-92db-bb210cc4603f
status: superseded
supersededBy: "split-ingest-and-delivery-into-two-deployments_08912dc2-2f90-4ab3-b9ba-da8b9570bdbf.md"
date: 2026-03-17
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
---

# Deploy the API as one monolith

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first deployment served the public API, ingest, and push workers from one binary to keep operations simple.

## Decision

Ship one Go binary containing the public API, ingest, and push workers, deployed as a single process group.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Split ingest and delivery immediately | Independent scaling and deploys | Two deployments before launch |
| One binary with separate worker modes | One artifact, separate processes | Process management stays custom |

## Consequences

### Positive

- One deploy and one log stream

### Negative

- A slow push worker can starve score requests
- Ingest spikes force API restarts

## Relations

- [Split ingest and delivery into two deployments](split-ingest-and-delivery-into-two-deployments_08912dc2-2f90-4ab3-b9ba-da8b9570bdbf.md) – Superseded by this decision.
