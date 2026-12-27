---
id: 1142ce76-524e-47b1-84b7-46e45959f37b
status: superseded
supersededBy: single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md
date: 2026-06-12
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |
  Scoping (2026-07-30): this iteration implements only the Standalone operational-mode path served by the CLI-spawned local server. It also adds a capability-metadata seam (e.g. `GET /api/<ver>/orgs/<uuid>/capabilities`). That seam lets the Angular Web UI query the available surfaces (multi-org/approvals/ai-enabled/write-enabled) for each mode. The following items remain unimplemented and are explicitly out of scope for the first API cut: - Synced mode deployed-backend read-only CRUD gating (the sync API is the sole permitted write path into the database; see backend-sync-api). - DB persistence of the per-org operational mode (it currently lives only in `organization-config.yml`); this is a prerequisite for any Cloud/Synced backend enforcement. - The Git -> DB ingest and DB -> Git export sync engine (see backend-sync-api ADR). - Cloud mode's native full-CRUD/approval workflows served by the deployed backend. Multi-org support, approval workflows, AI surfaces, and the sync API are unavailable in Standalone and will not be exercised by the local server in this iteration.
labels:
  - Operations
  - Product
  - Technology
---

# Operational Modes and Sync Architecture

## Context

DecisionForge serves many users with different deployment needs:

- **Individual contributors** want to manage ADRs locally without running a backend.
- **Development teams** already manage ADRs in Git repositories and want the full platform experience.
- **Enterprise architects and review boards** prefer a graphical interface and do not work directly with Git.

These use cases need different data flows between Git repositories, the DecisionForge database, and the Web UI. Without a clear definition of operational modes and sync rules, the system would be too rigid (forcing everyone into the same workflow) or too ambiguous (unclear which mode applies and how data flows).

The organization isolation ADR says organizations can be nested hierarchically and each belongs to a workspace. This ADR extends that model with three operational modes: Standalone, Synced, and Cloud. The mode sets data flow, SPOT (single point of truth), and which capabilities are available. Each organization sets one mode switch that controls which capabilities are available.

## Decision

### Three Operational Modes

Every organization uses exactly one of three modes. READ operations via the CLI or Web UI are always available in every mode.

#### Standalone Mode

A lightweight mode for individual use that needs no backend. The **local Git repository is the single point of truth (SPOT)**. No backend or database is required. Users create, list, and lint ADRs with the CLI. They edit ADRs directly on the file system or through the Web UI served by the CLI's local server.

The CLI can start a local web server that serves the Web UI and a local REST API (localhost only). This local server **can** also provide features such as AI search and AI-assisted workflows. Users then do not need a remote backend to use them. AI features are optional and opt-in per organization; they are off by default (see [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md)). Standalone mode does not support multiple organizations.

```
Local Git Repo (SPOT) ----> CLI (create, list, lint)
Local Git Repo <----> Spawned Web Server (Web UI + API + AI features, localhost)
```

#### Synced Mode

Synced mode is **Standalone mode plus a one-way push of data into a remote backend**. It fits teams that already manage ADRs in their Git repositories. The **Git repository remains the single point of truth (SPOT)** and is the only place where ADRs are created and edited. This works the same way as in Standalone mode: CLI create/list/lint, editing on the file system or through the spawned local server, AI features through the spawned local server, and multi-org support enabled.

ADRs are also pushed **one-way from Git into the backend database**. You can do this with CLI commands or with automated CI/CD pipelines that use the backend's **sync API**. The local files in Git remain the SPOT, so in Synced mode the backend **does not accept changes through its CRUD API**. The CRUD API is read-only here. All database writes go through the sync API only.

With data in the backend, advanced features **can** work on the read-only copy in the database. For example, AI search and ADR Chat can run on the deployed backend when AI is enabled for the organization. Users can then explore ADRs through the deployed Web UI without running anything locally. The locally spawned server can also provide the full editing and AI-assisted experience against the Git repository (again, only when AI is enabled). Git-to-DB sync itself does not depend on AI and works whether AI is enabled or not.

