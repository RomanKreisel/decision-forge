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

The earlier system proposed an embedded key-value database, a repository abstraction for provider flexibility, and a configuration hierarchy with global and per-organization files. No current need justified these. The corpus is a few hundred Markdown files, the user is one person, and Git already provides versioning and recovery.

The product promise is that ADRs remain ordinary files that the user owns. A database, even an embedded one, makes the tool the owner of the data. It also adds a migration surface that must be maintained forever.

## Decision

All durable project data is stored as files. Shared project data lives in the project repository; personal preferences and AI settings live in the OS user config directory, keyed by `project_id`.

### Layout

```
<project-root>/
  .decision-forge/
    config.yml                 # project configuration, no secrets
    chat/                      # app-owned transcript and undo journal, gitignored
      changes/                 # pending change sets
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
- `.decision-forge/config.yml` is the only configuration file inside the repository. It holds only shared, hand-editable, tracked project configuration: corpus layout, templates, labels, attachments, and `project_id`. It contains no secrets. API keys are referenced, never stored. User preferences and AI setup live outside the repository in the OS user config directory, keyed by `project_id`.
- App-owned state lives under `.decision-forge/`, never in the ADR directory (see [App-owned state lives under .decision-forge/, never in the ADR directory](app-owned-state-lives-under-decision-forge-never-in-the-adr-directory_5fc1a55e-a58e-4a2e-8146-1f7704452424.md)). The chat transcript and undo journal live under `.decision-forge/chat/`; the project `.gitignore` ignores that directory.
- Embedding vectors are disposable sidecars in a hidden `.embeddings/` subdirectory of the ADR directory. They can be deleted at any time and are recreated on demand. The ADR directory's `.gitignore` ignores `.embeddings/`. Initialization and cache writes keep existing ignore rules and make sure this rule is present.
- LLM-generated short summaries and labels are disposable sidecars in a hidden `.summaries/` subdirectory. They are keyed by the raw ADR Markdown SHA-256 and the configured summary model (`ai_summary_model`). That model is independent of the chat model. `list_adrs` generates them lazily. When `sidecar_auto_update` is enabled (default on), they are also refreshed in the background while `dfcli web` runs. They can be deleted at any time. The same directory also caches the two- or three-sentence single-ADR AI preview. Like the list summaries, that cache is keyed by model and content hash. The same `.gitignore` also ignores `.summaries/`.
- There is **one** project root per setup and no global configuration file.

### Configuration keys

The shared v1 configuration in `config.yml` is kept small and flat:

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

Personal AI, watcher, and update-policy settings live in the per-project `ai-settings.yml` in the OS user config directory, never in `config.yml`. These settings are `ai_provider`, `ai_opencode_plan`, `ai_enabled`, `ai_key_scope`, models, prompts, `ai_cost_cap_usd`, `ai_run_timeout_seconds`, `ai_web_search_provider`, `sidecar_auto_update`, `ai_auto_keep_oldest_changes`, `watcher_enabled`, and `watcher_debounce_ms`. Prompt keys are optional. The system omits a prompt key while its value equals the built-in default. A later default update therefore reaches projects that never customized that prompt. Each prompt has a UTF-8 byte limit. The chat system prompt limit is 8 KiB. The compaction, rerank, and answer prompt limits are 4 KiB. `GET /api/config` exposes these limits as read-only `promptLimits` metadata. The SPA then validates against the same values. Both run limits accept `0`, which disables them. When a key is absent, the defaults apply: 0.50 USD and 1800 s. The attachment policy lives in the nested block `attachments.max_file_bytes` (default 10 MiB), by design. Further keys, such as `server.port`, arrive with the feature slices that use them, in the same flat style.

The system accepts unknown keys and preserves them on write. Users can edit the configuration by hand, and VCS tracks it. A tool-driven save must therefore not destroy content that the user added. Rejecting unknown keys would also make a web-UI save fail for a file that the previous release accepted. The system does not interpret unknown keys. The config API exposes `pendingChangeLimit` and the built-in `promptDefaults` as read-only metadata. Settings can then state the 200-file auto-keep threshold and reset the three editable prompts without repeating prompt text in the SPA.

### Write behavior

- Writes are atomic. The service writes to a temporary file in the same directory, flushes it, and then renames it over the target.
- The service writes `config.yml` through `PUT /api/config`. This write uses the same atomic helper. It requires an `If-Match` ETag, and stale writes fail with 412. It preserves unknown keys, key order, and comments. Under the config lock, it also removes stored prompt keys that equal a built-in default. The service resolves the current config, and the repositories derived from it, on each request. Config changes therefore apply immediately without a restart. These changes include `adr_dir`, adding, removing, or reordering templates, and the API provider.
- The service writes corpus content only inside the configured ADR directory and its `attachments/` subdirectory. It also writes non-content files under `.decision-forge/`: `config.yml` through `PUT /api/config`, the chat transcript and undo journal under `chat/`, ignore rules, and any future app-owned state (see [App-owned state lives under .decision-forge/, never in the ADR directory](app-owned-state-lives-under-decision-forge-never-in-the-adr-directory_5fc1a55e-a58e-4a2e-8146-1f7704452424.md)). Personal settings live in the OS user config directory (`ai-settings.yml`, `ui-state.yml`; see [Local AI Settings in a Separate File](local-ai-settings-in-a-separate-file_46ed74ca-3ea0-43b1-b299-9d7f98392258.md)). Apart from those locations, it never writes repository paths. The service resolves paths and checks them after cleaning. It rejects symlink and junction components below trusted roots, but the root itself may be a link (see [reject filesystem links below trusted roots](reject-filesystem-links-below-trusted-roots_a63fa2d9-317c-4758-8573-5e0504278330.md)). A shared corpus whose `adr_dir` is itself a link requires the config-file-only opt-in `allow_linked_adr_dir: true`. The service pins the resolved target at load and still rejects links inside it.
- The corpus metadata index and semantic vector index live only in memory. The service persists no authoritative index file, so there is no second source of truth to repair. The metadata snapshot keeps no ADR bodies. Requests trust the snapshot after invalidation: after the app's own writes, watcher `ChangeSet` invalidation, config changes, or a manual refresh. An external edit that keeps the same size and modification time remains a known caveat until a hint or refresh sees it.
- File watching reports added, changed, and removed paths. The repository applies only those paths to the metadata index instead of clearing the whole snapshot. A full rescan happens only on explicit `Reload`/`Invalidate` or when the system recovers from a missed event. The code does not assume it implicitly.
- On case-insensitive filesystems, conflict detection compares file names without regard to case. The stored name is preserved.

### No storage abstraction

The domain reads and writes through a small filesystem package. There is no `Repository` interface with only one implementation, no database driver, and no pluggable backend. If a second storage backend ever becomes a real need, that requires a new decision with a concrete driver.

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
- The storage layer is small enough to test fully.
- Deleting embedding or summary sidecars is always safe. Search and `list_adrs` recreate them on demand.

### Negative

- Startup parses the corpus instead of reading an index. At 200 ADRs this takes milliseconds, not seconds.
- Cross-file operations, such as a rename with reference rewrite, are not transactional. The tool writes in a deterministic order and reports partial failure. Git is the recovery path.
- Atomic rename is not equally reliable on every filesystem. The service detects and reports failures instead of pretending the write succeeded.

### Neutral

- The config format is YAML because it is the least surprising choice for a Go tool and for hand editing. The service validates the schema on load.
- Derived caches are allowed because they are disposable and separated by content or model version.

## Relations

- [Single-Project, Local-First Workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md) — why there is no backend.
- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — the file format stored here.
- [Attachments Owned by Their ADR](attachments-owned-by-their-adr_0913570f-9085-4d86-90e2-68b7566a6008.md) — the attachments subtree.
- [Whole-Document Semantic Retrieval with an In-Memory Index](whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md) — the embedding cache.
- [Secrets in the OS Keychain](secrets-in-the-os-keychain_208591fc-0ee5-4c2a-9552-707dacfc864f.md) — why the config holds references, not keys.
