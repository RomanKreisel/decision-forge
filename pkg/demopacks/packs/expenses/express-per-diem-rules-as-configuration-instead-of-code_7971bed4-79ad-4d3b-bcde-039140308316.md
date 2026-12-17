---
id: 7971bed4-79ad-4d3b-bcde-039140308316
status: accepted
supersededBy: ""
date: 2026-03-21
decision-makers:
  - name: Nyota Uhura
    email: nyota.uhura@united-federation-of-plants.example
    stance: agree
  - name: Benjamin Sisko
    email: benjamin.sisko@united-federation-of-plants.example
    stance: agree
---

# Express per-diem rules as configuration instead of code

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Per-diem rates change by country, city, and year, and finance currently publishes them as a spreadsheet. Hard-coding them would create a release for every rate change.

## Decision

Load per-diem rates from **versioned configuration with effective dates**, validated at startup. The backend resolves the applicable rate for a trip date and country; the app only displays the result.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Hard-code rates in the service | No configuration input to validate | A release for every rate change |
| Call an external per-diem service | Rates maintained by a specialist | A vendor in the approval path |

## Consequences

### Positive

- Finance updates rates without a backend release
- Historic reports keep the rate that applied

### Negative

- Configuration is now a production input that needs validation and review

## Configuration Example

```yaml
rates:
  DE:
    effective_from: 2026-01-01
    daily: 28.00
  NL:
    effective_from: 2026-01-01
    daily: 32.00
```

## Relations

- [Export approved reports to SAP as a nightly CSV](export-approved-reports-to-sap-as-a-nightly-csv_fa03b90b-0d28-4508-a86b-6ad265800aa8.md) – The calculated amounts leave in the export.
