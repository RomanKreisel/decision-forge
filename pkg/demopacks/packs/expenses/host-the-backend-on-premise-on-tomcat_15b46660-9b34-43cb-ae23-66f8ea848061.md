---
id: 15b46660-9b34-43cb-ae23-66f8ea848061
status: superseded
supersededBy: "run-the-backend-as-containers-on-azure_60687758-65ad-4a64-859d-51f25858f056.md"
date: 2026-04-29
decision-makers:
  - name: Han Solo
    email: han.solo@new-republic.example
    stance: agree
  - name: Cliff Allister McLane
    email: cliff.mclane@schnelle-raumverbände.example
    stance: agree
---

# Host the backend on premise on Tomcat

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

The first deployment target was the existing on-premise Tomcat farm, because procurement for cloud resources takes a quarter.

## Decision

Deploy the Spring Boot application as a WAR to the shared Tomcat farm and connect to the on-premise Postgres cluster.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Containers on the platform cluster | Independent releases and platform observability | A migration project and a new network path |
| A dedicated VM with an executable jar | Full JVM control without containers | Another server to patch and monitor |

## Consequences

### Positive

- No procurement and existing backup coverage

### Negative

- Shared Tomcat limits JVM tuning
- Deployment windows are owned by another team

## Relations

- [Run the backend as containers on Azure](run-the-backend-as-containers-on-azure_60687758-65ad-4a64-859d-51f25858f056.md) – Superseded by this decision.
