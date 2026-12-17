---
id: 77f85703-e28c-48e2-bf09-2be226722c15
status: accepted
supersededBy: ""
date: 2024-06-18
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Keep feature flags in env-driven JSON

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Flags were spread across per-environment transforms, and nobody could say which flags were active in production without reading a deploy artifact.

## Decision

Keep every flag in one versioned JSON file per environment, loaded and validated at startup, with the effective values logged once. **Flags are rollout and kill switches, not configuration**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Environment variables per flag | No file to mount | No single view of active flags |
| A hosted feature-flag service | Runtime changes and targeting | A vendor in the request path |

## Consequences

### Positive

- The effective flag set is reviewable
- A bad flag is fixed by one deploy

### Negative

- No runtime flag changes
- Old flags accumulate without review

## Example

```json
{
  "checkout.second_provider": {
    "enabled": true,
    "markets": ["DE", "NL"]
  }
}
```

## Relations

- [Run relevance experiments behind feature flags](run-relevance-experiments-behind-feature-flags_ead9bc64-eb42-4f26-86c0-efb9f96cb63d.md) – Experiment assignment uses the same flag file.
