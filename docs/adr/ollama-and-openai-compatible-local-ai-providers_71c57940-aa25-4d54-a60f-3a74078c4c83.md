---
id: 71c57940-aa25-4d54-a60f-3a74078c4c83
status: accepted
supersededBy: ""
date: 2027-01-01
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Ollama is the third named AI provider. It is keyless and local, but unlike fake it has a live model catalog and validates model choices.
labels:
  - Technology
  - Data
  - AI
---

# Ollama and OpenAI-Compatible Local AI Providers

## Context

DecisionForge sends ADR content to a named AI provider for chat, summaries, semantic-search rerank/answer, embeddings, and sidecar generation. Some users want to run AI locally without an account, API key, or usage cost. They need both chat and embeddings; a chat-only free provider would still leave semantic search without a model. Small models on a laptop CPU are sufficient for summaries, rerank prompts, and simple chat, and they do not need frontier quality.

Ollama runs models locally, exposes OpenAI-compatible `/v1/chat/completions` and `/v1/embeddings`, and has a native `/api/tags` catalog that reports each model's capabilities (`completion`, `tools`, `embedding`, `thinking`) and context length. It needs no API key. Some tiny chat models (for example `qwen3:0.6b`) spend their budget on reasoning unless `reasoning_effort` is `none`.

The provider seam already exists from the OpenCode ADR, but two assumptions do not fit a local provider:

- `keyless` was used for the scripted `fake` provider, which has no external catalog, so keyless providers skipped catalog loading and model validation. Ollama is keyless and has a real catalog.
- Settings and connection tests required a stored API key before enabling model controls or testing a connection.

## Decision

Ollama becomes a **third named AI provider** (`ollama`), and a fourth
`openai-compatible` provider covers other user-configured OpenAI-compatible
servers. Both accept a connection address and an optional API key in Settings.

### Provider, endpoint, and models

- Supported providers are `openrouter`, `opencode`, `ollama`, `openai-compatible`, and the config-only `fake`. Settings offers the first four.
- The Ollama default base URL is `http://localhost:11434`; the editable
  `ai_base_url` project setting overrides it, and an empty value falls back to
  `OLLAMA_HOST` or the local default. Chat uses the native `<base>/api/chat`
  endpoint so every request can set `options.num_ctx` (`16384` by default; an
  `OLLAMA_CONTEXT_LENGTH` value overrides it) and `think: false`; Ollama's
  default 4096-token context truncates DecisionForge's system prompt, tool
  schemas, and corpus index, cutting off the user message. Embeddings use
  `<base>/v1/embeddings`; catalog and credential checks use `<base>/api/tags`.
  The reported context length is capped by the effective `num_ctx` so the agent
  loop's context budget matches what Ollama will actually accept.
- The `openai-compatible` provider requires `ai_base_url` (an http(s) OpenAI API
  root including any path prefix, for example `http://localhost:1234/v1`). Its
  catalog is `GET /models`; role filtering is heuristic because compatible
  servers do not report capabilities (chat hides embedding-looking IDs when
  other models exist; embedding prefers them when present). Requests never send
  Ollama-only options such as `reasoning_effort`.
- Both providers accept an optional API key stored in the keychain under their
  provider account. Requests omit the Authorization header when no key is set;
  configured keys are sent as Bearer tokens.
- Per-provider default models are `llama3.2:1b` for chat, summary, and search, and `nomic-embed-text` for embeddings. They are metadata only: the catalog validates the chosen model and a missing model fails visibly in Settings, like every other provider.
- Ollama lists the default tag as `nomic-embed-text:latest`; the catalog strips a trailing `:latest` so the picker and stored IDs stay stable. Ollama accepts the bare name.
- Ollama chat requests use the native `/api/chat` wire shape with `think: false`
  so tiny thinking models answer directly and never send `x-opencode-session`;
  the `openai-compatible` provider keeps the shared `pkg/ai/openaicompat` wire
  client and does not send Ollama-only options. The connection test uses the
  same minimal probe as the hosted providers.
- Ollama models are priced at zero in USD. The local `Pricer` reports known zero prices rather than unknown, so the cost cap does not block local runs. It is not an allowance meter.

### Catalog and role filtering

