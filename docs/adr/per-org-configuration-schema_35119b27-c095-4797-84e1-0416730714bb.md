---
id: 35119b27-c095-4797-84e1-0416730714bb
status: superseded
supersededBy: single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md
date: 2026-06-21
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |
  Shared contract between the Go structs in pkg/config/org_config.go and all consumers of organization-config.yml.
labels:
  - Process
  - Technology
  - Data
---

# Per-Org Configuration Schema

## Context

DecisionForge needs a well-defined schema for per-organization configuration files (`organization-config.yml`). While the file location is covered by the [filesystem-configuration-layout](filesystem-configuration-layout_33bfe3e1-b282-4eb7-a440-ac2fed52c192.md) ADR and the organizational boundary by the [organization-based-isolation](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md) ADR, the actual YAML schema — what fields are valid, their types, and semantics — has not been explicitly documented.

Without a documented schema:

- Implementations drift: the Go structs in `pkg/config/org_config.go` may diverge from what consumers expect.
- Users editing `organization-config.yml` by hand have no reference for valid fields.
- Future extensions (model selections, provider configs) have no established pattern to follow.

This ADR establishes the `organization-config.yml` schema as a shared contract.

## Decision

The per-org configuration file (`organization-config.yml`) uses the following YAML schema:

```yaml
mode: standalone
templates:
  - name: "Default ADR template"
    path: "templates/adr-template.md"
```

### Schema Specification

#### `mode` (string, optional, default `standalone`)

The operational mode for this organization. Determines the single point of truth (SPOT) and available CLI features.

| Value | SPOT | CLI `edit` | CLI `create` | CLI `list` | CLI `lint` |
| ----- | ---- | ---------- | ------------ | ---------- | ---------- |
| `standalone` | Local Git repo | Yes | Yes | Yes | Yes |
| `synced` | Git repo | Yes | Yes | Yes | Yes |
| `cloud` | Database | Error | Error | Yes | Yes |

When absent, defaults to `standalone`. See [operational-modes-and-sync-architecture](operational-modes-and-sync-architecture_1142ce76-524e-47b1-84b7-46e45959f37b.md) for the full mode semantics.

#### `templates` (list of `TemplateRef`, required if templates are used)

A list of template references available to the organization. Each entry is a `TemplateRef` with:

| Field  | Type   | Required | Description                                              |
| ------ | ------ | -------- | -------------------------------------------------------- |
| `name` | string | yes      | Human-readable name for the template                     |
| `path` | string | yes      | Path relative to the organization's ADR data directory   |

Template paths are **relative** to the organization's ADR data directory (e.g., `docs/adr/` as configured in `.decision-forge/config.yml` under `organizations.<UUID>.path`). They must not contain `..` components that would resolve outside the ADR directory.

### Type Mappings (Go)

The schema maps directly to Go structs in `pkg/config/org_config.go`:

- `TemplateRef` — `{Name string, Path string}` with `yaml:"name"` and `yaml:"path"` struct tags
- `OrgConfig` — `{Mode string, Templates []TemplateRef}` with `yaml:"mode,omitempty"` and `yaml:"templates"` struct tags

### File Location

`organization-config.yml` lives **inside** the organization's ADR data directory, not at the project root:

```
{org-adr-path}/
├── organization-config.yml
└── templates/
    └── adr-template.md
```

### Default Contents

When `dfcli init` creates the file, it contains one entry (the `mode` field is omitted, defaulting to `standalone`):

```yaml
templates:
  - name: "Default ADR template"
    path: "templates/adr-template.md"
```

This references the canonical ADR template at `docs/adr/templates/adr-template.md`. The template is embedded into the binary via `go generate ./pkg/adrtemplate/`, which copies the canonical file to `pkg/adrtemplate/adr-template.md` (gitignored). On `dfcli init`, the embedded content is written to `{org-adr-path}/templates/adr-template.md`.

### Future Extension Pattern

The `mode` field is now implemented. Additional top-level keys may be added in future iterations following the same YAML conventions. For example, model selections and an AI opt-in would be added as sibling keys to `templates`:

```yaml
templates:
  - name: "Default ADR template"
    path: "templates/adr-template.md"
ai:
  enabled: false
models:
  llm: "gpt-4"
  embedding: "text-embedding-3-small"
```

The `ai.enabled` flag (or equivalent) is the per-organization opt-in introduced by [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md); its exact shape will be finalized when the model fields converge. Note also that for the backend to enforce mode-gated restrictions (e.g., read-only CRUD in Synced mode, per [backend-sync-api](backend-sync-api_73c671b4-da77-46e9-9fc8-042423a54add.md)), the `mode` must be persisted in the database for Cloud/Synced-backed orgs — not only in this filesystem file.

Unknown keys in the YAML file are preserved during round-trip saves (following the same pattern as `config.yml`).

## Alternatives Considered

| Alternative                       | Pros                                           | Cons                                                          |
| --------------------------------- | ---------------------------------------------- | ------------------------------------------------------------- |
| Single flat global config         | One file to manage; simpler code               | No per-org separation; org configs mixed with global settings |
| JSON Schema for validation        | Strict validation; auto-complete in editors    | Requires separate tooling; not natively supported in Go       |
| Go struct-only (no schema doc)    | Single source of truth in code                 | Users cannot hand-edit; no reference for external consumers   |
| CUE / Dhall configuration language| Type-safe; programmable                        | High learning curve; not widely adopted in Go ecosystem       |

## Consequences

### Positive

- Clear contract between Go code, users, and tooling for `organization-config.yml`
- Template paths are relative to the ADR directory, making the config portable across machines
- Future extensions follow a documented pattern
- Unknown keys are preserved, allowing forward-compatible additions

### Negative

- Schema must be kept in sync with Go structs manually (no code generation yet)
- No automated YAML schema validation at load time (future consideration)

### Neutral

- The schema is deliberately minimal in this iteration; model/LLM fields are deferred
- Template paths being relative means templates must live inside or be reachable from the ADR directory

## Relations

- [filesystem-configuration-layout](filesystem-configuration-layout_33bfe3e1-b282-4eb7-a440-ac2fed52c192.md) – Defines where `organization-config.yml` lives and the overall config directory layout.
- [global-configuration-schema](global-configuration-schema_b8afe478-ad4c-4f89-831f-e97ef19d4057.md) – Defines the schema for `config.yml`; this ADR extends the same YAML conventions to per-org config.
- [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md) – Defines the organizational boundary that per-org config applies to.
- [operational-modes-and-sync-architecture](operational-modes-and-sync-architecture_1142ce76-524e-47b1-84b7-46e45959f37b.md) – Defines the three operational modes (`standalone`, `synced`, `cloud`) that the `mode` field selects.
- [backend-sync-api](backend-sync-api_73c671b4-da77-46e9-9fc8-042423a54add.md) – Backend enforcement of mode-gated writes depends on `mode` being persisted in the database, not only in this filesystem config.
- [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) – Introduces the per-organization AI opt-in that will live alongside `mode` in `organization-config.yml`.
- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) – This decision is also superseded by this record.
