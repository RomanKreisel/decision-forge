---
id: 33bfe3e1-b282-4eb7-a440-ac2fed52c192
status: superseded
supersededBy: filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md
date: 2026-06-12
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Data
  - Process
  - Technology
---

# Filesystem Configuration Layout

## Context

DecisionForge requires configuration at multiple levels:

- **Global settings** — Project-wide configuration that applies across all organizations: paths, default settings, mode selection, provider endpoints.
- **Per-organization settings** — Organization-specific configuration such as which LLM models and embedding providers to use, which ADR templates are available, and organization-specific defaults.
- **Local data** — Runtime data that should never be version-controlled: API keys, authentication tokens, embedding caches, vector index files, and other local state.

The configuration mechanism must work in all three operational modes (Standalone, Synced, Cloud) and must be available offline — especially in Standalone mode where no backend or database is running.

Several forces shaped this decision:

- **Offline requirement** — Standalone mode has no backend or database. Configuration must be readable directly from the filesystem without any external service.
- **Version control integration** — Global and per-org settings should be version-controlled alongside the code. Local/runtime data must be explicitly excluded from VCS.
- **Cross-platform support** — The configuration layout must work on Linux, macOS, and Windows without modification.
- **Single source of truth for local configuration** — The filesystem is the authoritative config store for local settings, even in Cloud Mode where the database is the SPOT for ADR data.
- **Simplicity** — Configuration should be human-readable, human-editable, and follow a predictable directory structure.

## Decision

### Configuration Directory Layout

All DecisionForge configuration lives under a `.decision-forge/` directory at the project root.

```
.decision-forge/
├── config.yml                # Global configuration
├── local/                    # Local data (API keys, caches, etc.)
│   └── .gitkeep
├── .gitignore                # Ignores local/ subdirectory
├── .hgignore                 # Mercurial ignore
├── .bzrignore                # Bazaar ignore
└── ...                       # Additional VCS ignore files
```

#### Global Configuration: `.decision-forge/config.yml`

This file contains project-wide settings that apply across all organizations. Example contents:

- Default organization
- Organizations-Settings, such as paths to ADR directories
- Any other project-wide settings

This file is **version-controlled** (committed to the repository) and is the first file the CLI reads on startup.

#### Local Data: `.decision-forge/local/`

This directory contains runtime data that is **never version-controlled**:

- API keys and authentication tokens
- Embedding caches (downloaded model files, computed embeddings)
- Vector index files for local RAG
- Session state for the spawned local web server
- Log files

The directory is created automatically by the CLI on first use. It is excluded from VCS via `.gitignore`, `.hgignore`, `.bzrignore`, and equivalents for any other VCS in use.

#### VCS Ignore Files

The `.decision-forge/` directory contains VCS-specific ignore files that ensure `local/` is excluded:

- `.decision-forge/.gitignore` — contains `local/`
- `.decision-forge/.hgignore` — equivalent for Mercurial
- `.decision-forge/.bzrignore` — equivalent for Bazaar

These ignore files are themselves **version-controlled** so that all contributors automatically exclude local data.

#### Per-Organization Configuration: `{org-adr-path}/organization-config.yml`

Each organization has its own configuration file inside the organization's ADR data directory:

```
{org-adr-path}/
├── organization-config.yml      # Per-org settings
└── templates/
    └── adr-template.md           # Default ADR template (embedded in binary)
```

Where `{org-adr-path}` is the organization's ADR data directory (e.g., `docs/adr/`, configured in `.decision-forge/config.yml` under `organizations.<UUID>.path`). This file contains organization-specific settings:

- **Templates** — References to ADR template files. Template paths are relative to the organization's ADR directory.
- LLM model selection (different orgs may use different models for cost or quality reasons)

- LLM model selection (different orgs may use different models for cost or quality reasons)
- Embedding model selection
- Web UI LLM model (the model used for the creation interview, review, summary, chat)
- Organization-specific ADR template overrides
- Organization-level defaults

The separation of global config (`.decision-forge/config.yml`) and per-org config (`<organization>/organization-config.yml`) allows shared settings to be defined once and organizational differences to be layered on top.

### Configuration Format: YAML

YAML is chosen as the configuration format because:

- **Human-readable** — YAML is easy to read and write without special tools.
- **Widely supported** — Go has excellent YAML libraries (`gopkg.in/yaml.v3`), and every major language can parse YAML.
- **Nested structures** — YAML naturally represents hierarchical configuration (e.g., nested LLM provider settings).
- **Comments** — YAML supports comments, allowing users to document configuration choices inline.
- **Existing ecosystem** — Many developer tools use YAML (Docker Compose, GitHub Actions, Kubernetes, etc.), making it familiar to the target audience.

## Alternatives Considered

| Alternative                                 | Pros                                                     | Cons                                                                                                                  |
| ------------------------------------------- | -------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------- |
| Environment variables only                  | Simple; follows 12-factor app; no file I/O               | Not structured; hard to manage complex config; no per-org layering; cannot be version-controlled meaningfully         |
| Database storage (via repository interface) | Unified config access; works in Cloud mode               | Requires backend/database — unavailable in Standalone mode; adds latency; config becomes inaccessible when DB is down |
| JSON format                                 | Native JavaScript support (for Web UI); stricter parsing | Less readable for humans; no comments; more verbose for nested structures                                             |
| TOML format                                 | More explicit than YAML; well-defined                    | Less widely supported in Go tooling; less familiar than YAML for DevOps ecosystem                                     |
| Windows Registry / macOS plist              | Platform-native                                          | Not cross-platform; breaks Standalone mode portability between OSes                                                   |

## Consequences

### Positive

- Configuration is always available, even offline — no backend or database required.
- Global and per-org settings are version-controlled alongside the ADRs they configure.
- Local data (API keys, caches) is reliably excluded from VCS via multiple ignore files.
- YAML is human-readable, widely understood, and has excellent Go library support.
- The file layout is simple and predictable — users know exactly where to find and edit configuration.

### Negative

- YAML's flexibility can lead to configuration errors that are only caught at parse time (e.g., subtle indentation issues).
- Per-organization config files require the filesystem layout to be consistent across all team members in Synced mode.
- The `.decision-forge/` directory is a hidden directory, which may surprise users who are not familiar with Unix convention.

### Neutral

- Configuration is read at startup — changes to config files require a restart of the CLI or spawned server.
- The filesystem layout mirrors the project structure (`.decision-forge/` at root, orgs as sibling directories).
- Additional VCS ignore files (`.hgignore`, `.bzrignore`, etc.) need to be maintained as new VCS support is added, but this is a simple additive task.

## Relations

- [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md) – Defines the `organization-config.yml` per-org configuration pattern and the Standalone mode scope where this filesystem layout is the primary config mechanism.
- [per-org-configuration-schema](per-org-configuration-schema_35119b27-c095-4797-84e1-0416730714bb.md) – Defines the `organization-config.yml` YAML schema with the templates structure and field semantics.
- [cli-scope-and-local-server-pattern](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) – The CLI reads `.decision-forge/config.yml` and organization configs on startup to determine operational mode, provider settings, and spawn behavior.
- [llm-integration-for-ai-assisted-adr-workflows](llm-integration-for-ai-assisted-adr-workflows_409ff96c-0592-4ef1-843f-fb1558674b1c.md) – LLM and embedding provider endpoints are configured in `.decision-forge/config.yml` and per-org `organization-config.yml`.
- [adr-structure-definition-legacy](adr-structure-definition-legacy_39322cbe-0537-4d4d-a1c4-87ea97e3e0b7.md) – Establishes the overarching ADR documentation practice that this ADR follows.
