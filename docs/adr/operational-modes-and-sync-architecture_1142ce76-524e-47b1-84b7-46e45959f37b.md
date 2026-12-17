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
  Scoping (2026-07-30): this iteration implements only the Standalone operational-mode path served by the CLI-spawned local server, plus a capability-metadata seam (e.g. `GET /api/<ver>/orgs/<uuid>/capabilities`) that lets the Angular Web UI query available surfaces (multi-org/approvals/ai-enabled/write-enabled) per mode. The following remain unimplemented and are explicitly out of scope for the first API cut: - Synced mode deployed-backend read-only CRUD gating (the sync API is the sole permitted write path into the database; see backend-sync-api). - DB persistence of the per-org operational mode (currently lives only in `organization-config.yml`); a prerequisite for any Cloud/Synced backend enforcement. - The Git -> DB ingest and DB -> Git export sync engine (see backend-sync-api ADR). - Cloud mode's native full-CRUD/approval workflows served by the deployed backend. Multi-org support, approval workflows, AI surfaces, and the sync API are unavailable in Standalone and will not be exercised by the local server in this iteration.
labels:
  - Operations
  - Product
  - Technology
---

# Operational Modes and Sync Architecture

## Context

DecisionForge serves a wide range of users with different deployment needs:

- **Individual contributors** want to manage ADRs locally without operating a backend.
- **Development teams** already manage ADRs in Git repositories and want the full platform experience.
- **Enterprise architects and review boards** prefer a graphical interface and do not work directly with Git.

These use cases require different data flows between Git repositories, the DecisionForge database, and the Web UI. Without a clear definition of operational modes and sync rules, the system would be either too rigid (forcing everyone into the same workflow) or too ambiguous (unclear which mode applies and how data flows).

The organization isolation ADR establishes that organizations can be nested hierarchically and each belongs to a workspace. This ADR extends that model with three operational modes — Standalone, Synced, and Cloud — that determine data flow, SPOT (single point of truth), and capability availability. Each organization configures a single mode switch that controls which capabilities are available.

## Decision

### Three Operational Modes

Every organization operates in exactly one of three modes. READ operations — via CLI or Web UI — are always available regardless of mode.

#### Standalone Mode

A lightweight, backend-free mode for individual use. The **local Git repository is the single point of truth (SPOT)**. No backend or database is required. ADRs are created, listed, and linted via the CLI. Editing is done directly on the file system or through the Web UI served by the CLI's spawned local server.

The CLI can spawn a local web server that serves both the Web UI and a local REST API (localhost-only). This local server **can** also provide features such as AI search and AI-assisted workflows, so users do not need a remote backend to use them. AI features are optional and opt-in per organization; they are not enabled by default (see [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md)). Multi-org support is unavailable in Standalone mode.

```
Local Git Repo (SPOT) ----> CLI (create, list, lint)
Local Git Repo <----> Spawned Web Server (Web UI + API + AI features, localhost)
```

#### Synced Mode

Synced Mode is **Standalone Mode plus a one-way push of data into a remote backend**. It is ideal for teams that already manage ADRs within their Git repositories. The **Git repository remains the single point of truth (SPOT)** and is the only place ADRs are authored and edited — exactly as in Standalone Mode (CLI create/list/lint, file-system or spawned local server editing, AI features via the spawned local server, multi-org support enabled).

On top of this, ADRs are pushed **one-way from Git into the backend database** — either via CLI commands or automated CI/CD pipelines using the backend's **sync API**. Because the local files in Git remain the SPOT, the backend **does not accept modifications through its CRUD API** in Synced Mode; the CRUD API is read-only here. All writes to the database arrive exclusively through the sync API.

The benefit of pushing to the backend is that advanced features **can** become available against the read-only copy in the database — for example AI search and ADR Chat via the deployed backend, when AI is enabled for the organization — so users can explore ADRs through the deployed Web UI without running anything locally. The locally spawned server can also provide the full editing and AI-assisted experience against the Git repository (again, only when AI is enabled). Git-to-DB sync itself does not depend on AI and works whether or not AI is enabled.

```
Git (SPOT) ----> CLI (create, list, lint, trigger sync)
Git <----> Spawned Web Server (editing, full Web UI + API + AI features)
Git ---one-way sync (sync API)---> Database ---> Deployed Web UI (read-only), AI Search
```

#### Cloud Mode

Designed for non-development teams who prefer a graphical interface. The **database is the single point of truth (SPOT)**. The Web UI is the primary tool for creating, editing, reviewing, and exploring ADRs. The CLI remains available for listing and linting ADRs.

Teams can optionally synchronize ADRs **one-way out of the database back into a Git repository** (e.g., to enable AI agents or CI pipelines to access organizational ADRs). This sync is opt-in per team. While Cloud Mode is active, the automatic sync from Git is **disabled** to prevent conflicts.

```
Database (SPOT) ----> Web UI (full CRUD), CLI (list, lint)
Database ---optional one-way sync---> Git (archive / AI agent access)
```

### Mode Switching

Organizations switch between modes using a single per-organization setting:

