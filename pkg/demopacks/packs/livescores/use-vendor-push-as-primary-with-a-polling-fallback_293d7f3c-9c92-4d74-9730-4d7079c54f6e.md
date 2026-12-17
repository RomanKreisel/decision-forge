---
id: 293d7f3c-9c92-4d74-9730-4d7079c54f6e
status: accepted
supersededBy: ""
date: 2025-05-04
decision-makers:
  - name: Poe Dameron
    email: poe.dameron@new-republic.example
    stance: agree
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
notes: |
  Postmortem for the 17 October stall drove this change; both incidents are linked from the SLO review.
---

# Use vendor push as primary with a polling fallback

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Twice in one month the vendor websocket stayed connected but stopped delivering events. Television showed goals while the app did not, which is exactly the failure the SLO exists to catch.

The vendor also offers a signed webhook push that survived those incidents because it is a different delivery path.

## Decision

Make signed vendor webhooks the primary delivery path and keep websocket plus REST polling as a fallback and reconciliation source. Deduplicate all transports by vendor event id, and alert when the transports disagree.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Websocket only | Simple single path | Silent stalls are invisible without a second source |

## Consequences

### Positive

- A stalled transport no longer hides score changes
- Reconciliation explains gaps after an incident

### Negative

- Three code paths to test
- Webhook signature rotation is operational work

### Neutral

- The internal event schema absorbs the transport differences

## Relations

- [Normalize vendor events into one internal schema](normalize-vendor-events-into-one-internal-schema_c38153de-2b0e-48b6-8f90-4795537a01c4.md) – All transports feed this pipeline.
- [Promise a two-second latency SLO](promise-a-two-second-latency-slo_3db28f69-ed44-4985-ab8b-2ec4801884e7.md) – The fallback exists to keep the SLO during transport failures.
