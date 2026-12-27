---
id: 73c671b4-da77-46e9-9fc8-042423a54add
status: superseded
supersededBy: single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md
date: 2026-07-30
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |
  First draft. Open questions: how sync is triggered (HTTP push from CLI/CI vs. polling), the idempotency key strategy, and how the database stores the per-org mode so the backend can enforce the read-only CRUD rule in Synced mode.
labels:
  - Technology
  - Operations
  - Data
---

# Backend Sync API

## Context

The [operational-modes-and-sync-architecture](operational-modes-and-sync-architecture_1142ce76-524e-47b1-84b7-46e45959f37b.md) ADR defines three operational modes. Two of them move data between Git and the backend database through **one-way** sync:

- **Synced mode** — ADRs flow **Git → DB**. The Git repository stays the single point of truth (SPOT). The backend database holds a read-only copy for features like the deployed Web UI and (optionally) AI search. The backend's regular CRUD API must **not** author or modify ADRs in this mode — only the sync API may write.
- **Cloud mode** — The database is the SPOT. Teams may opt in to an **optional DB → Git** export so AI agents or CI/CD pipelines can read the ADRs from a Git repository.

Without a dedicated, well-defined sync API, two failure modes appear:

1. **Write ambiguity** — Synced organizations could try to write through the CRUD API. This breaks the "Git is SPOT" invariant and creates divergent states. The next one-way sync would overwrite them.
2. **Ad-hoc sync protocols** — Each integration (CLI trigger, CI/CD pipeline, DB→Git exporter) would invent its own payload and semantics. This fragments the contract.

The backend therefore needs a **single sync API**, separate from the regular CRUD API. In Synced mode it is the only allowed write path into the database. In Cloud mode it is the only export path from the database. This ADR defines that API surface. It does **not** define authentication (covered by [api-authentication-strategy](api-authentication-strategy_e1dfae11-aeec-44ce-94cf-18f732866c45.md)) or the operational-mode lifecycle (covered by the operational-modes ADR).

## Decision

Define a dedicated **Sync API** as its own API surface, separate from the CRUD API. The sync API is the only authorized mechanism for one-way data movement between Git and the backend database. It follows the same date-based, per-endpoint versioning scheme as the rest of the API (see [api-versioning-date-based-per-endpoint](api-versioning-date-based-per-endpoint_69a24e2c-0d73-49c1-b3de-90c6efd38148.md)).

### Two Sync Directions

1. **Git → DB (Ingest)** — used in **Synced** mode. A client (CLI trigger or CI/CD pipeline) pushes the ADR corpus from a Git repository into the backend database. The database copy becomes the data source for read-only consumers.

2. **DB → Git (Export)** — opt-in per team in **Cloud** mode. The backend publishes the current ADR corpus so an external process can mirror it into a Git repository (for AI agents / CI access). Export is read-only on the database side; it never writes back.

The two directions never run at the same time for the same organization. The per-org operational mode decides which one (if any) is active (see "Mode Enforcement" below).

### Sync API vs. CRUD API

The backend exposes **two distinct API families**:

| Dimension           | CRUD API                                                                  | Sync API                                                                    |
| ------------------- | ------------------------------------------------------------------------- | --------------------------------------------------------------------------- |
| **Purpose**         | Interactive create / read / update / delete of individual ADRs           | Bulk one-way data movement between Git and the database                     |
| **Granularity**     | Single ADR (by id)                                                        | Whole corpus / bulk batch (full or delta)                                   |
| **Writes in Synced**| **Forbidden** (read-only)                                                 | **Only permitted write path** (Git → DB ingest)                             |
| **Writes in Cloud** | Full CRUD (database is SPOT)                                              | Export only (DB → Git), never a write back into the DB                       |
| **Writes in Standalone** | N/A — no backend involved                                            | N/A — no backend involved                                                   |
| **Trigger**         | Web UI / interactive clients                                              | CLI trigger or CI/CD pipeline (ingest); backend scheduler or pull (export) |
| **Idempotency**     | Normal resource semantics                                                 | Idempotent by content/version (see below)                                   |

Because Git is the SPOT in Synced mode, the CRUD API **must reject write operations** (POST/PUT/PATCH/DELETE on ADR resources) for organizations in Synced mode. The sync API is the only exception. It is the only endpoint allowed to change the database copy.

### Operations (Sketch)

Concrete endpoint design is deferred to the implementation phase. The surface includes:

- **`POST {sync-base}/ingest`** — Submit a full or delta batch of ADR payloads (with frontmatter + body) plus repository metadata (commit, branch/tag, source org). Idempotent: re-submitting the same content/version does nothing.
- **`GET {sync-base}/export`** — Get the current corpus snapshot for DB → Git mirroring (Cloud mode, opt-in). ETag/versioned for incremental pulls.
- **`GET {sync-base}/status`** — Report the last ingest/export timestamp, source commit, and direction for monitoring.

All sync endpoints are organization-scoped (the org is part of the request path/context, as in [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md)).

### Idempotency and Safety

