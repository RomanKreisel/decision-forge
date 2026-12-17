# Go Package Map

This map lists the first-party Go packages in the DecisionForge module and what
each one owns. Use it to decide where a change belongs before adding code or
imports. It excludes tests, third-party code under `node_modules`, and generated
OpenAPI/client output.

The general dependency direction is `apps/*` → `pkg/*`. Shared packages never
import the CLI or launcher, and `apps/cli/internal/ops` is internal to the CLI.

## Dependency overview

The diagram is the complete first-party import graph. `A --> B` means package
`A` imports package `B`; external modules are omitted. Build tooling is
standalone and therefore has no edges.

```mermaid
flowchart TB
  subgraph apps["Applications"]
    CLI["apps/cli"]
    CMD["apps/cli/cmd"]
    OPS["apps/cli/internal/ops"]
    WEBUI["apps/cli/web-ui"]
    LAUNCHER["apps/launcher"]
  end

  subgraph access["API and access"]
    APIPKG["pkg/api"]
    SECRETS["pkg/secrets"]
    PROTOCOL["pkg/webprotocol"]
  end

  subgraph domain["ADR and workspace"]
    ADR["pkg/adr"]
    BODYLINKS["pkg/adr/bodylinks"]
    EXPORT["pkg/export"]
    TEMPLATE["pkg/adrtemplate"]
    CONFIG["pkg/config"]
    ETAG["pkg/etag"]
    FSUTIL["pkg/fsutil"]
    VERSION["pkg/version"]
  end

  subgraph ai["AI, chat, and retrieval"]
    PROVIDER["pkg/ai/provider"]
    WIRE["pkg/ai/openrouter"]
    ADAPTER["pkg/ai/provider/openrouter"]
    FAKE["pkg/ai/provider/fake"]
    AGENT["pkg/ai/agent"]
    CHAT["pkg/ai/chat"]
    TOOLS["pkg/ai/tools"]
    PROPOSAL["pkg/proposal"]
    REVERT["pkg/proposal/revert"]
    RAG["pkg/rag"]
    RAGEVAL["pkg/rag/eval"]
    WEBSEARCH["pkg/websearch"]
  end

  subgraph build["Build tooling (standalone)"]
    SWAGGER["tools/acquire-swagger-ui"]
    ICO["tools/make-ico"]
  end

  CLI --> CMD
  CMD --> OPS
  CMD --> ADR
  CMD --> CONFIG
  CMD --> VERSION
  OPS --> WEBUI
  OPS --> APIPKG
  OPS --> ADR
  OPS --> BODYLINKS
  OPS --> TEMPLATE
  OPS --> CONFIG
  OPS --> AGENT
  OPS --> CHAT
  OPS --> WIRE
  OPS --> PROVIDER
  OPS --> FAKE
  OPS --> ADAPTER
  OPS --> TOOLS
  OPS --> PROPOSAL
  OPS --> REVERT
  OPS --> RAG
  OPS --> SECRETS
  OPS --> PROTOCOL
  OPS --> WEBSEARCH
  LAUNCHER --> PROTOCOL

  APIPKG --> ADR

  ADR --> BODYLINKS
  ADR --> ETAG
  ADR --> FSUTIL
  TEMPLATE --> CONFIG
  TEMPLATE --> ETAG
  TEMPLATE --> FSUTIL
  CONFIG --> FSUTIL

  AGENT --> PROVIDER
  CHAT --> ADR
  CHAT --> AGENT
  CHAT --> PROVIDER
  CHAT --> CONFIG
  CHAT --> FSUTIL
  CHAT --> PROPOSAL
  CHAT --> REVERT
  TOOLS --> ADR
  TOOLS --> AGENT
  TOOLS --> PROVIDER
  TOOLS --> CONFIG
  TOOLS --> PROPOSAL
  TOOLS --> WEBSEARCH
  PROPOSAL --> ADR
  PROPOSAL --> TEMPLATE
  REVERT --> ADR
  REVERT --> TEMPLATE
  REVERT --> FSUTIL
  REVERT --> PROPOSAL
  RAG --> ADR
  RAG --> CONFIG
  RAG --> FSUTIL
  RAGEVAL --> ADR
  RAGEVAL --> WIRE
  RAGEVAL --> CONFIG
  RAGEVAL --> RAG
  RAGEVAL --> SECRETS
  ADAPTER --> PROVIDER
  ADAPTER --> WIRE
  FAKE --> PROVIDER
```

