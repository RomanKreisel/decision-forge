---
id: 7a8c8f45-d0e3-4ec0-bb6f-64aab5946658
status: accepted
supersededBy: ""
date: 2026-10-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  The outcome metric decides whether RAG is enabled. The evaluation below records the measured result.
labels:
  - Data
  - Performance
  - AI
---

# Whole-Document Semantic Retrieval with an In-Memory Index

## Context

Keyword search over a few hundred Markdown files is fast and predictable. It fails when the user's words do not match the document's words. Semantic retrieval can close that gap. The cost is an embedding provider, token spend, an index lifecycle, and a new failure mode.

The pre-mortem set a concrete gate: semantic search must beat the keyword baseline on a fixed query set, or it is dropped from v1. This record defines what "semantic search" means so the comparison is honest.

## Decision

Retrieval is **whole-document, in-memory, and gated**.

### Document embeddings

- Embed each complete ADR Markdown file, including its frontmatter, as one input.
- Do not split, truncate, or background-ingest documents. A provider rejection (for example, an input over its context limit) makes semantic search unavailable for that query and triggers the keyword fallback.
- Re-embed a document only when its Markdown SHA-256 changes or its cache for the configured embedding model is absent or invalid.

### Embeddings and search model

- Use OpenRouter's OpenAI-compatible embeddings and chat-completions endpoints with separate configurable model IDs: `ai_embedding_model` and `ai_search_model`. Both roles use the existing OpenRouter keychain credential; the models are selected independently in project Settings.
- The defaults are `openai/text-embedding-3-small` and `openai/gpt-6-luna`.
- The search model orders semantic results. When it decides the query is a question, it also produces a short textual answer based on the full ADR bodies of the supplied candidates. The answer (if any) is shown before the ordered hits.
- Embed the query for each semantic search. Query vectors are not cached.
- `ai_search_prompt` and `ai_search_answer_prompt` are editable in Settings next to the chat system prompt. Each has a reset to the built-in default exposed by `promptDefaults`. They remain config-file keys for CLI-only use. Legacy `ai_search_rerank_*` keys are accepted for compatibility and rewritten on save.
- Model IDs are part of document-cache identity. Selecting another embedding model uses a distinct set of sidecars; old sidecars remain disposable.

### Index and search response

- The index is **in memory only**: an immutable corpus metadata snapshot (UUID, path, title, status, date, labels, roles, notes, supersededBy, content SHA-256/ETag, size and mtime; no ADR bodies) plus a flat list of `float32` vectors keyed by resolved ADR directory and embedding model, with brute-force cosine similarity accumulated in `float64` over the current corpus.
- Cache hits for metadata, filename, path, UUID-prefix resolution, status facets, and top-K ranking are map lookups. There is no per-request directory walk, no sidecar read on a warm search, and no per-hit repository scan. `GetAdr` reads one file. Semantic search reads only the top-K hit bodies. Lint, export, keyword search, and reference rewrites scan bodies only when they are invoked.
- The long-lived API runtime owns the shared vector cache keyed by ADR directory and embedding model. The chat `search_adrs` tool and the CLI single-command loader use the same cache types. A model or content-hash change reloads only the affected entries. Removed documents drop out of the index.
- Apply the selected ADR status filters before passing results to the LLM. Send all eligible ADRs at or above the relevance threshold (40% cosine similarity), but at least the top ten when available, to the configured search model.
- The search model returns the ordered candidates together with a coarse relevance rating (`high`, `medium`, `low`) per record. It may include a short textual `answer` when it decides the query is a question. Invalid output keeps cosine order and omits ratings and answer. The UI never derives a percentage from cosine similarity, because cosine order and model order can differ.
- Semantic results keep the model order. The keyword-mode title/date/status sorting is not applied while semantic mode is active. The answer, when present, is shown before the ordered results. Previous hits stay visible while the next query runs.
- Semantic search runs on a dedicated `/search` page and is triggered explicitly — by Enter or a button, never by debounced typing — and is gated by `ai_enabled` plus a configured key. The search field keeps focus when a semantic search starts. Keyword search remains the always-available, immediate baseline.

### Cache and refresh

