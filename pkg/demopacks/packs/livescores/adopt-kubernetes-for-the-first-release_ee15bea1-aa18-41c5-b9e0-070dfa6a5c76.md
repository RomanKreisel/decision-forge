---
id: ee15bea1-aa18-41c5-b9e0-070dfa6a5c76
status: rejected
supersededBy: ""
date: 2026-05-16
decision-makers:
  - name: Gordon Malloy
    email: gordon.malloy@union.example
    stance: agree
  - name: Data
    email: data@united-federation-of-plants.example
    stance: agree
---

# Adopt Kubernetes for the first release

<!-- DEMO CONTENT (livescores): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

A platform engineer proposed Kubernetes to get autoscaling and rolling updates before launch.

## Decision

**Do not run [Kubernetes](https://kubernetes.io/docs/) in the first release**. Use the managed container service with two services and a small number of instances; revisit when the team has someone who owns the cluster.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Kubernetes | Autoscaling and ecosystem | A cluster to operate before product-market fit |

## Consequences

### Positive

- The team ships the product instead of the platform

### Negative

- Autoscaling is coarser than a cluster autoscaler

## Relations

- [Run both services as containers on one orchestrator](run-both-services-as-containers-on-one-orchestrator_8a405e04-c89a-4281-a415-78c2e6c192dd.md) – The managed orchestrator is the chosen alternative.
