---
id: 390c7640-c057-409e-b5d8-94404aee87a2
status: superseded
supersededBy: single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md
date: 2026-06-07
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Product
  - Technology
  - Data
---

# Organization-based Isolation for ADR Workspaces

## Context

DecisionForge needs to support multiple organizations. Without organization isolation, ADRs from different organizations would mix together. Clear ownership and access boundaries would be impossible to keep. Organizations need:

- Full data isolation between organizations
- A flat, prefix-based namespace keyed by organization identifier, with no forced hierarchy
- The ability to define parent relationships between organizations for cross-referencing ADRs
- Users assigned to multiple organizations, with possibly different roles in each
- A filesystem-level representation for organization-specific configuration in Standalone and Synced modes

An organization is a flexible concept. It can be any logical boundary: a product, a module within a product, a system spanning multiple products, or an entire enterprise.

## Decision

Introduce an **organization-based isolation** pattern. Every ADR belongs to exactly one organization. All API and storage paths start with the organization's identifier.

### Organization Identification

Organizations are identified by a **UUID**. The UUID is the stable, immutable primary key used internally, in databases, in API routes, and for cross-org references.

All API and Web UI routes use the organization's UUID as a prefix.

### Organization Filesystem Representation

In **Standalone** and **Synced** modes, organizations appear on the filesystem at two levels:

**Per-organization configuration directory** — Each organization has an `organization-config.yml` file inside its ADR data directory. This file holds organization-specific settings, such as ADR templates and the models for embedding, summarization, and the Web UI LLM.

```
{org-adr-path}/
├── organization-config.yml      # Per-org settings
└── templates/
    └── adr-template.md           # Default ADR template (embedded in binary)
```

**ADR data directory** — An organization's ADR files live in a directory configured in the global `.decision-forge/config.yml` under `organizations.<UUID>.path` (e.g., `docs/adr`). This path is relative to the project root and is created by `dfcli init`. The `organization-config.yml` file and the `templates/` directory live inside this ADR data directory, not at the project root.

The global `.decision-forge/config.yml` file adds project-wide settings to the per-org configs. These include the mapping of organization UUIDs to ADR data paths.

### Organization Scope

An organization can be any scope of responsibility: a single product, a subsystem, a group of products, or a whole company. The file system and API do not enforce a hierarchy; all ADRs are stored flat under the organization prefix.

**Standalone mode** limitation: multi-org support is unavailable. The CLI and the spawned local web server work on one organization at a time. Multi-organization workflows need Synced or Cloud mode.

### Organizational Parent Links

Organizations can declare **parent relationships** to other organizations. An organization may have zero, one, or multiple parents. These links are used only for cross-org ADR referencing (see below). They **never** create hierarchical paths in the filesystem or API. All organization resources are always addressed by their own organization identifier.

The system keeps the organizational parent-child graph as a **directed acyclic graph (DAG)**. It rejects setting organization B as a parent of organization A if a directed path already exists from B to A through any chain of parent links. In other words, B must not be a direct or indirect descendant of A. This prevents circular parent chains.

### ADR Ownership

Every ADR exists in exactly one organization. It is stored under that organization's prefix and is never duplicated.

### Cross-Org ADR Referencing

An organization can reference ADRs that belong to any of its parent organizations. For example, an ADR in a sub-project can reference decisions made at the enterprise level. A separate ADR defines the reference mechanism ([cross-adr-reference-linking](cross-adr-reference-linking_49655ebc-a545-4027-90a0-287edeb73dd0.md)).

### Multi-Organization Users

A user can be a member of multiple organizations, possibly with different roles in each.

## Alternatives Considered

| Alternative                                     | Pros                                               | Cons                                                                                                 |
| ----------------------------------------------- | -------------------------------------------------- | ---------------------------------------------------------------------------------------------------- |
| Subdomain per organization (`org.example.com`)  | Clean separation; easy to configure per-org SSO    | Wildcard DNS and certificate management; harder local development; TLS overhead                      |
| Separate deployment per organization            | Strongest isolation; independent upgrades          | Hard to operate; no shared infrastructure; high cost per organization                                |
| Query-parameter organization (`?org=acme`)      | Simple to implement                                | Clutters URLs; easy to forget or omit; harder to enforce isolation; breaks REST conventions          |
| Static fixed hierarchy (Org > System > Project) | Predictable navigation; clear data model           | Inflexible; does not match all organizational structures; requires migrations when hierarchy changes |
| Single-instance with org label field            | Simplest data model                                | No data isolation; accidental cross-org visibility; requires discipline in every query              |

## Consequences

### Positive

- Organizations get full data isolation within a shared instance
- The flexible organization model (product, module, system, enterprise) matches real-world structures
- Flat organization-prefixed paths keep routing simple and work well with serverless
- Parent links allow cross-org ADR referencing without hierarchical path structures
- Users can be assigned to multiple organizations with different roles per organization
- UUID-based organization identification gives stable references across renames
- The filesystem representation (`organization-config.yml`) allows per-org configuration in Standalone and Synced modes without a database

### Negative

- All repository and service interfaces must carry organization context, which adds more parameters
- The organizational graph needs cycle detection on every parent-link change
- Cross-organization operations (e.g., search across all organizations an admin manages) need explicit aggregate queries
- ADRs cannot be shared across organizations — each ADR belongs to exactly one organization
- Standalone mode cannot use multi-org features without the backend

### Neutral

- Organization context affects every layer of the codebase
- The path-prefix approach matches existing RESTful API design
- Parent link enforcement adds a little overhead when organization relationships change
- The flat namespace keeps routing simple, but it forbids path-based org hierarchies

## Relations

- [per-org-configuration-schema](per-org-configuration-schema_35119b27-c095-4797-84e1-0416730714bb.md) – Defines the `organization-config.yml` YAML schema used in the per-org configuration directory.
- [database-abstraction-layer-to-allow-changing-providers](database-abstraction-layer-to-allow-changing-providers_15e3e2e8-223d-485d-ba09-a3128442cc79.md) – Repository interfaces must accept organization IDs for data isolation
- [openid-connect-authentication-with-bff-pattern](openid-connect-authentication-with-bff-pattern_af5489ce-918b-43cd-ad23-869b2e9bb7d3.md) – User-organization assignments needed in the database
- [serverless-first-backend-architecture](serverless-first-backend-architecture_d315dae6-64f2-4bc2-8792-3c59de480764.md) – Serverless handlers must be organization-aware
- [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md) – Shared packages must handle organization context for ADR operations
- [api-authentication-strategy](api-authentication-strategy_e1dfae11-aeec-44ce-94cf-18f732866c45.md) – Authentication identifies the user; organization permissions are resolved from the database
- [cross-adr-reference-linking](cross-adr-reference-linking_49655ebc-a545-4027-90a0-287edeb73dd0.md) – Defines the reference format for cross-org ADR links
- [operational-modes-and-sync-architecture](operational-modes-and-sync-architecture_1142ce76-524e-47b1-84b7-46e45959f37b.md) – Each organization carries a single mode switch; the org isolation model determines SPOT ownership and cross-org capabilities per mode.
- [backend-sync-api](backend-sync-api_73c671b4-da77-46e9-9fc8-042423a54add.md) – Sync endpoints belong to an organization; the org's mode controls whether Git → DB ingest or DB → Git export is allowed.
- [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) – The AI opt-in is per-organization, so different orgs in a multi-org deployment can have AI on or off independently.
