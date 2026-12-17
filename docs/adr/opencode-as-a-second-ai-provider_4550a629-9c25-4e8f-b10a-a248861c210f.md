---
id: 4550a629-9c25-4e8f-b10a-a248861c210f
status: accepted
supersededBy: ""
date: 2026-11-30
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Adds OpenCode as the second named AI provider. Corrects the generic-endpoint claim in the own-agent-loop ADR: provider changes are named presets, not arbitrary configuration. Amended 2026-12-02: keys may be stored for a staged provider before Save; the OpenCode session header covers non-chat completions with content-scoped IDs; connection-test, preview, and semantic-search failures expose sanitized reasons.
labels:
  - Technology
  - AI
  - Data
---

# OpenCode as a Second AI Provider

## Context

DecisionForge talks to an OpenAI-compatible chat-completions endpoint so that its own agent loop, tool registry, write guard, cost cap, and timeout govern every AI feature. The only shipped provider was OpenRouter. Users who already pay for OpenCode (formerly SST/OpenCode) want to use that subscription instead of maintaining a second account and key.

OpenCode exposes an OpenAI-compatible inference API. Its model IDs are bare (`gpt-6-luna`, not `openai/gpt-6-luna`), its base URL depends on the plan (pay-as-you-go or Go), and its Go plan requires a stable per-session header for routing and prompt caching. Its model catalog, pricing metadata, and free-tier policy differ from OpenRouter: free chat models are served only inside the OpenCode client and return HTTP 403 to every other client. Using a live catalog and failing closed is therefore mandatory.

The accepted own-agent-loop ADR claimed that "any OpenAI-compatible endpoint works without code changes." That claim was never true: the provider list was `openrouter,fake`, the catalog parser was OpenRouter-shaped, and the key account fell back to `openrouter`. A named preset keeps the one-binary, own-loop contract while acknowledging that catalogs, headers, pricing, and error labels are provider-specific maintenance surface.

## Decision

OpenCode becomes a **second named AI provider** alongside OpenRouter. The project has **no default provider**; the user chooses one when AI is enabled.

### Provider and plan

- Supported providers are `openrouter`, `opencode`, and the config-only `fake`. The production Settings dropdown offers `openrouter` and `opencode`.
- OpenCode has two plans selected by `ai_opencode_plan`: `go` (the default) and `payg`.
  - Go: `https://opencode.ai/inference/go/openai/v1` for chat/embeddings and `https://opencode.ai/inference/go/v1/models` for the catalog.
  - Pay-as-you-go: `https://opencode.ai/inference/openai/v1` and `https://opencode.ai/inference/v1/models`.
- Model IDs are stored bare for OpenCode and vendor-prefixed for OpenRouter. Per-provider defaults are resolved server-side and exposed as read-only metadata so the SPA never duplicates model IDs.
- Switching the provider rewrites only model fields that are empty or still equal to the previous provider's default; custom values are preserved and validated.

### Credentials

- The keychain service remains `decisionforge`; the account is the provider. OpenCode therefore uses account `opencode`; pay-as-you-go and Go share that key.
- An empty `ai_provider` is meaningful: AI is unavailable and, with no explicit provider, no provider key is read. The former implicit OpenRouter fallback is removed.
- Switching providers does not delete the other provider's key. Key endpoints accept an explicit provider so Settings can store a key for a staged provider before the provider change is saved; without an explicit provider they use the configured provider and reject writes when none is chosen.

### Wire client and adapters

- A shared `pkg/ai/openaicompat` client owns the OpenAI-compatible wire behavior: chat messages, tool schemas, SSE parsing, tool-call assembly, usage, embeddings, retries, and errors. OpenRouter and OpenCode are thin adapters over it for catalogs, pricing, headers, and labels.
- Chat and embedding requests use the same normalized contract; only the endpoint, key, catalog, and headers change.
- Every OpenCode chat-completion request sends a stable `x-opencode-session` header and a client-identifying `User-Agent`; embedding requests omit the session header.
  - Chat and compaction use the persisted conversation ID (`ses_<uuid>` in the chat state).
  - A single-ADR preview uses the ADR-scoped ID `ses_<adr-uuid-without-dashes>`.
  - A summary batch uses a hash of the sorted ADR IDs in that batch.
  - Semantic-search rerank and answer for one search use a hash of the sorted candidate ADR IDs.
