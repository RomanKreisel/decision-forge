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

The CLI, the spawned local web server, and future backends all need to read project-wide configuration from `.decision-forge/config.yml`. Without a shared, documented schema, different components may read the same configuration file in different ways. That would cause inconsistencies and subtle bugs.

The `filesystem-configuration-layout` ADR defines the directory structure and file locations. It does not specify the exact schema of `config.yml`. All components that read this file need a formal schema as a shared contract.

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

- **`version`** (int, required) — Schema version number. It is currently `1`. It is incremented when breaking changes are made to the schema. Readers must check this field and reject unknown versions.
- **`default_org`** (string, required) — UUID of the default organization. The system uses it when no organization is specified explicitly. It must match one of the keys in `organizations`.
- **`organizations`** (map, required) — A map from organization UUIDs to their configuration. Each key is a UUID string.
  - **`<UUID>.path`** (string, required) — Relative path from the project root to the directory that contains this organization's ADR files. `init` creates this directory. The system expects it to exist at read time. Paths are stored with forward slashes (`/`) so they work across operating systems. On load, the CLI resolves them with `filepath.FromSlash`. It rejects absolute paths and paths that escape the project root.

### Conformance

- All code that reads `.decision-forge/config.yml` must parse the `version` field first. It must reject the file if the version is not supported.
- Read and write operations must preserve unknown keys, so newer data keeps working with older code.
- UUIDs must use the standard 8-4-4-4-12 lowercase hex format.

## Alternatives Considered

| Alternative                         | Pros                                               | Cons                                                                                       |
| ----------------------------------- | -------------------------------------------------- | ------------------------------------------------------------------------------------------ |
| JSON Schema                         | Formal validation; widespread tooling               | Adds another dependency (JSON Schema validator); schema is separate from Go types          |
| Protocol Buffers                    | Strong typing; cross-language codegen               | Heavyweight for a local config file; requires compilation step; poor human readability     |
| No formal schema (document only)    | Simplest approach; no validation code needed        | Every component independently parses config; drift between implementations inevitable       |
| Go struct tags as schema            | Single source of truth; no additional tooling       | No formal documentation; schema is implicit in code; harder for non-Go components to adopt |

## Consequences

### Positive

- All components (CLI, web server, and future backends) read the configuration in the same way.
- The `version` field gives a clear migration path for future schema changes.
- YAML is easy for humans to read and edit, and it matches the existing toolchain.
- Preserving unknown keys keeps files working when new fields are added.

### Negative

- Schema changes require updating all consumers at the same time.
- There is no automated JSON Schema validation. Errors are caught at parse time.
- The `version` field adds a small amount of work to every read operation.

### Neutral

- The schema is minimal and focused on the `init` command's output. Future ADRs will add more fields, such as provider settings and operating mode.
- UUID-based organization keys match the organization identification scheme in the organization isolation ADR.

## Relations

- [filesystem-configuration-layout](filesystem-configuration-layout_33bfe3e1-b282-4eb7-a440-ac2fed52c192.md) — Defines the `.decision-forge/` directory structure and file locations that this schema uses.
- [organization-based-isolation-for-adr-workspaces](organization-based-isolation-for-adr-workspaces_390c7640-c057-409e-b5d8-94404aee87a2.md) — The organization UUIDs in this schema are the same identifiers defined in that ADR.