```
Git (SPOT) ----> CLI (create, list, lint, trigger sync)
Git <----> Spawned Web Server (editing, full Web UI + API + AI features)
Git ---one-way sync (sync API)---> Database ---> Deployed Web UI (read-only), AI Search
```

#### Cloud Mode

This mode is for non-development teams that prefer a graphical interface. The **database is the single point of truth (SPOT)**. The Web UI is the main tool for creating, editing, reviewing, and exploring ADRs. The CLI is still available for listing and linting ADRs.

Teams can optionally sync ADRs **one-way out of the database back into a Git repository**. For example, they can do this to let AI agents or CI pipelines access organizational ADRs. This sync is opt-in per team. While Cloud mode is active, automatic sync from Git is **disabled** to prevent conflicts.

```
Database (SPOT) ----> Web UI (full CRUD), CLI (list, lint)
Database ---optional one-way sync---> Git (archive / AI agent access)
```

### Mode Switching

Organizations switch between modes using a single per-organization setting:

| Transition              | Action                                                      | Effect                                                                                 |
| ----------------------- | ----------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| **Standalone → Synced** | Connect local Git repo to a DecisionForge backend           | Git remains SPOT; one-way Git→DB sync (sync API) enabled; deployed Web UI is read-only; read-only AI features are available through the backend **if** AI is enabled for the org |
| **Synced → Standalone** | Disable Git-to-DB sync                                      | The backend is no longer required; the local repo keeps working in standalone mode                    |
| **Synced → Cloud**      | Deactivate Git-to-DB sync                                   | The database keeps the last synced state and becomes SPOT; the Web UI enables write features |
| **Cloud → Synced**      | Perform one-time DB-to-Git sync, then enable Git-to-DB sync | The Web UI goes back to view-only; the Git repo becomes SPOT again                               |

### Sync Conflict Prevention

When Cloud mode is active, automatic sync from Git to the database is **disabled**. This prevents conflicts between edits made in the database via the Web UI and incoming changes from a Git repository. Teams can still run a manual one-way DB-to-Git sync, opt-in per team.

### Consequences Comparison

| Dimension                 | Standalone               | Synced                                                   | Cloud                        |
| ------------------------- | ------------------------ | -------------------------------------------------------- | ---------------------------- |
| **Single Point of Truth** | Local Git repo           | Git repo                                                 | Database                     |
| **Backend Required**      | No                       | Yes                                                      | Yes                          |
| **Database Required**     | No                       | Yes                                                      | Yes                          |
| **CLI Features**          | Create, list, lint       | Create, list, lint, trigger sync                         | List, lint                   |
| **Web UI Editing**        | Via spawned local server | Via spawned local server (CLI)                           | Native (via Cloud backend)   |
| **Web UI Reading**        | Via spawned local server | Via deployed backend (view-only) or spawned local server | Native                       |
| **AI Features**           | Optional — via spawned local server | Optional — via spawned local server **or** deployed backend (read-only) | Optional — native |
| **Approval Workflows**    | Not available            | Not available                                            | Available                    |
| **Multi-Org Support**     | Not available            | Available (spawned local server)                         | Available                    |
| **Git Integration**       | Native (Git is SPOT)     | One-way Git→DB sync                                      | Optional one-way DB→Git sync |
| **Network Required**      | No                       | Yes (for sync, AI, Web UI)                               | Yes                          |

## Alternatives Considered

| Alternative                            | Pros                            | Cons                                                                                          |
| -------------------------------------- | ------------------------------- | --------------------------------------------------------------------------------------------- |
| Two modes only (Standalone + Cloud)    | Simpler model; fewer edge cases | Misses teams that keep ADRs in Git; forces teams to choose between offline-only and a full backend |
| Always-on backend (no Standalone)      | Single deployment model         | Excludes offline/individual use; higher operational cost for solo users                       |
| Git as the only SPOT (no Cloud mode)   | Simple data model; Git-native   | Excludes non-developer users; no graphical approval workflows                                 |
| All modes with full bidirectional sync | Maximum flexibility             | High conflict risk; complex conflict resolution; unclear SPOT at any given time               |

