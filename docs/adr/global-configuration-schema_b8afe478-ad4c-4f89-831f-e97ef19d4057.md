---
id: b8afe478-ad4c-4f89-831f-e97ef19d4057
status: superseded
supersededBy: filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md
date: 2026-06-21
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Technology
  - Process
  - Operations
---

# Global Configuration Schema

## Context

The CLI, spawned local web server, and future backends all need to read project-wide configuration from `.decision-forge/config.yml`. Without a shared, documented schema, different components may interpret the same configuration file differently, leading to inconsistencies and subtle bugs.

The `filesystem-configuration-layout` ADR defines the directory structure and file locations, but does not specify the exact schema of `config.yml`. A formal schema is needed as a shared contract between all components that consume this file.

## Decision

Define the following YAML schema for `.decision-forge/config.yml`:

```yaml
version: 1
default_org: "<UUID>"
organizations:
  "<UUID>":
    path: "docs/adr"
```

### Fields

- **`version`** (int, required) — Schema version number. Currently `1`. Incremented when breaking changes are made to the schema. Readers must check this field and reject unknown versions.
- **`default_org`** (string, required) — UUID of the default organization. Used when no organization is explicitly specified. Must match one of the keys in `organizations`.
- **`organizations`** (map, required) — Map of organization UUIDs to their configuration. Each key is a UUID string.
  - **`<UUID>.path`** (string, required) — Relative path from project root to the directory containing ADR files for this organization. Created by `init` and expected to exist at read time. Paths are stored using forward slashes (`/`) for portability across operating systems; the CLI resolves them with `filepath.FromSlash` on load and rejects absolute or project-root-escaping paths.

### Conformance

- All consumers of `.decision-forge/config.yml` must parse the `version` field first and reject the file if the version is not supported.
- Unknown keys must be preserved during read/write operations (to support forward compatibility).
- UUIDs must be in standard 8-4-4-4-12 lowercase hex format.

## Alternatives Considered

| Alternative                         | Pros                                               | Cons                                                                                       |
| ----------------------------------- | -------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| JSON Schema                         | Formal validation; widespread tooling               | Adds another dependency (JSON Schema validator); schema is separate from Go types          |
| Protocol Buffers                    | Strong typing; cross-language codegen               | Heavyweight for a local config file; requires compilation step; poor human readability     |
| No formal schema (document only)    | Simplest approach; no validation code needed        | Every component independently parses config; drift between implementations inevitable       |
| Go struct tags as schema            | Single source of truth; no additional tooling       | No formal documentation; schema is implicit in code; harder for non-Go components to adopt |

## Consequences

### Positive

- All components (CLI, web server, future backends) share the same configuration understanding.
- The `version` field provides a clean migration path for future schema changes.
- YAML is human-readable and human-editable, matching the existing toolchain.
- Forward compatibility via unknown-key preservation prevents breakage when new fields are added.

### Negative

- Schema changes require updating all consumers in lockstep.
- No automated JSON Schema validation — errors are caught at parse time.
- The `version` field adds a small overhead to every read operation.

### Neutral

- The schema is minimal and focused on the `init` command's output; additional fields (e.g., provider settings, operational mode) will be added by future ADRs.
- UUID-based organization keys match the organization identification scheme defined in the organization isolation ADR.

## Relations

- [filesystem-configuration-layout](filesystem-configuration-layout_33bfe3e1-b282-4eb7-a440-ac2fed52c192.md) — Defines the `.decision-forge/` directory structure and file locations that this schema builds upon.
- [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md) — Organizational UUIDs used in this schema are the same identifiers defined in that ADR.