| Transition              | Action                                                      | Effect                                                                                 |
| ----------------------- | ----------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| **Standalone → Synced** | Connect local Git repo to a DecisionForge backend           | Git remains SPOT; one-way Git→DB sync (sync API) enabled; deployed Web UI read-only; read-only AI features available via the backend **if** AI is enabled for the org |
| **Synced → Standalone** | Disable Git-to-DB sync                                      | Backend no longer required; local repo continues to work standalone                    |
| **Synced → Cloud**      | Deactivate Git-to-DB sync                                   | Database retains last synced state and becomes SPOT; Web UI unlocks write capabilities |
| **Cloud → Synced**      | Perform one-time DB-to-Git sync, then enable Git-to-DB sync | Web UI reverts to view-only; Git repo becomes SPOT again                               |

### Sync Conflict Prevention

When Cloud Mode is active, automatic synchronization from Git to the database is **disabled**. This prevents conflicts between edits made in the database (via the Web UI) and incoming changes from a Git repository. Manual one-way DB-to-Git sync is still possible as an opt-in per-team operation.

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
| Two modes only (Standalone + Cloud)    | Simpler model; fewer edge cases | Misses the team-in-Git use case; forces teams to choose between offline-only and full backend |
| Always-on backend (no Standalone)      | Single deployment model         | Excludes offline/individual use; higher operational cost for solo users                       |
| Git as the only SPOT (no Cloud mode)   | Simple data model; Git-native   | Excludes non-developer users; no graphical approval workflows                                 |
| All modes with full bidirectional sync | Maximum flexibility             | High conflict risk; complex conflict resolution; unclear SPOT at any given time               |

## Consequences

### Positive

- Three modes cover the full range of users: solo developers, Git-centric teams, and enterprise architects.
- Each mode has a clear single point of truth, eliminating ambiguity about where authoritative data lives.
- Standalone mode requires no backend or database — zero operational overhead for individual users.
- Synced mode lets teams use Git as their source of truth while still benefiting from AI search and the Web UI.
- Cloud mode enables non-technical users to participate in ADR management without Git knowledge.
- Sync rules (one-way only, conflict prevention in Cloud mode) keep the data flow predictable and safe.
- Mode transitions are documented and reversible, giving organizations a clear migration path.

### Negative

- Three modes add complexity to the codebase: features must be aware of which mode they run in and enforce capability restrictions.
- Sync mechanisms (Git→DB and DB→Git) require careful implementation to avoid data loss or duplication.
- Mode switching requires a transition process that must be clearly communicated to users.
- The CLI must distinguish between operating against a local Git repo (Standalone/Synced) and a remote backend (Cloud).
- The backend must persist each organization's operational mode and enforce capability restrictions at request time — for example, the CRUD API must reject writes in **Synced** mode, where only the sync API may modify ADRs. Currently the mode is stored only on the filesystem, in `organization-config.yml` (see [per-org-configuration-schema](per-org-configuration-schema_35119b27-c095-4797-84e1-0416730714bb.md) and `pkg/config/org_config.go`); orgs whose SPOT is the database (Cloud) require the mode to also be persisted in the database, which is not yet implemented.

### Neutral

- Each organization independently chooses its mode — different organizations in a multi-org deployment can operate in different modes.
- The spawned local web server behaves like a mini-backend, which means the same API patterns apply across all modes. (Sharing of validation/domain logic via a dedicated shared-packages ADR is currently still **proposed** — see [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md). This ADR does not assume that proposal is settled.)
- The optional DB→Git sync in Cloud mode enables integration with AI agents and CI/CD pipelines without requiring direct database access.

## Relations

- [cli-scope-and-local-server-pattern](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) – The CLI spawns a local web server for Standalone and Synced modes, providing the Web UI and REST API locally.
- [web-ui-as-an-editing-surface](web-ui-as-an-editing-surface_19d4ff76-92d4-47d1-97f2-67d56399e456.md) – The Web UI adjusts its editing capabilities based on the operational mode (view-only deployed backend in Synced, full CRUD in Cloud); edits in Standalone/Synced go through the spawned local server.
- [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md) – Each organization has a single mode switch; the organization isolation model determines SPOT ownership and cross-org capabilities per mode.
- [serverless-first-backend-architecture](serverless-first-backend-architecture_d315dae6-64f2-4bc2-8792-3c59de480764.md) – The Cloud backend that serves Cloud and Synced modes follows a serverless-first architecture.
- [database-abstraction-layer-for-provider-flexibility](database-abstraction-layer-for-provider-flexibility_15e3e2e8-223d-485d-ba09-a3128442cc79.md) – The database abstraction layer supports the DB SPOT role in Cloud mode and the sync-to-DB flow in Synced mode.
- [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md) – *(still Proposed)* Sync logic, validation, and domain types would be shared between the CLI (sync trigger) and backend (sync execution). Acceptance of this modes ADR does not pre-accept shared-go-packages; that ADR is pending separate review.
- [backend-sync-api](backend-sync-api_73c671b4-da77-46e9-9fc8-042423a54add.md) – Defines the sync API surface (distinct from the CRUD API) that is the only permitted write path into the database in Synced mode, and the opt-in DB→Git export path in Cloud mode.
- [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) – AI features are optional and opt-in per organization; no mode guarantees them, and they are never enabled by default.
- [llm-integration-for-ai-assisted-adr-workflows](llm-integration-for-ai-assisted-adr-workflows_409ff96c-0592-4ef1-843f-fb1558674b1c.md) – The technical integration pattern for AI features, which **can** be served by any backend (spawned local server or Cloud backend) when AI is enabled.