## Applications

| Package | Import path | Responsibility |
|---------|-------------|----------------|
| `apps/cli` | `github.com/romankreisel/decision-forge/apps/cli` | `dfcli` process entry point. Delegates to the cobra command tree and maps a command error to the process exit code. |
| `apps/cli/cmd` | `github.com/romankreisel/decision-forge/apps/cli/cmd` | Cobra command tree and flag parsing for `init`, `web`, and `adr create/edit/list/lint`. Translates flags into `ops` options; holds no domain logic. |
| `apps/cli/internal/ops` | `github.com/romankreisel/decision-forge/apps/cli/internal/ops` | CLI operations over the shared packages (`init`, list, lint, create, edit, web), plus the local API handler composition. Owns the `Env` I/O seam and the human/JSONL web output split. |
| `apps/cli/web-ui` | `github.com/romankreisel/decision-forge/apps/cli/web-ui` | Embeds the built Angular SPA and serves it with explicit cache headers, including the runtime `/assets/settings.json` document. |
| `apps/launcher` | `github.com/romankreisel/decision-forge/apps/launcher` | Windows tray launcher. Owns project selection, one hidden `dfcli.exe web` child per project, the JSONL session protocol scanner, the browser-open/shutdown commands, and the Win32/Job Object plumbing. Non-Windows builds provide an empty `main`. |

## Core ADR and workspace packages

| Package | Import path | Responsibility |
|---------|-------------|----------------|
| `pkg/adr` | `github.com/romankreisel/decision-forge/pkg/adr` | ADR parsing, validation, linting, corpus indexing, reference rewriting, and the filesystem repository (`FSAdrRepository`). |
| `pkg/adr/bodylinks` | `github.com/romankreisel/decision-forge/pkg/adr/bodylinks` | Leaf package that transforms link destinations between the on-disk relative form and the canonical `adr://` form. It never resolves files itself. |
| `pkg/export` | `github.com/romankreisel/decision-forge/pkg/export` | Shared static ADR site generator: selection closure/locks, sanitized Markdown, semantic HTML/CSS, search, machine-readable companions, manifest, and directory/ZIP sinks. Used by the CLI and the local API. |
| `pkg/adrtemplate` | `github.com/romankreisel/decision-forge/pkg/adrtemplate` | Embeds and renders the default ADR Markdown template; owns the template store, ETag handling, and template resolution. |
| `pkg/config` | `github.com/romankreisel/decision-forge/pkg/config` | Project configuration loading/saving, defaults, and the `.decision-forge/` directory layout. |
| `pkg/etag` | `github.com/romankreisel/decision-forge/pkg/etag` | Bare content-hash computation used for optimistic locking. |
| `pkg/fsutil` | `github.com/romankreisel/decision-forge/pkg/fsutil` | Shared filesystem helpers, notably atomic file writes. |
| `pkg/version` | `github.com/romankreisel/decision-forge/pkg/version` | Reads the generated version value from the repository-root `version.json`. |

## AI and chat packages