- Each sidecar remains the disposable on-disk contract. It is stored in the hidden `.embeddings/` subdirectory of the ADR directory, named with the ADR filename, a slug of the full embedding model ID, and a short hash of that model ID: `.embeddings/<adr>.md.embedding.<model-slug>-<model-hash>.json`.
- Sidecar JSON stores a schema version, exact model ID, SHA-256 of raw Markdown, UTC generation date, and the vector. Writes use the shared atomic-write helper. Corrupt or stale cache entries are recomputed. No partial corpus is presented as a successful semantic result.
- A model-specific in-memory `VectorIndex` caches the active embedding model's vectors as `float32` (`10k×1536×4 B ≈ 61 MB`, `100k×1536×4 B ≈ 614 MB`). It is loaded once per resolved ADR directory and model. A cold load or model switch reads each valid sidecar once and converts `float64` to `float32`. Missing or stale sidecars cause only those ADR bodies to be read and embedded in batches through the existing limiter/workers, then written atomically. A warm search embeds only the query, filters and builds facets from metadata, accumulates cosine similarity in `float64`, and reads only the top-K hit bodies.
- Index loads are serialized. Provider failure preserves existing valid entries and returns the current error/fallback semantics. Watcher notifications and own writes invalidate only affected paths; refresh is lazy on the next search.
- `<adr_dir>/.gitignore` ignores `.embeddings/`. `dfcli init` creates or safely updates it, including for already-initialized projects. The cache writer also ensures the rule exists for older projects.
- Renames and deletes remove only matching sidecars (including sidecars stored beside the ADR). A corpus rescan may remove orphaned sidecars left by external file edits.

> **Amendment 2026-12-25 — retained metadata index and float32 vector cache.** The corpus metadata snapshot is now kept across requests inside the long-lived API runtime and invalidated incrementally. Own writes patch the affected entries. The watcher reports `ChangeSet{Added,Changed,Removed}` and applies only those paths. Config changes reset the runtime. `Reload`/`Invalidate` force a full rebuild. Requests trust the invalidated snapshot. An external edit that keeps both size and modification time is the known caveat until a watcher hint, manual refresh, or background hash verification observes it. The semantic vector cache is keyed by ADR directory and embedding model and stores `float32` vectors. Warm searches perform zero sidecar reads. Sidecars remain disposable on-disk artifacts that a cold start or model change may regenerate. The body-free metadata snapshot also caches each ADR's attachment-reference keys, so in-flight validation and draft link normalization run from metadata without loading corpus bodies (replacing an ADR drops its old refs; only the draft and related in-flight drafts are walked). Snapshot patches are copy-on-write over only the affected maps and entries. Short IDs are computed once with the linear `ShortestUniquePrefixes` helper, stay stable for in-place content/title updates, and are recomputed only when the UUID set changes. Explicit full-body scans remain opt-in for lint-all, export, fixer, and keyword tasks.

### Evaluation result

The gate was measured on 2026-11-09 with the harness in `pkg/rag/eval` (`go run ./pkg/rag/eval -keychain`). It used 20 natural-language queries against this repository's own corpus, the top-3 hit rate, and the defaults `openai/text-embedding-3-small` and `openai/gpt-6-luna`:

| Retriever | Top-3 hit rate | Average latency |
|-----------|----------------|-----------------|
| Keyword baseline (title/status/date substring) | 0% | < 1 ms |
| Semantic (whole-document embeddings + LLM order) | 100% | ~7.3 s |

Provider usage for the run: 398,162 prompt tokens and 11,263 completion tokens, about $0.04 at the listed prices. The gate passes: semantic retrieval beats the keyword baseline by a clear margin. The baseline scores zero because natural-language questions share no literal substring with the records. Closing exactly that gap is why semantic retrieval exists.

The ~7.3 s average latency is mostly caused by reranking, which sends the ten candidate records as compact metadata (id, reference, title, status, date). The answer step sends the full body of every ranked hit, so the answer is based on the complete ADR text, not metadata alone. This is acceptable for an explicit search action but is a known cost. Sending titles plus excerpts to the answer step instead is a possible follow-up that does not change the decision recorded here.

### Keyword baseline

- The title/status/date substring search remains available and unchanged when AI is off or semantic search is unavailable.
- The evaluation set is 20 realistic questions with expected ADR targets, compared on top-3 hit rate, latency, and measured OpenRouter cost.