## Consequences

### Positive

- The three modes cover the full range of users: solo developers, teams centered on Git, and enterprise architects.
- Each mode has one clear single point of truth, so nobody has to guess where the current data lives.
- Standalone mode needs no backend or database, so individual users have zero operational overhead.
- Synced mode lets teams use Git as their source of truth and still benefit from AI search and the Web UI.
- Cloud mode lets non-technical users take part in ADR management without Git knowledge.
- Sync rules (one-way only, conflict prevention in Cloud mode) keep the data flow predictable and safe.
- Mode transitions are documented and reversible, so organizations have a clear migration path.

### Negative

- Three modes add complexity to the codebase. Features must know which mode they run in and enforce capability restrictions.
- Sync mechanisms (Git→DB and DB→Git) need careful implementation to avoid data loss or duplication.
- Mode switching needs a transition process that users are clearly told about.
- The CLI must handle two cases: a local Git repo (Standalone/Synced) and a remote backend (Cloud).
- The backend must save each organization's operational mode and enforce capability restrictions at request time. For example, the CRUD API must reject writes in **Synced** mode, where only the sync API may modify ADRs. Currently the mode is stored only on the filesystem, in `organization-config.yml` (see [per-org-configuration-schema](per-org-configuration-schema_35119b27-c095-4797-84e1-0416730714bb.md) and `pkg/config/org_config.go`). Orgs whose SPOT is the database (Cloud) need the mode saved in the database too, which is not yet implemented.

### Neutral

- Each organization picks its own mode. Different organizations in a multi-org deployment can run in different modes.
- The spawned local web server works like a mini-backend, so the same API patterns apply in all modes. (Sharing validation/domain logic through a dedicated shared-packages ADR is still **proposed** — see [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md). This ADR does not assume that proposal is settled.)
- The optional DB→Git sync in Cloud mode lets AI agents and CI/CD pipelines integrate without direct database access.

## Relations

- [cli-scope-and-local-server-pattern](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) – The CLI starts a local web server for Standalone and Synced modes. It provides the Web UI and REST API locally.
- [web-ui-as-an-editing-surface](web-ui-as-an-editing-surface_19d4ff76-92d4-47d1-97f2-67d56399e456.md) – The Web UI changes its editing capabilities by mode: the deployed backend is view-only in Synced, and the Web UI has full CRUD in Cloud. Edits in Standalone/Synced go through the spawned local server.
- [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md) – Each organization has one mode switch. The organization isolation model decides SPOT ownership and cross-org capabilities per mode.
- [serverless-first-backend-architecture](serverless-first-backend-architecture_d315dae6-64f2-4bc2-8792-3c59de480764.md) – The Cloud backend that serves Cloud and Synced modes follows a serverless-first architecture.
- [database-abstraction-layer-to-allow-changing-providers](database-abstraction-layer-to-allow-changing-providers_15e3e2e8-223d-485d-ba09-a3128442cc79.md) – The database abstraction layer supports the DB SPOT role in Cloud mode and the sync-to-DB flow in Synced mode.
- [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md) – *(still Proposed)* Sync logic, validation, and domain types would be shared between the CLI (sync trigger) and the backend (sync execution). Accepting this modes ADR does not pre-accept shared-go-packages; that ADR needs a separate review.
- [backend-sync-api](backend-sync-api_73c671b4-da77-46e9-9fc8-042423a54add.md) – Defines the sync API surface (separate from the CRUD API). It is the only permitted write path into the database in Synced mode, and the opt-in DB→Git export path in Cloud mode.
- [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) – AI features are optional and opt-in per organization. No mode guarantees them, and they are never on by default.
- [llm-integration-for-ai-assisted-adr-workflows](llm-integration-for-ai-assisted-adr-workflows_409ff96c-0592-4ef1-843f-fb1558674b1c.md) – The technical integration pattern for AI features. Any backend (spawned local server or Cloud backend) **can** serve it when AI is enabled.
