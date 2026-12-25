---
id: 5c8fcb7a-17bb-4aae-9ea2-7152e636a28f
status: accepted
supersededBy: ""
date: 2026-10-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Supersedes the bbolt database, the database abstraction layer, the global and per-organization configuration schemas, and the filesystem layout record.
labels:
  - Data
  - Technology
  - Process
---

# Filesystem as the Only Storage and Configuration Source

## Context

The earlier system proposed an embedded key-value database, a repository abstraction for provider flexibility, and a configuration hierarchy with global and per-organization files. None of these were justified by a current need: the corpus is a few hundred Markdown files, the user is one person, and Git already provides versioning and recovery.

The product promise is that ADRs remain ordinary files that the user owns. A database, even an embedded one, makes the tool the owner of the data and adds a migration surface that has to be maintained forever.

## Decision

All durable state is stored as files in the project repository.

### Layout

```
<project-root>/
  .decision-forge/
    config.yml                 # project configuration, no secrets
  docs/adr/
    <kebab-title>_<uuid>.md
    .embeddings/               # derived, gitignored, hidden embedding sidecars
      <kebab-title>_<uuid>.md.embedding.<model-slug>-<model-hash>.json
    .summaries/                # derived, gitignored, hidden LLM summary sidecars
      <kebab-title>_<uuid>.md.summary.<model-slug>-<model-hash>.json
    .gitignore                  # ignores .embeddings/ and .summaries/
    attachments/
      <name>_<adr-uuid>.<ext>
    templates/
      adr-template.md
```

- `adr_dir` in the config selects the ADR directory. It defaults to `docs/adr`.
- `.decision-forge/config.yml` is the only configuration file inside the repository. It is shared, hand-editable, tracked project configuration only: corpus layout, templates, labels, attachments, and `project_id`. It contains no secrets; API keys are referenced, never stored. User preferences and AI setup live outside the repository in the OS user config directory keyed by `project_id`.
- Embedding vectors are disposable sidecars stored in a hidden `.embeddings/` subdirectory of the ADR directory. They can be deleted at any time and are recreated on demand. The ADR directory's `.gitignore` ignores `.embeddings/`; initialization and cache writes preserve existing ignore rules while ensuring the rule is present.
- LLM-generated short summaries and labels are disposable sidecars in a hidden `.summaries/` subdirectory, keyed by the raw ADR Markdown SHA-256 and the configured summary model (`ai_summary_model`), which is independent of the chat model. They are generated lazily by `list_adrs` or refreshed in the background while `dfcli web` runs when `sidecar_auto_update` is enabled (default on), and can be deleted at any time. The same directory also caches the two- or three-sentence single-ADR AI preview, keyed by model and content hash like the list summaries. The same `.gitignore` also ignores `.summaries/`.
- There is **one** project root per setup and no global configuration file.

### Configuration keys

The shared v1 configuration in `config.yml` is deliberately small and flat:

```yaml
version: 1
project_id: 00000000-0000-4000-8000-000000000000
adr_dir: docs/adr
templates:
  - name: Default ADR template
    path: templates/adr-template.md
labels:
  - Process
  - Technology
attachments:
  max_file_bytes: 10485760
```

Personal AI, watcher, and update-policy settings (`ai_provider`,
`ai_opencode_plan`, `ai_enabled`, `ai_key_scope`, models, prompts,
`ai_cost_cap_usd`, `ai_run_timeout_seconds`, `ai_web_search_provider`,
`sidecar_auto_update`, `ai_auto_keep_oldest_changes`, `watcher_enabled`,
`watcher_debounce_ms`) live in the per-project `ai-settings.yml` in the OS user
config directory, never in `config.yml`. Prompt keys are optional and omitted
while they equal the built-in default; a later default update therefore reaches
projects that never customized the prompt. Each prompt is bounded in UTF-8
bytes: the chat system prompt at 8 KiB and the compaction, rerank, and answer
prompts at 4 KiB. `GET /api/config` exposes those limits as read-only
`promptLimits` metadata so the SPA validates against the same values. Both run
limits accept `0`, which disables them; when a key is absent the defaults
(0.50 USD, 1800 s) apply. The attachment policy lives in the deliberate nested
block `attachments.max_file_bytes` (default 10 MiB). Further keys —
`server.port` — arrive with the feature slices that consume them, in the same
flat style.

