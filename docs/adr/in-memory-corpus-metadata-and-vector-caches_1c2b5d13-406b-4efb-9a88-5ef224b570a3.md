---
id: 1c2b5d13-406b-4efb-9a88-5ef224b570a3
status: accepted
supersededBy: ""
date: 2026-12-26
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Complements the semantic retrieval and disposable-sidecar decisions. The metadata snapshot, vector index, and sidecars are derived state, never a second source of truth.
labels:
  - Data
  - Performance
  - AI
---

# In-Memory Corpus Metadata and Vector Caches

## Context

ADR Markdown remains the only durable corpus. However, as the corpus grows, the product promise exposes a scaling cost. Corpus operations parsed every ADR body on each request. Snapshot patches rebuilt maps and short IDs for the whole corpus. At 10,000 ADRs, the measured baseline was roughly 59 seconds for a cold list, 33 seconds for validation, 76 seconds for an update, 77 seconds for a create, and 45 seconds for a delete. Semantic search also read every `.embeddings/` sidecar on each query. It did per-hit repository lookups even though the search response needed only metadata until the final ranking.

The main constraints are already established:

- ADR Markdown is the single source of truth. The system may not introduce a persistent database or a second authoritative index ([Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md)).
- Embedding sidecars are disposable derived artifacts. They can be deleted and regenerated at any time ([Derived caches are disposable sidecars, never a second source of truth](derived-caches-are-disposable-sidecars-never-a-second-source-of-truth_ecb76c1f-ccb7-4d93-b3ea-ce5aede1b503.md)).
- Semantic retrieval is whole-document, in-memory, and gated by the provider. It falls back through the existing summary and fallback paths when embeddings fail ([Whole-Document Semantic Retrieval with an In-Memory Index](whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md)).

The product needs local metadata work and warm semantic queries to stay fast without turning either cache into durable state.

## Decision

### Immutable, body-free corpus metadata snapshot

- The long-lived repository/API runtime keeps an immutable in-memory metadata snapshot for the resolved ADR directory. Each entry stores UUID, path, filename/slug, title, status, date, labels, roles, notes, supersededBy, content SHA-256/ETag, size/mtime, and the keys of attachment references parsed from its body. The snapshot does not keep bodies.
- The snapshot keeps map lookups for path, UUID, filename, filename slug, and the title-derived slug lookup. It also keeps sorted UUIDs and shortest IDs, computed once with the linear `adr.ShortestUniquePrefixes` helper. Metadata reads, filename/path/UUID-prefix resolution, status facets, and duplicate checks therefore do not walk the directory or read ADR files on each request.
- `GetAdr` reads only the one requested file. Semantic search reads only the bodies of the selected top-K hits. Explicit full-body scans remain opt-in for lint-all, export, fixer, reference-rewrite, and keyword tasks.
- Published snapshots are immutable. Copy-on-write patches update them and touch only affected maps and entries. The app's own writes patch the affected entry from the bytes already written. The watcher merges changes into one `ChangeSet{Added,Changed,Removed}` and applies a batch as one snapshot publication. Configuration changes reset the runtime. `Reload` and `Invalidate` rebuild from disk. Short IDs stay stable for in-place content or title updates. They are recomputed with the linear helper only when the unique UUID set changes. Replacing an ADR drops its old cached attachment references.
- Draft link normalization uses the cached slug lookup through `SlugLookupProvider`. In-flight validation and lint use a metadata-backed `adr.Corpus` with cached attachment references. They walk only the draft and related in-flight draft bodies. Duplicate ID/title, filename, label, supersededBy, and body-link rules stay on the same lint path. Repositories without this capability fall back to the full corpus constructor.
- Requests trust the snapshot after invalidation. An external edit that keeps the same file size and modification time remains invisible. It stays invisible until a watcher hint, a manual refresh, or future background hash verification sees it. The cache contract accepts this preserved-timestamp caveat.
- Snapshot publication is safe for concurrent access. Readers hold an immutable snapshot. Writers apply patches one at a time and publish a new pointer under the repository lock.

### Model-specific float32 vector cache

