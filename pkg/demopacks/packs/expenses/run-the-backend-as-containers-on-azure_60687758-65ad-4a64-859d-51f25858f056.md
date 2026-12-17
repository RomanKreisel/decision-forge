---
id: 60687758-65ad-4a64-859d-51f25858f056
status: accepted
supersededBy: ""
date: 2026-06-07
decision-makers:
  - name: Han Solo
    email: han.solo@new-republic.example
    stance: agree
  - name: Cliff Allister McLane
    email: cliff.mclane@schnelle-raumverbände.example
    stance: agree
---

# Run the backend as containers on Azure

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The procurement delay ended, and the on-premise farm could not give the app its own JVM settings or a predictable deployment window. The platform team had also standardized on containers.

`Entra ID` and the private Play track already point at Azure-hosted services.

## Decision

Package the backend as a container, deploy to the platform team AKS cluster, and **keep the on-premise Postgres until the database migration is separately approved**. Health checks, structured logs, and metrics follow the platform baseline.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Stay on Tomcat | No migration | No JVM isolation and an external deployment calendar |

## Consequences

### Positive

- The team controls its release window
- Logs and metrics land in the central platform

### Negative

- Two environments to reason about during the transition

## Relations

- [Host the backend on premise on Tomcat](host-the-backend-on-premise-on-tomcat_15b46660-9b34-43cb-ae23-66f8ea848061.md) – Replaces the on-premise runtime.
- [Use Postgres with Flyway migrations](use-postgres-with-flyway-migrations_b68ae503-fb22-4455-8a3b-33bc5dee9422.md) – The database stays on premise during the move.