- The catalog reads `/api/tags`, filters chat to models with the `completion` capability and embeddings to models with `embedding`, and reports the model's context length, parameter size, and quantization.
- The catalog is cached for ten minutes like the hosted catalogs and supports the Settings search filter.
- A descriptor flag `hasCatalog` now separates "needs no key" from "has no catalog". OpenRouter, OpenCode, and Ollama set it; the scripted `fake` provider does not. Catalog loading, model validation, and the Settings missing-model warnings use this flag instead of `keyless`.

### Credentials, settings, and tests

- Ollama and OpenAI-compatible providers need no key by default but can store one for an authenticating proxy or gateway. Settings shows the API-key section for them with a notice that the key is optional, and the Base URL field when the provider has an editable connection.
- Model and prompt controls, connection tests, and sidecar recalculation are enabled for a keyless saved provider without a stored key. The credentials test reads `/api/tags` (Ollama) or `/models` (compatible); the completion test sends the tiny chat probe. Neither spends tokens or money.
- Staged catalog reads pass the typed `baseUrl` and a stored/optional key so Settings can browse a compatible server before saving.
- `dfcli ai status` stays read-only and reports the effective models as usual. `ready` accepts keyless providers; no key is required.

### Fail-closed behavior

- AI stays opt-in. With no provider selected, no provider is called.
- A stopped Ollama server or missing model is reported as a connection-test failure or a missing catalog model; the features do not silently fall back to another provider.
- No automatic model download is attempted. The user pulls models with `ollama pull`.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Named `ollama` provider plus editable connection and generic `openai-compatible` provider (chosen) | One binary; local default with editable server address; optional key; also covers LM Studio, vLLM, llama.cpp, and gateways | Another adapter and heuristic role filtering for servers without capability metadata |
| Fixed local Ollama provider | Zero config; catalog with roles and context | Cannot reach a remote Ollama or authenticated proxy; no generic endpoint support |
| Generic endpoint only, no Ollama preset | One provider | Loses Ollama's capability-aware `/api/tags` catalog and reasoning/latest-tag handling |
| Ollama provider that embeds or starts the server | No separate service to start | Process lifecycle, permissions, and model downloads inside the app; breaks the local-service boundary |
| Cloud free tiers only (Gemini, GitHub Models, Groq) | No local install | Accounts, keys, quotas, and data leaving the machine; often chat-only without embeddings |
| GitHub Copilot API | Reuses a GitHub account | Unofficial endpoint, no embeddings, small chat quota, terms risk |

## Consequences

### Positive

- Users can configure chat, summaries, semantic search, and embeddings with no account, key, or token cost.
- Small models run on CPU; embeddings are fast and tiny, and short chat/rerank prompts are practical.
- Keyless providers with live catalogs now validate model choices like hosted providers, while the fake provider keeps its arbitrary IDs for tests.

### Negative

- Ollama catalog normalization, role filtering, and `reasoning_effort` handling are permanent maintenance surface.
- Local chat quality depends on the pulled model and available RAM; small models can produce weaker summaries and tool calls.
- Remote servers are user-configured and trusted with ADR content; generic compatible endpoints have no pricing metadata, so the cost cap treats them as zero cost.

### Neutral

- Provider selection remains a project setting; `ai-settings.yml` stores `ai_provider: ollama` and optional model overrides.
- No pricing is reported for local inference, so usage reports show zero cost.
- Model capability filtering treats any `completion` model as chat-compatible; tool support is reported by Ollama but not enforced by the picker.

## Relations

- [OpenCode as a Second AI Provider](opencode-as-a-second-ai-provider_4550a629-9c25-4e8f-b10a-a248861c210f.md) — the named-provider seam and shared wire client this provider plugs into.
- [Own Agent Loop with an OpenAI-Compatible Client](own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md) — the loop consumes the normalized provider contract.
- [Local AI Settings in a Separate File](local-ai-settings-in-a-separate-file_46ed74ca-3ea0-43b1-b299-9d7f98392258.md) — stores the provider and models locally and validates them against the catalog.
- [Secrets in the OS Keychain](secrets-in-the-os-keychain_208591fc-0ee5-4c2a-9552-707dacfc864f.md) — local Ollama needs no keychain account.
- [AI as a Gated Capability](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) — opt-in, fail-closed AI.
- [Whole-Document Semantic Retrieval with an In-Memory Index](whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md) — local embeddings for semantic search.