- Semantic retrieval keeps a `rag.VectorIndex` keyed by the resolved ADR directory and embedding model. Entries are contiguous `float32` vectors with metadata and a by-ID map. Only the active embedding model is cached in memory.
- The per-ADR `.embeddings/*.json` sidecars remain the disposable on-disk contract. A cold load or model switch reads each valid sidecar once. It validates the schema, model, content SHA-256, and vector dimensions, and converts the vectors to `float32`. Sidecars that are missing, stale, corrupt, or have the wrong dimensions cause only those ADR bodies to be read and embedded. That work runs in batches through the existing limiter and workers, and the results are written atomically.
- A warm search embeds only the query. It filters and builds facets from metadata, accumulates cosine similarity in `float64` over `float32` vectors, and applies the relevance threshold and top-K selection. It then reads only the selected hit bodies. Warm searches do zero sidecar reads and no per-hit repository scan.
- When the provider fails, existing valid entries stay in memory, and the current error and fallback behavior applies. Watcher notifications and the app's own writes invalidate only affected paths. Refresh happens lazily on the next search. Index loads run one at a time.
- The long-lived API runtime owns the vector index and shares it between semantic search and the chat `search_adrs` tool. The CLI single-command loader uses the same cache types and metadata path.
- Expected memory is about 61 MB for 10,000 × 1,536 `float32` vectors, and about 614 MB for 100,000 × 1,536. The body-free metadata snapshot stays in the low tens of MB at 100,000 ADRs. Revisit a packed binary or memory-mapped cache only if the 614 MB case becomes unacceptable.
- An opt-in scale harness measures cold and warm phases: corpus index, vector load, cosine, body reads, and rerank/answer. It enforces the warm local-overhead target with zero sidecar reads and zero embedded documents.

## Alternatives Considered

| Alternative | Pros | Cons |
| ----------- | ---- | ---- |
| Persistent on-disk index or embedded key-value store | Fast startup without parsing | Creates a second source of truth that must be repaired, migrated, and kept consistent with Markdown |
| Full-body rescan on every request | Simple freshness model; no invalidation logic | 10k-scale validation/write operations take seconds to tens of seconds and re-read every body |
| Retain ADR bodies in the metadata snapshot | One-file lookup becomes in-memory | Memory grows with body size; stale copies compete with `GetAdr`'s one-file read and the single-source rule |
| Rebuild all snapshot maps and short IDs on every patch | Straightforward implementation | Quadratic short-ID work and full-map rebuilds dominate update/create/delete at scale |
| Persistent vector database or packed binary cache | Scales beyond memory; survives restarts | New infrastructure or platform-specific storage; unnecessary for a local corpus that fits in memory |
| Read every sidecar on every semantic query | No in-memory vector lifecycle | Cold-equivalent I/O on warm searches; repeated parsing and per-hit scans at scale |

## Consequences

### Positive

- Warm metadata operations, validation, link normalization, and writes avoid full-body scans. Their cost grows linearly with corpus size.
- Warm semantic search performs only these steps: embed the query, filter metadata, score vector cosine, read top-K bodies, and run the existing rerank/answer stage.
- Sidecars remain disposable and the corpus remains portable. Deleting derived cache directories still leaves the project usable.
- Memory use is bounded and predictable. The long-lived API runtime shares the snapshot and vector cache.
- Snapshot patches keep published snapshots immutable and keep short IDs stable for in-place edits.

### Negative

- Cache invalidation and attachment-reference refresh are critical for correctness. A missed invalidation can serve stale metadata until a watcher event or reload.
- The system does not observe external edits that keep the same size and modification time. It sees them only on a watcher hint, a manual refresh, or background hash verification.
- Every process pays the startup scan and parse cost. A 100,000-ADR corpus with 1,536-dimensional vectors uses roughly 614 MB of vector memory.
- Switching embedding models discards the warm model cache and requires a cold load and embed cycle. The cache adds code and test complexity across the repository, watcher, API, and RAG paths.

### Neutral

- There is no index file to repair. The metadata snapshot and vector index live only in memory and are rebuilt on start.
- Explicit full-body scans remain for lint-all, export, fixer, reference-rewrite, and keyword tasks.
- Sidecars remain JSON files that can be inspected on disk. The in-memory vector representation is an implementation cache, not a new storage format.
- Configuration changes reset the runtime caches. Provider failures keep the existing semantic fallback behavior.

## Relations

- [Whole-Document Semantic Retrieval with an In-Memory Index](whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md) — defines the search ranking, embedding provider, fallback, and sidecar schema that this cache lifecycle serves.
- [Derived caches are disposable sidecars, never a second source of truth](derived-caches-are-disposable-sidecars-never-a-second-source-of-truth_ecb76c1f-ccb7-4d93-b3ea-ce5aede1b503.md) — sidecars stay disposable; the in-memory caches never become durable state.
- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) — ADR Markdown remains the single source of truth with no persistent index file.
- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — the frontmatter, naming, and linking rules this record follows.
