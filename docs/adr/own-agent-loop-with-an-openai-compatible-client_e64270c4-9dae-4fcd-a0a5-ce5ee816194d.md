---
id: e64270c4-9dae-4fcd-a0a5-ce5ee816194d
status: accepted
supersededBy: ""
date: 2026-10-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Supersedes the legacy LLM integration record. OpenCode as an external agent runtime is rejected for v1 and remains a possible later MCP integration.
labels:
  - Technology
  - AI
  - Data
---

# Own Agent Loop with an OpenAI-Compatible Client

## Context

The assistant must do more than write text. It must read the corpus, resolve links, validate, lint, search, and propose edits against real files. Two architectures were available:

1. **Own the loop.** DecisionForge sends chat-completion requests, receives tool calls, runs them against its domain, and returns the results. The model is a remote (or local) HTTP endpoint.
2. **Delegate to an agent runtime.** DecisionForge exposes tools through MCP, and a separately installed agent (for example OpenCode) runs the loop.

Delegation would give a mature agent runtime. But it would make the product depend on an external installation, version, permission model, and session format. The product promise is one binary with no external runtime. Confirmation and confinement are product behavior, not generic agent features.

## Decision

DecisionForge implements its **own minimal agent loop** on top of a thin **OpenAI-compatible chat-completions client**.

### Client

- Configuration: provider preset, plan where the provider has one, and the effective model.
- Providers are **named presets**, not arbitrary configuration. The shipped presets are **OpenRouter** (`https://openrouter.ai/api/v1`) and **OpenCode** (pay-as-you-go or Go). Both use the OpenAI-compatible wire format, but their catalogs, pricing metadata, model IDs, and headers differ. Adding another endpoint therefore needs code and catalog work; it is not a config-only change. A generic `ai_base_url` provider is intentionally out of scope.
- The client sends chat-completion requests with tool definitions and returns normalized deltas and tool calls. Provider-specific chunk shapes and tool-call formats are handled at this boundary.
- The client is a small package with one job. It is the only boundary split out for testing here: a fake HTTP server can drive every loop behavior.
- No provider registry, no SDK hierarchy, and no model abstraction beyond the wire format.

### Loop

- The loop assembles the system prompt, the conversation, the tool list, and the corpus context, then iterates: model response → tool calls → tool results → model response.
- There is deliberately **no tool-call budget**. Real corpus research may read many ADRs and project files in one run. These limits bound a run: the configurable wall-clock timeout (`ai_run_timeout_seconds`, default 1800 s), the configurable per-run cost cap (`ai_cost_cap_usd`, default 0.50 USD), a cancellation context, and provider errors. `0` disables either limit. Going over a limit ends the run with a clear error, not a partial write.
- Retries apply to transport failures and rate limits with bounded backoff and jitter. A non-retryable provider error ends the run.
- Token usage and estimated cost are collected per run and shown in the UI.
- The loop has no shell tool and cannot start processes. Filesystem access is limited to the corpus and the project configuration. The web-research tools (`web_search`, `web_fetch`) are the one deliberate exception, and they are read-only. `web_fetch` enforces an SSRF guard, a size cap, and returns extracted text, never raw responses. The SSRF guard rejects private IPs on each hop and pins the validated IP for the connection, so a rebinding DNS answer cannot swap it.
- The model never receives the API key, the access token, or environment variables.

### Prompt assembly and context budget

- Prompt ownership is split by purpose. The server depends on some behavior, so it is fixed and always appended, never stored in the editable chat prompt. This covers untrusted tool content, the immediate-write and validation rules, ADR references, read and edit modes, the new-ADR interview contract, and the tool contracts. Persona, style, and workflow preferences stay in the editable chat prompt. Settings shows the built-in and fixed prompts read-only in a dialog. Old stored defaults are migrated. Customized text is kept, and only exact legacy server-owned lines are removed.
- The prompt is sized to fit the model's context window. Tool definitions count toward the budget, and the code uses a conservative fallback when the window is unknown. Fixed sections have caps. Tool results are the only part that can shrink. They are trimmed in this order: older states of the same ADR, older non-focus reads, older focus reads, then other large results.
- The loop limits its working context by removing large tool results older than the five most recent once the prompt crosses the soft limit. Removed results become a short marker; errors and write confirmations stay. The chat transcript keeps the tool chips, and a follow-up message starts a fresh working context.
- The pinned corpus index includes cached summaries, dates, and roles, and sits before the open-ADR reference note. Run notes carry the recent read/change state into the next run as a small focus block.
- A time-budget reminder is injected at 70% and 85% of the run deadline.

### Tools

| Tool | Purpose | Write |
|------|---------|-------|
| `list_adrs` | List ADRs with reference, title, status, date, and (when available) cached AI labels and summary | no |
| `read_adr` | Read one ADR by `adr://` reference | no |
| `read_adr_samples` | Read the three newest plus up to three random ADRs as a bounded style sample | no |
| `search_adrs` | Semantic retrieval with citations (`pkg/rag`) | no |
| `read_template` | Read one ADR template | no |
| `read_config` | Read the project configuration | no |
| `read_project_file` | Read a confined project file | no |
| `lint_adr` | Lint one ADR | no |
| `lint_all_adrs` | Run the lint catalog | no |
| `web_search` | Search the configured web-search provider | no |
| `web_fetch` | Fetch a public URL as text (SSRF-guarded) | no |
| `current_datetime` | Current UTC time | no |
| `generate_uuid` | A fresh UUIDv4 for content that needs one (ADR ids are server-assigned) | no |
| `calculate` | Hand-written expression parser: arithmetic, modulo, powers, grouping, constants, and math functions | no |
| `ask_user` | Pause the run and ask a structured question with options and optional free text | no |
| `change_adrs` | Write a logical ADR change set immediately; the app records undo | edit mode only |
| `change_template` | Write a configured template immediately; the app records undo | edit mode only |
| `open_page` | Ask the app to open a fixed surface | nav |
| `open_adr` | Ask the app to open one ADR | nav |
| `open_changes` | Ask the app to open the changes page | nav |
| `open_search_results` | Ask the app to open search results | nav |

