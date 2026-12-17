---
id: c0b9a33a-135d-4b05-bc9c-a9ee06a8f7e9
status: accepted
supersededBy: ""
date: 2024-02-05
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Target .NET 10 LTS for every service

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The platform runs on .NET 8 and the next LTS release is out. Two services were still on .NET 6 because their test suites broke on the runtime upgrade.

## Decision

Target .NET 10 LTS for every service and container image. **Upgrade all services in one wave**, with the shared base image owning the runtime version so a service cannot silently stay behind.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Stay on .NET 8 until support ends | No upgrade work now | A larger upgrade later with more drift |
| Move to .NET 9 standard-term support | Newer features sooner | A short support window and another upgrade |

## Consequences

### Positive

- One runtime version to patch and scan
- Access to the current JIT and GC improvements

### Negative

- A coordinated upgrade window across teams
- Third-party packages that lag behind LTS

## Relations

- [Use minimal APIs for new endpoints](use-minimal-apis-for-new-endpoints_a0ecf68f-8be9-4dcc-b204-a26e8f579703.md) – The runtime target underpins the endpoint stack.
- [Use Mapperly for DTO mapping](use-mapperly-for-dto-mapping_109fbf6e-a30b-480b-a0e7-9b89cf183576.md) – Source generators depend on the current Roslyn toolchain.
