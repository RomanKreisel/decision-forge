---
id: fa03b90b-0d28-4508-a86b-6ad265800aa8
status: accepted
supersededBy: ""
date: 2026-07-17
decision-makers:
  - name: Nyota Uhura
    email: nyota.uhura@united-federation-of-plants.example
    stance: agree
  - name: Han Solo
    email: han.solo@new-republic.example
    stance: agree
---

# Export approved reports to SAP as a nightly CSV

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

SAP is the book of record, but its finance module has no supported real-time expense API. Batch posting is acceptable because payments run weekly.

## Decision

Generate one CSV per cost center and posting date into the SAP import directory every night. Mark exported reports as posted and keep the source data immutable.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Real-time SAP integration | Immediate posting | No supported API, middleware project |

## Consequences

### Positive

- No middleware dependency
- Finance can re-run a failed import

### Negative

- Errors surface a day later
- The CSV format is an unversioned contract

## Relations

- [Deprecate the legacy SOAP import endpoint](deprecate-the-legacy-soap-import-endpoint_14b6410c-c8d4-4953-8a2f-e551e2c7d1e9.md) – The CSV export is the surviving SAP integration path.