- Ingest is **idempotent**: applying the same ADR versions again makes no change. Identifiers are content/version-stable (ADR UUIDs), so re-ingest updates existing items instead of creating duplicates.
- Ingest is a **full-replace-where-changed** operation per ADR. ADRs present in the DB but absent from an ingest with a "prune" flag may be removed. Otherwise they are left untouched (prune semantics to be finalized during implementation).
- Export produces a **snapshot**. Consumers must treat it as read-only and must not feed it back into the ingest path. Doing so would be a no-op because of idempotency and because Git→DB sync is disabled in Cloud mode.

### Mode Enforcement

The sync API's availability and direction follow the per-organization operational mode:

| Org mode  | Git → DB ingest | DB → Git export | CRUD API writes |
| --------- | --------------- | --------------- | --------------- |
| Standalone | N/A (no backend) | N/A | N/A |
| Synced     | **Enabled** (sole write path) | Disabled | **Forbidden** |
| Cloud      | **Disabled** (conflict prevention) | Opt-in per team | Enabled (DB is SPOT) |

This requires the backend to save the per-org mode and check it on every mutating request (see "Consequences"). Currently the mode is stored only on the filesystem in `organization-config.yml` ([per-org-configuration-schema](per-org-configuration-schema_35119b27-c095-4797-84e1-0416730714bb.md)). Saving it in the database for Cloud/Synced-backed orgs is a prerequisite for this enforcement.

### Triggering

- **CLI** — A sync command triggers an ingest against the configured backend (the operational-modes ADR lists "trigger sync" as a CLI feature in Synced mode). The CLI reads the local Git repository. The backend never pulls from Git directly.
- **CI/CD pipelines** — May call the sync API directly (authenticating per [api-authentication-strategy](api-authentication-strategy_e1dfae11-aeec-44ce-94cf-18f732866c45.md)) to push a repository state into the database.
- **Export** — Started by the backend or an external puller on a schedule when a Cloud org has opted in.

Sync logic, validation, and domain types are shared with the CLI via the shared Go packages ([Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md)).

## Alternatives Considered

| Alternative                                         | Pros                                          | Cons                                                                                              |
| --------------------------------------------------- | --------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| Reuse the CRUD API for sync (bulk POST endpoints)   | Single API surface; less routing code         | No way to enforce read-only CRUD in Synced mode; unclear SPOT; ad-hoc bulk semantics                    |
| Backend pulls from Git (webhook/git polling)        | No client-side trigger needed                  | Backend needs repo credentials & network access to many Git hosts; breaks org isolation; scaling cost |
| Bidirectional sync (two-way)                        | Maximum flexibility                            | High conflict risk; unclear SPOT — explicitly rejected by operational-modes ADR                    |
| File upload / tarball ingest instead of structured API | Simple transport                           | Loses structure (frontmatter, ids); harder to make idempotent; no incremental updates              |

## Consequences

### Positive

- A single, versioned sync contract is the only authorized one-way transfer. This keeps the SPOT invariants enforceable.
- Read-only CRUD in Synced mode can be enforced at the API layer instead of relying on convention.
- CI/CD pipelines and the CLI share one contract, which removes ad-hoc integration protocols.
- Idempotent ingest is safe to retry and re-run on every commit.
- The opt-in DB → Git export gives Cloud orgs AI/CI access to their ADRs without exposing the database directly.

### Negative

- A second API family (sync) must be designed, versioned, documented, and maintained next to the CRUD API.
- The backend must save the per-org mode and gate both the CRUD and sync APIs on it. This persistence does not exist in the database today.
- Idempotency and prune semantics are subtle and must be specified carefully to avoid data loss or duplication.
- Export (DB → Git) is useful only with a downstream consumer. Without one, the export path is unused.

### Neutral

- The sync API works in serverless setups like the rest of the backend ([serverless-first-backend-architecture](serverless-first-backend-architecture_d315dae6-64f2-4bc2-8792-3c59de480764.md)), but large ingests may need payload-size handling.
- Sync and CRUD share domain types through [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md), keeping validation consistent.

## Relations

- [operational-modes-and-sync-architecture](operational-modes-and-sync-architecture_1142ce76-524e-47b1-84b7-46e45959f37b.md) – Defines the three modes and the one-way sync rules this API implements; the mode enforcement table mirrors that ADR.
- [api-versioning-date-based-per-endpoint](api-versioning-date-based-per-endpoint_69a24e2c-0d73-49c1-b3de-90c6efd38148.md) – The sync API uses the same date-based per-endpoint versioning scheme as the rest of the API.
- [api-authentication-strategy](api-authentication-strategy_e1dfae11-aeec-44ce-94cf-18f732866c45.md) – CI/CD and CLI sync callers authenticate the same way as other clients.
- [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md) – Sync endpoints are organization-scoped.
- [per-org-configuration-schema](per-org-configuration-schema_35119b27-c095-4797-84e1-0416730714bb.md) – Defines `mode` today; missing DB persistence that this ADR depends on.
- [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md) – Shared sync logic and domain types between the CLI trigger and backend execution.
- [database-abstraction-layer-to-allow-changing-providers](database-abstraction-layer-to-allow-changing-providers_15e3e2e8-223d-485d-ba09-a3128442cc79.md) – Repository interfaces back the upsert/export operations used by the sync API.