| Package | Import path | Responsibility |
|---------|-------------|----------------|
| `pkg/ai/provider` | `github.com/romankreisel/decision-forge/pkg/ai/provider` | Normalized chat-completion streaming seam (`Provider`, messages, request/response events, pricing) consumed by the agent loop. |
| `pkg/ai/prompts` | `github.com/romankreisel/decision-forge/pkg/ai/prompts` | Single source of truth for built-in and fixed server-owned AI prompt text (chat fallback, compaction, runtime rules, ADR summary). |
| `pkg/ai/openrouter` | `github.com/romankreisel/decision-forge/pkg/ai/openrouter` | Thin OpenRouter HTTP client with normalized wire types for chat streaming, model listing/cost lookup, and evaluation. |
| `pkg/ai/provider/openrouter` | `github.com/romankreisel/decision-forge/pkg/ai/provider/openrouter` | Adapter from the OpenRouter wire client to the normalized `provider.Provider` seam. |
| `pkg/ai/provider/fake` | `github.com/romankreisel/decision-forge/pkg/ai/provider/fake` | Deterministic, offline provider and embedder for tests and demo mode. |
| `pkg/ai/agent` | `github.com/romankreisel/decision-forge/pkg/ai/agent` | Minimal agent loop: assembles messages/tool definitions, streams model output, executes tool calls through a registry, and enforces run limits. It knows nothing about HTTP, SSE, or persistence. |
| `pkg/ai/chat` | `github.com/romankreisel/decision-forge/pkg/ai/chat` | Chat service behind `/api/ai/chat`: runs the agent loop, persists the transcript as JSONL, compacts old segments, enforces the single-run guard, and orchestrates the proposal store/apply/revert flow. Events surface through a channel; HTTP framing lives in `pkg/api`. |
| `pkg/ai/tools` | `github.com/romankreisel/decision-forge/pkg/ai/tools` | Tool registry for the chat agent: read-only research tools and proposal-only write tools, with content caps and the `decision-forge.` namespace. |
| `pkg/adrsummary` | `github.com/romankreisel/decision-forge/pkg/adrsummary` | Lazily generated short ADR summaries and labels for the `list_adrs` tool, cached as disposable model-specific sidecars in the hidden `.summaries/` corpus directory. |
| `pkg/proposal` | `github.com/romankreisel/decision-forge/pkg/proposal` | Proposal/apply split for AI writes: builds complete documents with a unified diff, holds them in a TTL store, and applies them through the repository write paths so ETag/link/embedding rules still run. |
| `pkg/proposal/revert` | `github.com/romankreisel/decision-forge/pkg/proposal/revert` | Disk-based write-ahead revert journal for applied proposals, with bounded pruning and current-ETag-guarded inverse writes. |
| `pkg/rag` | `github.com/romankreisel/decision-forge/pkg/rag` | Local whole-document embedding retrieval over an ADR directory, with disposable per-document cache sidecars and cosine-similarity ordering. |
| `pkg/rag/eval` | `github.com/romankreisel/decision-forge/pkg/rag/eval` | Command that measures the semantic-search release gate (keyword baseline vs. semantic pipeline, hit rate, latency, token usage). |
| `pkg/websearch` | `github.com/romankreisel/decision-forge/pkg/websearch` | Web-research service behind the chat's `web_search`/`web_fetch`: Wikipedia and Tavily search providers plus a size-capped, SSRF-guarded page fetcher. |

## API and access packages

| Package | Import path | Responsibility |
|---------|-------------|----------------|
| `pkg/api` | `github.com/romankreisel/decision-forge/pkg/api` | HTTP API served by `dfcli web`: health, ADR/template/config/AI endpoints, bootstrap/session auth, lifecycle SSE, security middleware, OpenAPI generation, and Swagger UI. |
| `pkg/secrets` | `github.com/romankreisel/decision-forge/pkg/secrets` | Credential storage behind a `Store` interface: OS keychain by default and an in-memory store for tests. Never writes secrets to project config or disk. |
| `pkg/webprotocol` | `github.com/romankreisel/decision-forge/pkg/webprotocol` | Versioned JSONL stdio protocol shared by `dfcli web --stdio=jsonl` and the Windows launcher: event/command types, compact writer, parser, and protocol version. |

## Build tooling

| Package | Import path | Responsibility |
|---------|-------------|----------------|
| `tools/acquire-swagger-ui` | `github.com/romankreisel/decision-forge/tools/acquire-swagger-ui` | Copies the Swagger UI distribution assets into the repository for embedding and serving. |
| `tools/make-ico` | `github.com/romankreisel/decision-forge/tools/make-ico` | Generates the committed multi-size Windows icon (and optional per-size PNGs) from the SPA logo. |