- Every request sends `User-Agent: decision-forge/<version>`.

### Catalog, defaults, and free models

- The catalog endpoint is provider-aware. OpenRouter uses `/models`; OpenCode uses the plan's `/v1/models`. The catalog is fetched without the user's key so restricted keys can still browse.
- OpenCode catalog prices are USD per 1M tokens and are converted to per-token values for the existing pricer. The per-run cost cap remains an estimated safety limit, not the Go allowance.
- OpenCode chat models with zero input and output price, or IDs ending in `-free`, are returned as `available: false` with reason `free_tier_only`. They are shown disabled, never selected, and never used as defaults. The same flag can represent a provider that serves a model only to another client.

### Feature parity

- Chat, compaction, summaries, previews, semantic-search rerank/answer, embeddings, and the static-site summary generation all use the selected provider and its effective models. When an effective model is empty, the feature reports an unavailable state rather than guessing a model.
- Feature failures are visible: an ADR-preview failure renders its server reason in the preview card, and semantic search shows the sanitized fallback reason (configuration, network, or model output) beside the keyword results instead of only a generic notice.
- AI remains opt-in and fails closed when the provider, plan, key, or model is missing.

### Connection tests and status

- Two explicit connection tests use saved values only: "Check credentials" performs an authenticated catalog call (no token spend) and "Test chat completion" sends a tiny non-streaming completion with the effective chat model. A 2xx completion with at least one choice is success even when the model spends the small token budget on reasoning and returns no text. Failures classify auth, entitlement/catalog-scope, model, network, and provider errors, and a details dialog shows the sanitized HTTP status and provider reason without exposing the key.
- `dfcli ai status` is read-only: it prints provider, plan, key presence, and effective models, never performs a network call, and never prints the key. It exits 0 when AI is unconfigured so scripts can inspect the state.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Named OpenCode provider (chosen) | One binary; fixed endpoints; plan-aware catalog and headers; testable | Another adapter and catalog shape to maintain |
| Generic `ai_base_url` provider | Arbitrary OpenAI-compatible endpoints without code | Second configuration surface; no plan-aware catalog or pricing; hides provider-specific incompatibilities |
| Local OpenCode server (`opencode serve`) | Reuses OpenCode's runtime and models | External installation, version, permission model, and session format; breaks the one-binary promise |
| OpenRouter only | No new surface | Ignores users who already pay for OpenCode; the own-loop ADR's generic claim stays false |
| Support free-tier OpenCode models via an OpenCode client disguise | Free inference | Deliberate 403 policy; fragile and against the provider's terms |

## Consequences

### Positive

- Users can reuse an existing OpenCode subscription without a second account.
- The provider seam is now real: a second adapter proves the normalized contract and the shared wire client.
- The plan-aware catalog and connection tests surface entitlement and model problems before a chat run.
- No provider is used until the user chooses one, which matches the privacy stance of the AI-gated ADR.

### Negative

- OpenCode-specific catalog, plan, session-header, and free-model rules are permanent maintenance surface.
- Configs that relied on the former implicit OpenRouter default become AI-unavailable and need one manual repair in Settings; there is no silent migration.
- Two connection tests and a status command add UI and CLI surface to document and test.

### Neutral

- Provider selection is a project setting, not a global preference.
- The cost cap uses estimated list prices for both providers and is not a Go allowance meter.
- OpenCode's usage/allowance API is deliberately unused because restricted keys may lack access.

## Relations

- [Own Agent Loop with an OpenAI-Compatible Client](own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md) — the loop this provider plugs into; its generic-endpoint claim is corrected by this record.
- [Secrets in the OS Keychain](secrets-in-the-os-keychain_208591fc-0ee5-4c2a-9552-707dacfc864f.md) — the `opencode` account and the no-plaintext rule.
- [AI as a Gated Capability](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) — opt-in, fail-closed AI.
- [Whole-Document Semantic Retrieval with an In-Memory Index](whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md) — provider-specific embedding models.
- [SSE for AI Streaming](sse-for-ai-streaming_ce31ca8f-d881-439c-8c27-8a7565469af4.md) — the normalized event contract that does not change.
- [Local AI Settings in a Separate File](local-ai-settings-in-a-separate-file_46ed74ca-3ea0-43b1-b299-9d7f98392258.md) — stores the provider, plan, models, prompts, and limits locally and validates them against the catalog.
