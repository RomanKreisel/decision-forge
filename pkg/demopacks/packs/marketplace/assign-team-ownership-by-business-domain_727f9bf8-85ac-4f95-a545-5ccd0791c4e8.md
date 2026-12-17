---
id: 727f9bf8-85ac-4f95-a545-5ccd0791c4e8
status: accepted
supersededBy: ""
date: 2024-07-13
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: Isaac
    email: isaac@union.example
    stance: agree
---

# Assign team ownership by business domain

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Teams were organized by technology, so a checkout change required a frontend, backend, and database team in sequence.

## Decision

Organize teams by domain with end-to-end ownership of seller, catalog, checkout, and trust. **Each team owns its services, data, on-call, and ADRs**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Ownership by technology layer | Deep specialist teams | Every domain change needs three teams |
| A single platform team owning everything | One backlog | Queueing and no domain accountability |

## Consequences

### Positive

- A change has one owning team
- On-call matches the code a team writes

### Negative

- Cross-domain changes need explicit coordination

## Relations

- [Forbid shared databases across teams](forbid-shared-databases-across-teams_2e58d62e-fe1f-4e45-96f8-70f0c86af7c1.md) – Domain ownership requires a database boundary.
- [Require ADRs for cross-team contracts](require-adrs-for-cross-team-contracts_cad0e6b0-3a68-4718-835f-ff398914cabc.md) – Cross-domain changes run through this process.