Every tool is namespaced `decision-forge.` (for example `decision-forge.list_adrs`), so provider-side tool selection can never collide with a host tool. Validation and linting are exposed as read-only tools (`lint_adr`, `lint_all_adrs`). Document invariants also gate the apply step, so a proposal that violates them cannot be applied. Attachments are not addressable in v1 (`propose_attachment` and `list_attachments` are deferred with the attachments feature).

- `list_adrs` lazily adds AI-generated labels and a short summary per ADR, cached in the hidden, model-specific `.summaries/` sidecars. When AI is disabled or the provider fails, it returns the plain reference/title/status/date listing.
- `search_adrs` requires explicit statuses; the assistant never assumes a status set.
- `update_adr` may change status, clears `supersededBy` for non-superseded records, and requires a valid, non-cyclic successor when the status is superseded.
- A summary-only update is rejected before planning, and a write that changes nothing explains that the complete body must be sent. Repeated identical write failures inject a system reminder so the model changes its arguments instead of retrying the same call.
- The open ADR contributes only its reference; a body update or supersede requires a fresh read of the target.

Write-capable tools are added only after the read tools work. A run carries `mode: read|edit`; write tools are registered only for `edit`. A write does not end the run, so the model can read what it changed and continue. There is no file-count or per-run write cap. A change set that targets the open dirty ADR asks the user to save. Save returns a retryable re-read error. Decline returns a structured error naming the reason. Other ADRs proceed. All tools take and return canonical `adr://` references, never raw paths.

### Model choice

No model name is hard-coded in the domain. The model is a configuration value (`ai_chat_model`), and changing it must not need a code change. The chat slice ships the default **`openai/gpt-6-luna`** chosen in the chat plan. The golden task set (corpus Q&A plus one edit and one supersede proposal) is the yardstick to re-check that default — against `gpt-6-luna-pro` at equal token price — and to tune the system and compaction prompts. The manual golden run is not part of CI, and its results are recorded in the chat plan's review section.

Summaries use their own `ai_summary_model` value (default `openai/gpt-6-luna`), not the chat model. Changing the chat model therefore does not regenerate them. The model stays part of the sidecar filename and JSON; changing `ai_summary_model` regenerates summaries lazily.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Own loop plus OpenAI-compatible client (chosen) | One binary; full control of tools, confirmation, cost, and confinement; testable | Must implement streaming, tool calls, retries, and accounting |
| OpenCode as the agent runtime via MCP | Mature runtime; many providers | External installation and version; confirmation UI and chat live outside the product; couples releases |
| Direct SDK per provider | Convenient per provider | Provider plurality without a need; each SDK brings its own types and update cadence |
| Local model only | Privacy; no API cost | Hardware and quality assumptions; still supported as a configured endpoint |
| Hybrid (own loop plus optional MCP server) | Both worlds | Doubles the v1 surface; not needed to validate the product |

## Consequences

### Positive

- The product stays a single binary with no external runtime.
- The product owns tool confinement, confirmation, and cost control, and they are testable.
- A fake HTTP endpoint makes loop behavior deterministic in tests.
- Users can switch a supported provider preset in Settings without a code change; adding a new provider does need a code change.

### Negative

- The team owns the loop: streaming assembly, tool-call parsing, retries, cancellation, and accounting.
- Provider quirks need real maintenance work.
- The product team now owns prompt and tool design; it is not delegated.
- The context budget is a heuristic. It must be tuned again when prompts or models change.

### Neutral

- The wire format is the boundary. A second protocol would need a new decision.
- OpenCode integration remains possible later as an optional MCP server that exposes the same tools; it is not a v1 dependency.

## Relations

- [AI as a Gated Capability](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) — the release gate around this loop.
- [AI Writes Require a Diff and Explicit Confirmation](ai-writes-require-a-diff-and-explicit-confirmation_13d8f47d-a020-4a7d-9f8b-6d465e03223c.md) — the write boundary.
- [SSE for AI Streaming](sse-for-ai-streaming_ce31ca8f-d881-439c-8c27-8a7565469af4.md) — how loop events reach the SPA.
- [Structured User Questions for AI Interviews](structured-user-questions-for-ai-interviews_9793e88a-3658-4f8e-89e5-e824f4556e94.md) — the `ask_user` tool and the new-ADR interview workflow.
- [OpenCode as a Second AI Provider](opencode-as-a-second-ai-provider_4550a629-9c25-4e8f-b10a-a248861c210f.md) — the second named preset and the correction of the generic-endpoint claim above.
- [Secrets in the OS Keychain](secrets-in-the-os-keychain_208591fc-0ee5-4c2a-9552-707dacfc864f.md) — the credential reference.
- [Canonical adr:// References](canonical-adr-references_c291c775-a909-4239-9e95-55e3950d69ba.md) — the tool argument format.
