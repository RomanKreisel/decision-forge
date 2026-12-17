# Open Decisions for v1

> **Step:** 5 of `reboot/steps.md` — close the remaining open points
> **Date:** 2026-10-29
> **Depends on:** `02-scope.md`, `thoughts.md` §7
> **Status:** Decided; implementation details flagged where the slice may adjust them.
> **Feeds into:** steps 6 (ADRs), 10 (architecture), 11 (API), 14 (NFR), 15 (tests), 21–23

## Table of contents

1. [Decision summary](#1-decision-summary)
2. [D1 — AI architecture and provider](#2-d1--ai-architecture-and-provider)
3. [D2 — Editor and rendering](#3-d2--editor-and-rendering)
4. [D3 — RAG details](#4-d3--rag-details)
5. [D4 — Attachment limits and handling](#5-d4--attachment-limits-and-handling)
6. [D5 — API key storage](#6-d5--api-key-storage)
7. [D6 — Streaming vs. polling](#7-d6--streaming-vs-polling)
8. [Cross-cutting consequences](#8-cross-cutting-consequences)
9. [What remains open](#9-what-remains-open)
- [Appendix A — Configuration sketch](#appendix-a--configuration-sketch)
- [Appendix B — SSE event contract](#appendix-b--sse-event-contract)
- [Appendix C — Change log](#appendix-c--change-log)

---

## 1. Decision summary

| ID | Topic | Decision | Confidence |
|----|-------|----------|------------|
| **D1** | AI architecture | Own minimal agent loop + OpenAI-compatible HTTP client; default preset OpenRouter; no OpenCode runtime dependency | High |
| **D2** | Editor | Markdown source editing with **live preview**; no WYSIWYG, no rich-text model | High |
| **D3** | RAG | Section-level chunks, in-memory cosine index, on-disk embedding cache, separate optional embedding endpoint, keyword baseline first | Medium (gated by K-5) |
| **D4** | Attachments | 10 MB/file default, images inline, PDF/other as download, no inline SVG, sanitized names, per-ADR uniqueness | High |
| **D5** | API key | OS keychain via `go-keyring`, unlocked by OS login; env-var override; never in config | High |
| **D6** | Streaming | SSE over `POST` + fetch streaming, event schema, proposal/confirm as separate request; JSON fallback | High |

The section order follows the checklist wording.

## 2. D1 — AI architecture and provider

### Decision

DecisionForge implements its **own minimal agent loop** on top of a thin
**OpenAI-compatible HTTP client** (`baseUrl`, `apiKey`, `model`). The default preset is
**OpenRouter**; any compatible endpoint (OpenAI, Groq, Together, local Ollama/LM Studio) can
be configured without code changes.

**OpenCode as the AI layer is rejected for v1.** It remains a documented, optional later
integration (MCP server exposing the same tools), not a dependency of the product.

### Rationale

1. **The product promise is one binary, no accounts, no external runtime.** Requiring a
   separately installed and versioned agent runtime contradicts that. The pre-mortem treats
   install friction as a first-class failure mode (FM-07).
2. **Diff/confirm and confinement are product behavior, not generic agent features.** They
   must be designed, tested, and UX-owned inside DecisionForge. Delegating them means the
   SPA renders someone else's permission model.
3. **Testability.** A thin HTTP boundary can be replaced by a fake server; the tool loop can
   be tested deterministically. An external runtime cannot.
4. **Cost and latency control** (token accounting, cancellation, retries, model choice) stays
   with the product.
5. **The loops are small.** For this domain the agent needs a handful of tools, a bounded
   number of steps, and a confirmation gate — not a general-purpose agent platform.

### Alternatives considered

| Alternative | Why rejected |
|-------------|--------------|
| OpenCode as the AI layer (tools via MCP) | External runtime, weakens single-binary/zero-infra, confirmation and chat UI live outside the product, version coupling |
| Direct SDK per provider (OpenAI SDK, Anthropic SDK) | Provider plurality without need; the wire format is the seam, not an SDK hierarchy |
| Local model only (Ollama) as default | Quality and hardware assumptions; still supported via `baseUrl`, just not the default |
| Hybrid (own loop + MCP for OpenCode) | Attractive later; doubles the surface for v1 and is not needed to validate the product |

### Consequences

- The AI slice (step 22) owns the loop: request assembly, tool dispatch, step budget, retries,
  cancellation, token/cost accounting, and the proposal/confirm handshake.
- The client is a single small package with one job: send a chat-completions request
  (streaming or not) and return structured deltas/tool calls. It is the **only** seam
  justified by testability here.
- Provider-specific quirks (tool-call formats, streaming chunk shapes) live at this boundary.
  The domain sees normalized events only.
- Model choice is configuration, not architecture. A default model is chosen in step 22
  against the golden tasks; no model name is baked into the domain.
- **Privacy:** ADR content is sent to the configured provider. This is explicit in the docs
  and in the UI; a local endpoint is the escape hatch.

### Guardrails

- Step budget per request (e.g. max 12 tool calls) and a wall-clock timeout.
- No network tool for the model; no shell; no arbitrary path.
- Write tools only after read/validate/lint/search tools work, and only behind the
  confirmation gate (pre-mortem FM-01/FM-05).
- Token/cost accounting per run, surfaced in the UI, with a configurable cap.

## 3. D2 — Editor and rendering

### Decision

v1 has **Markdown source editing with live preview**. There is **no WYSIWYG mode and no
rich-text document model**.

- **Read view:** rendered Markdown (same renderer as the preview).
- **Edit view:** source pane + live preview. Default desktop layout is side-by-side; narrow
  screens get a preview toggle.
- **Live preview:** debounced (~200 ms), same renderer, same `adr://` and attachment
  resolution as the read view.
- **Source pane:** a plain `<textarea>` is sufficient. **CodeMirror 6 is allowed** (syntax
  highlighting, bracket matching, better undo) only if integration stays under roughly one
  day and adds no WYSIWYG layer. If it does not, the textarea is the decision, not a
  downgrade.
- **Renderer:** `markdown-it` (or equivalent) with custom rules for `adr://` links and
  attachments; DOMPurify with an explicit allowlist that permits `blob:` only for URLs
  produced by the attachment resolver.
- **Attachments in the preview:** resolved through the service to object URLs, exactly as in
  the read view. No direct API URLs in Markdown, ever.
- **Canonicalization on save:** the stored document is plain Markdown with relative
  attachment paths and `adr://` references; no editor-specific artifacts.

### Rationale

The user explicitly does not need rich Markdown or WYSIWYG. The value is in **seeing the
rendered result while writing** and in the `adr://` resolution — not in a rich-text model.
A source + preview design is smaller, predictable, and consistent with "ADRs are plain
Markdown".

The earlier feasibility work (`thoughts.md` §7.13) showed WYSIWYG is where URL rewriting,
sanitizers, and paste handling get expensive. Removing WYSIWYG removes that entire class of
risk (FM-10).

### Alternatives considered

| Alternative | Why rejected |
|-------------|--------------|
| Milkdown / ProseMirror WYSIWYG | Rich model, URL rewrite inside the editor, higher risk; explicitly not needed |
| TipTap | Rich-text first, Markdown via extensions; wrong shape |
| Toast UI Editor | Archived (2026-09-02); do not adopt |
| Plain textarea only, render on save | Loses the live-rendering requirement; worse for attachment work |

### Consequences

- The editing slice (step 21) is primarily about paste/drop upload, URL resolution, and
  sanitizer correctness — not about editor features.
- The G3 gate becomes cheap to satisfy. If CodeMirror 6 integration misbehaves, remove it;
  the product is unaffected.
- Keyboard-heavy users get a predictable source editor; no hidden document model.
- Live preview can be stale for ~200 ms after typing — acceptable; no scroll-sync
  requirement in v1.

## 4. D3 — RAG details

RAG remains **gated** (G2/K-5): it ships only if it beats the keyword baseline. The details
below describe what is built for the evaluation, not a promise that it ships.

### Decision

**Chunking.**

- Split each ADR at `##` (H2) boundaries; fall back to paragraph boundaries for sections
  above the target size.
- Target 600–800 tokens per chunk, ~10–15 % overlap, hard cap 1,200 tokens.
- Each chunk carries: ADR UUID, heading path, line range, content hash.
- Prepend a context header to the embedded text (`title — section`) so short sections remain
  meaningful.

**Embeddings.**

- Same OpenAI-compatible protocol, but a **separate optional endpoint config**
  (`ai.embeddings.baseUrl`, `model`, `apiKeyRef`). The chat provider is not assumed to serve
  embeddings; if no embedding endpoint is configured, RAG is disabled and search stays
  keyword-only.
- Batch requests, bounded concurrency, retries with backoff.
- Model change invalidates the cache (model name is part of the cache key).

**Index.**

- In-memory only: a flat list of vectors + metadata, brute-force cosine similarity. At
  10–200 ADRs this is microseconds, not a database problem.
- Top-k retrieval (k ≈ 8 chunks), deduplicated to at most 4 ADRs, with heading and line
  range for citation.
- **Hybrid retrieval for the AI tool:** keyword hits + semantic hits merged; the model sees
  both, with source labels.

**Cache and refresh.**

- Content-hash-keyed embedding cache at `.decisionforge/cache/embeddings/<model>.json`
  (gitignored, atomic writes, schema-versioned). This is a cache, not a vector database; the
  index is still rebuilt in memory.
- Startup: load cache, index immediately, embed only missing/changed chunks in the
  background.
- On write: debounce ~500 ms, re-chunk the changed ADR, embed only changed chunks, swap the
  ADR's entries atomically.
- External changes: filesystem watcher (or rescan on focus) feeds the same path.
- Index status (fresh/stale/indexing, counts, last error) is visible in the UI.

**Keyword baseline.**

- A small in-memory BM25 (or TF-IDF) index over the same chunks. This is the baseline for
  K-5 and the fallback when embeddings are unavailable.
- The evaluation set: 20 realistic questions with expected ADR/section targets, run against
  both, comparing top-3 hit rate (and noting latency/cost).

**Failure behavior.**

- No embedding config, provider down, or quota exceeded → search silently degrades to
  keyword with a visible "semantic unavailable" note; never an empty page.

### Rationale

- Section chunks fit ADRs (each section usually answers one question) and keep citations
  precise. Whole-document vectors blur long records; sentence-level chunks lose context.
- A separate embedding endpoint avoids pretending that every chat provider also serves
  embeddings. It is configuration, not provider plurality.
- The cache solves the real startup problem (re-embedding the whole corpus on every launch)
  without introducing a vector store.
- Gating keeps RAG from delaying the trustworthy core (FM-02/FM-10).

### Consequences

- Embedding cost is proportional to changed content, not corpus size per launch.
- The cache must be invalidated on model or chunker changes (versioned schema).
- Privacy: chunk text goes to the embedding endpoint. Documented; local endpoint supported.
- If K-5 fails, the embedding client and cache code are removed or kept dark; keyword search
  and the evaluation harness stay.

## 5. D4 — Attachment limits and handling

### Decision

| Aspect | Decision |
|--------|----------|
| Max file size | **10 MB** per file by default (`attachments.maxFileBytes`), rejected with a clear error above the limit |
| Total quota | None enforced in v1; lint reports corpus-level size and orphan count as information |
| Inline-rendered types | `png`, `jpeg`, `gif`, `webp` — verified by magic bytes, not just extension |
| PDF | Stored and downloadable; not embedded inline in v1 |
| SVG | **Never rendered inline** (script/XSS surface); stored and downloadable as a file |
| Other types | Stored, listed, downloadable; no inline rendering |
| Filenames | Lowercase, `[a-z0-9._-]`, no path separators, no leading dot, max 100 chars; extension preserved |
| Collisions | Per-ADR uniqueness enforced; automatic suffix `-2`, `-3`, …; never silent overwrite |
| Serving headers | `X-Content-Type-Options: nosniff`; `Content-Type` from sniffing; `Content-Disposition: attachment` for non-inline types; no `Set-Cookie` |
| Ownership | Attachment UUID = referencing ADR UUID; deleting an ADR requires confirmation and removes its attachments (or moves them to a recovery folder — see open point) |
| Upload response | Stored filename, size, content hash, canonical `adr://attachment/...` reference |
| Orphans | Lint reports `attachmentAdrNotFound`, `attachmentTargetNotFound`, `attachmentUnreferenced` |

### Rationale

- 10 MB covers screenshots and diagrams while keeping multipart uploads and object URLs
  predictable.
- Magic-byte checks close the "HTML disguised as .png" hole; `nosniff` prevents MIME
  confusion in the browser.
- No inline SVG removes a whole XSS class for a format ADRs rarely need to embed.
- Deterministic naming and collision suffixes make references stable and avoid overwriting
  an attachment another ADR may reference.
- Per-file limits only: total quotas create surprising failures for little benefit at this
  scale.

### Consequences

- The upload endpoint validates size before reading the whole body where possible
  (`MaxBytesReader`), and again after sniffing.
- The SPA must handle "file too large" and "unsupported inline type" as first-class states,
  not generic errors.
- Deleting an ADR is a destructive operation with confirmation; the attachment cleanup path
  is covered by lint and tests (pre-mortem FM-04).
- Attachment bytes are never trusted as HTML; downloads keep the original name.

## 6. D5 — API key storage

### Decision

The AI API key is stored in the **OS credential store**:

- **Windows:** Credential Manager
- **macOS:** Keychain
- **Linux:** Secret Service over D-Bus (GNOME Keyring, KWallet with Secret Service provider,
  KeePassXC, …), unlocked by the user's **OS login**.

Implementation uses **`github.com/zalando/go-keyring`** (small, three-OS abstraction, no
custom crypto). The config file contains only a **reference**, never the secret.

**Resolution.**

1. `ai.apiKeyRef` selects the source: `env:NAME` reads a variable (e.g.
   `env:DECISIONFORGE_AI_API_KEY`, for CI/headless), `keychain:NAME` reads the OS store.
2. If the configured keychain entry does not exist, the SPA offers setup or an explicit
   env-var fallback — never a silent write somewhere else.
3. If nothing resolves, AI features are disabled and the UI offers setup.

**Setup flow.** The SPA settings page collects the key and sends it once to the local
service, which writes it to the keychain and stores the reference in config. The key is
never returned by any endpoint, never logged, and never placed in a URL.

**When no keychain is available** (headless Linux, containers, WSL without a keyring):

- the service returns a clear, actionable error;
- the UI offers a **session-only key** (held in memory, gone on restart) or points to the
  env-var override;
- no silent fallback to plaintext.

### Rationale

- The user already trusts the OS login; unlocking the credential store is the same trust
  boundary, with no separate DecisionForge password.
- A plaintext key in `config.yml` would end up in Git, backups, and screenshots — a poor fit
  for a tool whose promise is trustworthiness.
- `go-keyring` avoids rolling crypto and keeps the dependency small.

### Consequences / caveats

- **Linux is conditional:** a running Secret Service is required. Minimal desktops, servers,
  and containers need the env fallback. This is documented in the install guide.
- Keychain prompts (macOS) may appear on first access after a reboot; acceptable.
- Rotation = overwrite the entry; no key history.
- Tests never touch the real keychain: the key store is a small interface with an in-memory
  fake (a justified seam: testability and two implementations).
- The key is redacted in logs and error messages; a leaked key in a screenshot is a support
  case, not a design flaw to solve in v1.

## 7. D6 — Streaming vs. polling

### Decision

**SSE (Server-Sent Events) over `POST` + fetch streaming**, with a non-streaming JSON
fallback.

- `POST /api/ai/chat` with `Accept: text/event-stream` returns `text/event-stream`.
- The SPA reads the body with `fetch` + `ReadableStream` (no `EventSource`, because the
  request carries a JSON body and auth headers).
- Event types: `run.started`, `message.delta`, `tool.started`, `tool.finished`,
  `write.proposed`, `run.finished`, `run.error`, `ping` (see Appendix B).
- Cancellation = `AbortController` on the client; the server cancels the run context.
- **Write confirmation is a separate request, not a paused stream.** When the agent wants to
  write, it emits `write.proposed` with a diff and the stream ends. The client reviews and
  calls `POST /api/ai/proposals/{id}/apply` (with the ADR's ETag). This keeps the run
  stateless and the confirmation explicit.
- `stream: false` returns a single JSON response with the same event sequence flattened, for
  tests, scripts, and clients without streaming support.
- Heartbeat comment every 15 s; no response buffering.
- Chat history is **not persisted** in v1: the SPA sends the relevant conversation with each
  request; the server does not store sessions.

### Rationale

Polling would make tool-heavy runs feel broken (multiple seconds of dead time, repeated
requests). WebSockets add a connection lifecycle, auth, and reconnect logic for a one-way
stream. SSE over POST is the smallest thing that gives token-by-token output and structured
tool events.

Ending the stream at `write.proposed` avoids long-lived paused connections and makes the
confirmation an ordinary, ETag-protected write — consistent with the rest of the API and
with the pre-mortem's trust requirements.

### Consequences

- The OpenAPI contract must describe SSE explicitly; the generated client may need a small
  hand-written streaming helper (verify in step 11). This is an accepted exception to
  "everything through the generated client".
- The proposal registry is in-memory with a TTL (~10 min) and is lost on restart; the diff is
  re-generatable, so this is safe.
- Tool events expose internal tool names and arguments; they are rendered as activity, not as
  raw JSON, and are subject to the same redaction rules as logs.
- Non-streaming mode is the contract-test path: deterministic event sequences can be asserted.

## 8. Cross-cutting consequences

### 8.1 Configuration

The config stays small (Appendix A). New keys are justified by the decisions above; nothing
is added "for later".

### 8.2 ADR candidates for step 6

The new corpus should capture at least:

1. AI integration: own loop + OpenAI-compatible client (supersedes the old LLM ADR).
2. Editor: Markdown source + live preview, no WYSIWYG.
3. Semantic search: section chunks, in-memory index, embedding cache, gated.
4. Attachments: storage, ownership, limits, serving.
5. Secrets: OS keychain with env fallback.
6. AI transport: SSE with proposal/confirm split.

### 8.3 Test implications (step 15)

- Fake OpenAI-compatible server for deterministic loop tests (tool calls, malformed chunks,
  timeouts, cancellation).
- Golden files for Markdown ↔ `adr://` round-trips, independent of the editor choice.
- Renderer tests: sanitizer allows only resolver-produced `blob:` URLs; no inline SVG.
- Attachment tests: size limit, magic-byte mismatch, collision suffix, orphan lint.
- Streaming contract tests: ordered events, terminal event, error path, non-streaming
  equivalence.
- RAG evaluation harness: 20 queries, keyword vs. semantic, recorded results.

### 8.4 Security implications

- Keychain access is a trust boundary; the API must never expose the key, even to the SPA.
- ADR content is untrusted input to the model; tool confinement is enforced in code.
- Attachment serving is a separate trust boundary; headers and sniffing are mandatory.
- The local service token model (step 14) is unchanged; SSE endpoints require the same auth.

## 9. What remains open

These are **not** reopened decisions; they are details for the owning step:

| Item | Owner | Note |
|------|-------|------|
| Default chat model | Step 22 | Chosen against golden tasks; no hardcoded default before that |
| Embedding endpoint/provider | Step 23 | Must exist for RAG; may be local or hosted |
| Chat history persistence | Post-v1 | v1 keeps history in the SPA session only |
| Attachment recovery on ADR delete | Step 21 | Confirmation + delete vs. move-to-trash; decide with UX |
| Scroll sync in the editor | Step 21 | Not required; only if cheap |
| OpenAPI representation of SSE | Step 11 | May require a hand-written client helper |
| AI cost cap value | Step 22 / step 14 | Default in NFR baseline |

Scope confirmations from step 2 (backlinks, Windows support, testers, cost ceiling) remain
open and are tracked in `02-scope.md` §12; they do not block this step.

## Appendix A — Configuration sketch

```yaml
# .decisionforge/config.yml — no secrets
project:
  adrDir: docs/adr

ai:
  baseUrl: https://openrouter.ai/api/v1
  model: ""                 # chosen in step 22
  apiKeyRef: keychain:default
  maxSteps: 12
  costCapUsd: 0.50          # per run, configurable
  embeddings:               # optional; RAG disabled if absent
    baseUrl: ""
    model: ""
    apiKeyRef: env:DECISIONFORGE_EMBEDDING_KEY

attachments:
  maxFileBytes: 10485760    # 10 MB; SVG is never rendered inline

server:
  port: 4300
```

## Appendix B — SSE event contract

```
event: run.started
data: {"runId":"...","model":"..."}

event: message.delta
data: {"text":"..."}

event: tool.started
data: {"tool":"search_adrs","args":{"query":"..."}}

event: tool.finished
data: {"tool":"search_adrs","ok":true,"summary":"3 ADRs"}

event: write.proposed
data: {"proposalId":"...","adrId":"...","etag":"...","diff":"..."}

event: run.finished
data: {"runId":"...","usage":{"inputTokens":0,"outputTokens":0,"costUsd":0.0}}

event: run.error
data: {"code":"provider_error","message":"..."}
```

Rules: events are ordered; `run.finished` or `run.error` is terminal; `ping` may appear at
any time and carries no data. `write.proposed` is terminal for the stream; applying is a
separate request.

## Appendix C — Change log

| Date | Change |
|------|--------|
| 2026-10-29 | Initial decisions: D1 own loop, D2 source + live preview, D3 RAG details, D4 attachments, D5 keychain, D6 SSE |
