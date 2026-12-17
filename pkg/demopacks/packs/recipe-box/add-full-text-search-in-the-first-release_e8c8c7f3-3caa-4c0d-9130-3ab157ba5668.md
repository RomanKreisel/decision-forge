---
id: e8c8c7f3-3caa-4c0d-9130-3ab157ba5668
status: rejected
supersededBy: ""
date: 2025-06-20
decision-makers:
  - name: Jean-Luc Picard
    email: jean-luc.picard@united-federation-of-plants.example
    stance: agree
  - name: Leia Organa
    email: leia.organa@new-republic.example
    stance: agree
---

# Add full-text search in the first release

<!-- DEMO CONTENT (recipe-box): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Search came up in every early feedback session, but users mostly browse their own saved recipes and the public catalog had fewer than 400 entries.

## Decision

**Do not add a search service** or a search index in the first release. Rely on category filters and browser search. Revisit when the public catalog passes a few thousand recipes.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Elasticsearch or Meilisearch | Fast and relevant | Another service to operate for a catalog this small |
| Database LIKE queries | No new service | Poor relevance and no ranking |

## Consequences

### Positive

- One less service and no index to keep in sync

### Negative

- Users with large personal collections cannot find recipes quickly

## Relations

- [Move from SQLite to managed Postgres](move-from-sqlite-to-managed-postgres_80cf0d54-ccf4-4ad1-9c5f-0de637ba013a.md) – Search would change the database workload this decision sized.
