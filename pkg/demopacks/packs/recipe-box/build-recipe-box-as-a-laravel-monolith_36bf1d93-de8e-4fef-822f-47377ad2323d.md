---
id: 36bf1d93-de8e-4fef-822f-47377ad2323d
status: accepted
supersededBy: ""
date: 2024-09-02
decision-makers:
  - name: Jean-Luc Picard
    email: jean-luc.picard@united-federation-of-plants.example
    stance: agree
  - name: Leia Organa
    email: leia.organa@new-republic.example
    stance: agree
---

# Build recipe-box as a Laravel monolith

<!-- DEMO CONTENT (recipe-box): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Two founders want a working meal planner in ten weeks. The product is a small set of CRUD screens around recipes, a pantry, and a weekly plan generator.

Splitting the frontend and backend before the data model is stable would double the release work without removing any real coupling.

## Decision

Build one Laravel application with server-rendered Blade views and small Vue islands for the week planner. **One deployable, one database, one log stream**.

Revisit the shape only when a client other than the browser has to be supported.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Laravel API plus a separate SPA | Clear client/server split | Two deployables, two build pipelines, duplicated validation |
| Ruby on Rails monolith | Comparable productivity | Neither founder knows Ruby |
| Static site plus a headless CMS | Cheap to host | The meal-plan generator is application logic, not content |

## Consequences

### Positive

- A feature ships as one pull request
- Local development is one command

### Negative

- Server-rendered pages are a poor fit for offline cooking mode

### Neutral

- The team can still add an API later without moving the domain code

## Relations

- [Use SQLite for the first release](use-sqlite-for-the-first-release_700c4f4e-3ec4-4c30-b2bb-b96b18599382.md) – The monolith ships with this embedded database.
- [Host in the EU on a single small VM](host-in-the-eu-on-a-single-small-vm_34b1385d-6a91-47fe-baff-c5b94d593940.md) – Defines the deployment target this shape runs on.
