---
id: 57178dfe-7654-4e47-8172-de12198d4941
status: accepted
supersededBy: ""
date: 2024-03-01
decision-makers:
  - name: Mon Mothma
    email: mon.mothma@new-republic.example
    stance: agree
  - name: William Riker
    email: william.riker@united-federation-of-plants.example
    stance: agree
---

# Organize code by vertical slice

<!-- DEMO CONTENT (marketplace): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Layered projects forced a change in four directories for every feature and hid which code belonged together. Reviewers could not see the whole behavior in one diff.

## Decision

Organize each feature as a vertical slice containing its endpoint, handler, validation, and persistence. Shared infrastructure stays in a small platform folder; **do not create a project per layer**.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Layer projects | Strict dependency direction | Every feature spans four projects |
| Feature folders inside one project | Fewer projects | Module boundaries are only conventions |

## Consequences

### Positive

- A feature change stays inside one folder
- New engineers find behavior by feature, not by technique

### Negative

- Some duplication between slices
- Cross-cutting changes touch many folders

## Relations

- [Use MVC controllers for the first API](use-mvc-controllers-for-the-first-api_fe7444c0-a6f9-4180-9760-96bbeb8f9430.md) – Replaces the layered controller layout.
