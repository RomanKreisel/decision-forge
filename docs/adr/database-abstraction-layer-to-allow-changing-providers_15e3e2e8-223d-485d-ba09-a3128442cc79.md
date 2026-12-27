---
id: 15e3e2e8-223d-485d-ba09-a3128442cc79
status: superseded
supersededBy: filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md
date: 2026-05-16
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |
  The decision about which concrete databases are supported has not been made yet.
labels:
  - Data
  - Technology
  - Product
---

# Database Abstraction Layer to Allow Changing Providers

## Context

The application needs to store ADRs, user data, workflows, and templates. It may also need a vector database for semantic/RAG search. The database provider must remain easy to swap. This avoids vendor lock-in. It also lets us use a lightweight database for local development and a production-grade one in deployment.

## Decision

Introduce a **repository abstraction layer** (Go interfaces) for data access. Core ADR storage, user management, and workflow state each get their own repository interface. Concrete implementations can target different databases (SQLite, PostgreSQL, document DB, etc.) without changing business logic. The vector database (for RAG) uses a separate interface. It can be backed by pgvector or a dedicated vector DB.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Direct SQL queries without abstraction | Simplest; fastest to build | Hard to switch providers; vendor coupling at query level |
| ORM (GORM, Ent) | Rapid development; auto-migrations | Leaky abstraction; ORM-specific patterns make switching harder; performance overhead |
| Single database for everything (e.g. PostgreSQL + pgvector) | One provider; simple operations | Vendor-coupling for vector search; less flexibility for specialized vector DB features |

## Consequences

### Positive

- The database provider can be swapped without changing business logic
- Local development can use SQLite and production can use PostgreSQL (or the reverse)
- A vector DB can be added on its own without disrupting ADR storage
- Repository interfaces are easy to mock in tests

### Negative

- Repository interfaces must be designed with care so they do not leak provider-specific features
- Some database-specific optimizations (e.g. PostgreSQL-specific query hints) are unavailable unless the interfaces expose them
- Development is a little slower because of the extra abstraction layer

### Neutral

- Go interfaces are structurally typed and lightweight, so there is no heavy ORM dependency
- The abstraction adds value mainly if the database is actually swapped; for a single-DB project, it is an optional safeguard

## Relations

- [llm-integration-for-ai-assisted-adr-workflows](llm-integration-for-ai-assisted-adr-workflows_409ff96c-0592-4ef1-843f-fb1558674b1c.md) – Vector database for RAG-based search