Unknown keys are tolerated and preserved on write. The configuration is hand-editable and VCS-tracked, so a tool-driven save must not destroy content the user added; rejecting unknown keys would also make a web-UI save fail for a file that the previous release accepted. Unknown keys are not interpreted. The config API exposes `pendingChangeLimit` and the built-in `promptDefaults` as read-only metadata, so Settings can state the 200-file auto-keep threshold and reset the three editable prompts without duplicating prompt text in the SPA.

### Write behavior

- Writes are atomic: write to a temporary file in the same directory, flush, then rename over the target.
- The service writes `config.yml` through `PUT /api/config`. The write uses the same atomic helper, requires an `If-Match` ETag (stale writes fail with 412), and preserves unknown keys, key order, and comments. It also removes stored prompt keys that equal a built-in default, under the config lock. The service resolves the current config (and the repositories derived from it) per request, so config changes — including `adr_dir`, template add/remove/reorder, and the API provider — apply immediately without a restart.
- The service never writes outside the configured ADR directory and its `attachments/` subdirectory. Paths are resolved and checked after cleaning; symlink and junction components below trusted roots are rejected, while the root itself may be a link (see [reject filesystem links below trusted roots](reject-filesystem-links-below-trusted-roots_a63fa2d9-317c-4758-8573-5e0504278330.md)). A shared corpus whose `adr_dir` is itself a link requires the config-file-only opt-in `allow_linked_adr_dir: true`; the resolved target is pinned at load and links inside it are still rejected.
- The corpus metadata index and semantic vector index live only in memory. No authoritative index file is persisted, so there is no second source of truth to repair. The metadata snapshot retains no ADR bodies; requests trust the invalidated snapshot after own writes, watcher `ChangeSet` invalidation, config changes, or a manual refresh. An external edit that preserves size and modification time remains the known caveat until a hint or refresh observes it.
- File watching reports added, changed, and removed paths; the repository applies only those paths to the metadata index rather than clearing the whole snapshot. A full rescan is explicit (`Reload`/`Invalidate`) or recovered on a missed event, not trusted implicitly.
- File names are compared case-insensitively for conflict detection on case-insensitive filesystems, while the stored name is preserved.

### No storage abstraction

The domain reads and writes through a small filesystem package. There is no `Repository` interface with a single implementation, no database driver, and no pluggable backend. If a second storage backend ever becomes a real requirement, that is a new decision with a concrete driver.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Filesystem plus Git (chosen) | Data ownership; readable in any tool; history for free; zero migration | No transactions across files; depends on atomic rename semantics |
| bbolt embedded KV store | Fast lookups; single file | Opaque binary data; duplicates Git; migrations; the tool owns the data |
| SQLite | Query power; transactions | Same ownership problem; unnecessary for a few hundred documents |
| Database abstraction layer | Future provider flexibility | An abstraction with one implementation; hides the only behavior that matters |
| Persisted index file | Faster startup on large corpora | Second source of truth; stale-index bugs; corruption recovery |

## Consequences

### Positive

- Every byte the product stores can be read, diffed, and repaired by hand.
- Backup is `git clone`; recovery is `git checkout`.
- The storage layer is small enough to test exhaustively.
- Deleting embedding or summary sidecars is always safe; search and `list_adrs` recreate them on demand.

### Negative

- Startup parses the corpus instead of reading an index. At 200 ADRs this is measured in milliseconds, not seconds.
- Cross-file operations (rename with reference rewrite) are not transactional. The tool writes in a deterministic order and reports partial failure; Git is the recovery path.
- Atomic rename is not equally strong on every filesystem. The service detects and reports failures instead of pretending the write succeeded.

### Neutral

- The config format is YAML because it is the least surprising for a Go tool and for hand editing. The schema is validated on load.
- Derived caches are allowed because they are disposable and namespaced by content or model version.

## Relations

- [Single-Project, Local-First Workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md) — why there is no backend.
- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — the file format stored here.
- [Attachments Owned by Their ADR](attachments-owned-by-their-adr_0913570f-9085-4d86-90e2-68b7566a6008.md) — the attachments subtree.
- [Whole-Document Semantic Retrieval with an In-Memory Index](whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md) — the embedding cache.
- [Secrets in the OS Keychain](secrets-in-the-os-keychain_208591fc-0ee5-4c2a-9552-707dacfc864f.md) — why the config holds references, not keys.
