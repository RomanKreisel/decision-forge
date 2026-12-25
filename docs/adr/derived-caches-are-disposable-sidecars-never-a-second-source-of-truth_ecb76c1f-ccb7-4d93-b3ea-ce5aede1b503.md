---
id: ecb76c1f-ccb7-4d93-b3ea-ce5aede1b503
status: accepted
supersededBy: ""
date: 2026-11-30
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Data
  - Performance
  - AI
---

# Derived caches are disposable sidecars, never a second source of truth

## Context

DecisionForge writes artifacts beside the ADR Markdown that no human authors: LLM summaries and labels, the AI preview, and embedding vectors for semantic retrieval. They already sit in hidden `.summaries/` and `.embeddings/` subdirectories, and
[Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md)
calls them derived and disposable.

Each artifact has re-argued its own lifecycle, so no rule answers the recurring question: is this user data or a cache, where does it live, when is it stale, and may a write read it? Without that rule the boundary drifts — a cached label a write trusts is no longer a cache, and a committed cache becomes a second source of truth that must be merged, migrated, and repaired.

## Decision

### Classification rule

An artifact is a **derived cache** when

1. its full content can be recomputed from ADR Markdown, the template, or other committed files plus configuration, and
2. no human authors it and no decision depends on its exact bytes.

Summaries, labels, AI previews, embedding vectors, and future retrieval or ranking artifacts fall under this rule. Human-authored files — ADRs, templates, attachments, configuration — never do.

> **Amendment 2026-12-07 — project-defined labels.** [Project-defined ADR labels](project-defined-adr-labels_df11ab7a-4415-4278-b106-3b4b41c42c38.md) adds optional `labels` to ADR frontmatter. They are human-reviewed selections from a human-owned project taxonomy, not model-generated cache entries; the AI only proposes from that taxonomy. The LLM summary sidecar no longer carries labels. The derived-cache rule above is unchanged.

> **Amendment 2026-12-25 — trusted in-memory corpus snapshot and vector cache.** The filesystem repository retains an immutable in-memory corpus metadata snapshot (UUID, path, filenames/slugs, title, status, date, labels, roles, notes, supersededBy, content SHA-256/ETag, size, mtime; no ADR bodies) and returns cache hits from map lookups instead of walking the directory or reading every file. Own writes patch only the affected entries, the watcher reports added/changed/removed paths through `ApplyChanges`, config changes reset the runtime, and explicit `Reload`/`Invalidate` force a full rebuild; requests trust the snapshot after invalidation. The known caveat is an external edit that preserves both file size and modification time: it stays invisible until a watcher hint, manual refresh, or future background hash verification observes it. Semantic retrieval keeps a `float32` vector index keyed by resolved ADR directory and embedding model, loaded from content-hash-validated sidecars and refreshed lazily for changed, removed, or new ADRs; warm searches read no sidecars. Sidecars remain disposable disk artifacts, never a second source of truth.

### The app must work without sidecars

This is an invariant, not a preference. A project whose `.summaries/` and `.embeddings/` directories are missing, empty, gitignored away, or deleted at any moment must stay fully usable: every ADR is read, edited, created, superseded, deleted, and linted, every list and navigation surface renders, and keyword search as well as AI write paths work — writes validate against ADR Markdown and templates only.

The app may be slower and a cache-only feature such as semantic ranking may be unavailable, but absence is never a failed load, an empty list, or a blocked write.

### Lifecycle

| Concern | Rule |
| --- | --- |
| Creation | Lazily on first use, or in the background while `dfcli web` runs when `sidecar_auto_update` is enabled (default on). The background pass only fills missing or outdated entries; manual create/recreate is unavailable while it is enabled, and cache clearing stays available. |
| Location | One hidden subdirectory per artifact kind inside the ADR directory. |
| Version control | Never committed; the writer and init ensure the `.gitignore` rule exists. |
| Identity | Content hash of the input plus model, prompt, and schema identity. A mismatch means stale. |
| Invalidation | Stale, corrupt, or unreadable sidecars are discarded and regenerated, never shown as a result. |
| Removal | Deleting or renaming an ADR removes its sidecars; a rescan removes orphans. |
| Write safety | A sidecar is never an input to a write path. |
| Failure | A sidecar write failure degrades the feature visibly and never fails the request. |

A consuming feature defines in its own record how it degrades. Silent partial results are not acceptable: the UI shows the regenerated result or states that the feature is unavailable.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Commit caches to the repository | Zero regeneration cost per clone | Generated diffs on every edit; merge conflicts; stale entries look authoritative |
| One shared cache directory for all artifact kinds | Single place to delete | One policy for artifacts with different lifetimes and identities |
| Persisted index or database as a second source of truth | Fast startup on large corpora | Must be repaired and migrated; contradicts the single-storage decision |
| Summaries and labels in the ADR frontmatter | Everything in one file, readable to plain readers | Machine-generated fields pollute a human-authored document, change on every model switch, and make git merges harder with more frequent conflicts |
| In-memory cache only | Simplest lifecycle | Every restart pays the full token cost again |

## Consequences

### Positive

- Clones and backups stay small and free of generated diffs.
- A model or schema change is safe: the old version is abandoned, not migrated.
- Repair is a directory delete followed by regeneration.
- ADR Markdown remains the only authoritative state.

### Negative

- Lazy or background generation can still show visible waiting before sidecars exist; automatic updates may consume provider tokens without an explicit click unless disabled.
- Token cost is repaid per clone and per model change; regenerated summaries can differ slightly.
- Deleting, renaming, and external edits must keep two lifecycles consistent.
- Every consuming feature needs a tested degraded path, because a missing cache is normal.

### Neutral

- File naming, schema version, and hash fields belong to the records that introduce each artifact kind.
- Sidecars stay inspectable JSON on disk.

## Relations

- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) — the layout and `.gitignore` rule these artifacts live under.
- [Whole-Document Semantic Retrieval with an In-Memory Index](whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md) — the embedding sidecars this rule governs.
- [AI as a Gated Capability](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) — why missing AI-derived artifacts is a normal operating state.
- [App-owned state lives under .decision-forge/, never in the ADR directory](app-owned-state-lives-under-decision-forge-never-in-the-adr-directory_5fc1a55e-a58e-4a2e-8146-1f7704452424.md) — the other category of non-content files.