### Summary-based LLM fallback

- Every semantic search tries the embedding path first. When embeddings are unavailable (no embedder, no embedding model, provider lacks embedding support) or fail (provider/index error), the same request falls back to ranking eligible ADRs from AI summaries. No fallback state is cached, so the next search tries embeddings again.
- Only ADRs matching the active status filter take part. Missing or stale summaries for those eligible ADRs are generated concurrently (bounded workers) before selection. An ADR whose summary still fails keeps a short body excerpt in the summary catalog.
- The search model selects and rates candidate IDs from the summary catalog with the same strict validation as reranking. The catalog is batched when large, and bodies are sent to the grounded answer stage only for the selected hits.
- A successful summary fallback returns normal hits and an optional answer with `fallbackKind: "embeddings"` and a sanitized `fallbackReason`. The SPA keeps the semantic results visible and shows a separate notice (`search.aiEmbeddingFallback`). The CLI prints a fallback notice to stderr and includes the kind in JSON output.
- If the summary fallback also fails, the request stays unavailable (see Failure behavior), and the SPA returns to keyword results.

### Failure behavior

- AI disabled or key missing: the endpoint returns 503, and the SPA keeps the keyword results with the "semantic search unavailable" notice.
- When embeddings are unavailable or fail, the summary fallback runs first. Only when that fallback also fails does the SPA return to keyword results with the notice. It never shows partial semantic results or an empty page because embedding failed.
- If embeddings succeed but search-model ordering or answering fails, or returns invalid output, the cosine order is shown with the `search.aiUnavailable` notice instead of discarding the semantic results. No answer is shown in that fallback.
- Semantic-search error responses use HTTP 503 with RFC 9457 `application/problem+json` bodies. Stable `type` URIs distinguish `urn:decision-forge:problem:search/ai-unavailable`, `urn:decision-forge:problem:search/semantic-unavailable`, and `urn:decision-forge:problem:search/llm-fallback-failed`. `detail` carries the sanitized cause. `Retry-After` is reserved for transient or rate-limited failures.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Whole-document embeddings plus in-memory cosine (chosen) | Simple lifecycle; whole ADRs are intentionally kept modest; no vector database | Less precise than chunk citations; provider context limits can reject unusually long ADRs |
| Section chunks | Precise citations | Chunking and overlap add machinery that current ADR sizes do not justify |
| Sentence-level chunks | Very precise | Loses context; many more vectors; noisy retrieval |
| Persistent vector database | Scales; survives restart | New infrastructure and a second source of truth for a corpus that fits in memory |
| Keyword search only | No provider, no cost, predictable | Fails on vocabulary mismatch; does not deliver the differentiating value |
| Hosted retrieval service | Managed quality | Sends the corpus to a third party; another account and dependency |

## Consequences

### Positive

- Search results point at the complete ADR, which the user can inspect in the UI.
- The sidecars make embedding work proportional to changed documents, not corpus size on each query.
- The keyword baseline makes the gate testable.
- Failure degrades instead of breaking search.

### Negative

- Two retrieval paths to test and explain.
- The whole-document strategy depends on ADRs fitting the selected model's context limit.
- Cache files must be invalidated correctly on source-content or model changes.
- Search-model ordering and question answering over full candidate records take most of the semantic-search latency; a smaller payload would reduce it.

### Neutral

- The metadata and vector indexes live only in memory and are rebuilt on start; there is no index file to repair. The metadata snapshot keeps no bodies, so its footprint stays low-tens-of-MB at 100k ADRs, while the float32 vector cache costs about 61 MB at 10k×1536 and 614 MB at 100k×1536.
- Privacy: complete ADR Markdown is sent to OpenRouter when semantic search is explicitly enabled and used. The Settings UI states this before use.

## Relations

- [AI as a Gated Capability](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) — the release gate.
- [Own Agent Loop with an OpenAI-Compatible Client](own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md) — the `search_adrs` tool.
- [Filesystem as the Only Storage and Configuration Source](filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) — the cache location.
- [Secrets in the OS Keychain](secrets-in-the-os-keychain_208591fc-0ee5-4c2a-9552-707dacfc864f.md) — the embedding credential.
