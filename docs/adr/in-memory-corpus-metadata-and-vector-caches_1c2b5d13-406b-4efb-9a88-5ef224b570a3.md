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

ADR Markdown remains the only durable corpus, but reading the product promise at increasing corpus sizes exposed a scaling cost: corpus operations parsed every ADR body on each request, and snapshot patches rebuilt maps and short IDs for the whole corpus. At 10,000 ADRs the measured baseline was roughly 59 seconds for a cold list, 33 seconds for validation, 76 seconds for an update, 77 seconds for a create, and 45 seconds for a delete. Semantic search also read every `.embeddings/` sidecar on each query and performed per-hit repository lookups even though the search response needed only metadata until the final ranking.

The governing constraints are already established:

- ADR Markdown is the single source of truth, and no persistent database or second authoritative index may be introduced ([Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md)).
- Embedding sidecars are disposable derived artifacts that can be deleted and regenerated at any time ([Derived caches are disposable sidecars, never a second source of truth](derived-caches-are-disposable-sidecars-never-a-second-source-of-truth_ecb76c1f-ccb7-4d93-b3ea-ce5aede1b503.md)).
- Semantic retrieval is whole-document, in-memory, provider-gated, and falls back through the existing summary/fallback paths when embeddings fail ([Whole-Document Semantic Retrieval with an In-Memory Index](whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md)).

The product needs local metadata work and warm semantic queries to stay fast without turning either cache into durable state.

## Decision

### Immutable, body-free corpus metadata snapshot

- The long-lived repository/API runtime retains an immutable in-memory metadata snapshot for the resolved ADR directory. Each entry stores UUID, path, filename/slug, title, status, date, labels, roles, notes, supersededBy, content SHA-256/ETag, size/mtime, and the keys of attachment references parsed from its body. Bodies are not retained in the snapshot.
- The snapshot maintains map lookups for path, UUID, filename, filename slug, and the title-derived slug lookup, plus sorted UUIDs and shortest IDs computed once with the linear `adr.ShortestUniquePrefixes` helper. Metadata reads, filename/path/UUID-prefix resolution, status facets, and duplicate checks do not walk the directory or read ADR files per request.
- `GetAdr` reads the one requested file. Semantic search reads only the selected top-K hit bodies. Explicit full-body scans remain opt-in for lint-all, export, fixer, reference-rewrite, and keyword tasks.
- Published snapshots are immutable and updated with copy-on-write patches that touch only affected maps and entries. Own writes patch the affected entry from the bytes already written; the watcher coalesces changes into one `ChangeSet{Added,Changed,Removed}` and applies a batch as one snapshot publication; configuration changes reset the runtime; `Reload` and `Invalidate` rebuild from disk. Short IDs stay stable for in-place content or title updates and are recomputed with the linear helper only when the unique UUID set changes. Replacing an ADR drops its old cached attachment references.
- Draft link normalization uses the cached slug lookup through `SlugLookupProvider`. In-flight validation and lint use a metadata-backed `adr.Corpus` with cached attachment references, walking only the draft and related in-flight draft bodies; duplicate ID/title, filename, label, supersededBy, and body-link rules stay on the same lint path. Repositories without the capability fall back to the full corpus constructor.
- Requests trust the snapshot after invalidation. An external edit that preserves both file size and modification time remains invisible until a watcher hint, manual refresh, or future background hash verification observes it. This preserved-timestamp caveat is accepted for the cache contract.
- Snapshot publication is concurrency-safe: readers hold an immutable snapshot while writers serialize patches and publish a new pointer under the repository lock.

### Model-specific float32 vector cache

- Semantic retrieval keeps a `rag.VectorIndex` keyed by resolved ADR directory and embedding model. Entries are contiguous `float32` vectors with metadata and a by-ID map; only the active embedding model is cached in memory.
- The per-ADR `.embeddings/*.json` sidecars remain the disposable on-disk contract. A cold load or model switch reads each valid sidecar once, validates schema, model, content SHA-256, and vector dimensions, and converts vectors to `float32`. Missing, stale, corrupt, or wrong-dimension sidecars cause only those ADR bodies to be read and embedded in batches through the existing limiter/workers, then written atomically.
- A warm search embeds only the query, filters and facets from metadata, accumulates cosine similarity in `float64` over `float32` vectors, applies the relevance threshold and top-K selection, and reads only the selected hit bodies. Warm searches perform zero sidecar reads and no per-hit repository scan.
- On provider failure, existing valid entries stay resident and the current error/fallback semantics apply. Watcher notifications and own writes invalidate only affected paths; refresh happens lazily on the next search. Index loads are serialized.
- The long-lived API runtime owns and shares the vector index across semantic search and the chat `search_adrs` tool. The CLI single-command loader uses the same cache types and metadata path.
- Expected memory is about 61 MB for 10,000 × 1,536 `float32` vectors and about 614 MB for 100,000 × 1,536; the body-free metadata snapshot stays in the low tens of MB at 100,000 ADRs. Revisit a packed binary or memory-mapped cache only if the 614 MB case becomes unacceptable.
- An opt-in scale harness measures cold versus warm phases (corpus index, vector load, cosine, body reads, rerank/answer) and enforces the warm local-overhead target with zero sidecar reads and zero embedded documents.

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

- Warm metadata operations, validation, link normalization, and writes avoid full-body scans and scale linearly with corpus size.
- Warm semantic search performs only a query embedding, metadata filtering, vector cosine scoring, top-K body reads, and the existing rerank/answer stage.
- Sidecars remain disposable and the corpus remains portable; deleting derived cache directories still leaves the project usable.
- Memory use is bounded and predictable, and the snapshot plus vector cache are shared by the long-lived API runtime.
- Snapshot patches preserve published immutability and keep short IDs stable for in-place edits.

### Negative

- Cache invalidation and attachment-reference refresh are correctness-critical; a missed invalidation can serve stale metadata until a watcher event or reload.
- External edits that preserve size and modification time are not observed until a watcher hint, manual refresh, or background hash verification.
- Every process pays startup scan/parse cost, and a 100,000-ADR corpus with 1,536-dimensional vectors costs roughly 614 MB of vector memory.
- Switching embedding models discards the warm model cache and pays a cold load/embed cycle; the cache adds code and test complexity across repository, watcher, API, and RAG paths.

### Neutral

- There is no index file to repair; the metadata snapshot and vector index live only in memory and are rebuilt on start.
- Explicit full-body scans remain for lint-all, export, fixer, reference-rewrite, and keyword tasks.
- Sidecars remain inspectable JSON on disk; the in-memory vector representation is an implementation cache, not a new storage format.
- Configuration changes reset the runtime caches, and provider failures keep the existing semantic fallback behavior.

## Relations

- [Whole-Document Semantic Retrieval with an In-Memory Index](whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md) — defines the search ranking, embedding provider, fallback, and sidecar schema that this cache lifecycle serves.
- [Derived caches are disposable sidecars, never a second source of truth](derived-caches-are-disposable-sidecars-never-a-second-source-of-truth_ecb76c1f-ccb7-4d93-b3ea-ce5aede1b503.md) — sidecars stay disposable; the in-memory caches never become durable state.
- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) — ADR Markdown remains the single source of truth with no persistent index file.
- [ADR Structure Definition](adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) — the frontmatter, naming, and linking rules this record follows.
