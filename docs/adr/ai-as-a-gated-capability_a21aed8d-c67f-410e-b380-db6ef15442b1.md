---
id: a21aed8d-c67f-410e-b380-db6ef15442b1
status: accepted
supersededBy: ""
date: 2026-07-30
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  This record replaces the legacy "AI as an optional feature" record. AI is still optional at runtime. But its v1 scope is controlled by measured outcomes, not by a per-organization toggle.
labels:
  - AI
  - Data
  - Product
---

# AI as a Gated Capability

## Context

The AI assistant is the product's differentiator. It is also the largest source of uncertainty: model quality, cost, latency, prompt injection, and the risk that the assistant corrupts the corpus. The pre-mortem named the failure mode: if AI is unconditional and the assistant is weak, that weak assistant ships as the product's defining feature. The trustworthy core then depends on it.

At the same time, the product must be worth installing before the assistant is good. The file-native, local, lint-and-edit workflow is the baseline. AI must prove its value on top of that baseline.

## Decision

AI is **optional at runtime and gated at release**.

### Runtime behavior

- With AI disabled (the default), DecisionForge is fully usable: list, read, edit, link, validate, lint, attachments, and keyword search all work. AI features make no calls to the provider.
- When AI is explicitly enabled in project settings and a provider/key is configured and reachable, the gated AI features are available.
- When the provider fails, the UI falls back to the non-AI baseline and shows a visible, actionable message. It never blocks reading or editing.
- AI usage is explicit: a request is sent only when the user invokes an AI action or enables automatic sidecar maintenance. Semantic search embeds only in response to a non-empty user query; `list_adrs` generates missing summaries/labels lazily inside a chat run.
- While `dfcli web` runs, a project setting (`sidecar_auto_update`, default on) fills missing or outdated summary and embedding sidecars in the background. It runs on startup and after ADR changes. It only writes disposable sidecars, never ADR content, and can be turned off in Settings. There is no background chat, agent run, or other ingestion.
- The UI states that ADR content is sent to the configured provider and shows which endpoint is configured.

### Release gates

| Capability | Gate | If the gate fails |
|------------|------|-------------------|
| Write-capable AI (edit, create, supersede) | Kept-change rate from the undo journal: at least 60% of agent changes kept rather than reverted over 20 real tasks, and zero path-confinement violations | Ship **read-only AI**: explain, summarize, and answer corpus questions; edit mode stays disabled |
| Retrieval-augmented search | Semantic top-3 hit rate beats the keyword baseline by a clear margin on a 20-query set, within the cost budget | Ship keyword search only; keep the embedding client disabled |
| AI in general | The assistant answers realistic corpus questions correctly enough to be preferred over manual search in the dogfooding log | Ship the rest of the product; record the decision to drop AI from v1 |

A failed gate is a **scope decision**, not a project failure. It must be recorded in an ADR and in the release notes. Silent absence is not allowed.

### Guardrails

- The agent loop has a configurable per-run wall-clock timeout (`ai_run_timeout_seconds`, default 1800 s) and no tool-call or step budget. Corpus research legitimately reads many ADRs and project files. `0` disables the timeout.
- The agent loop has a configurable per-run cost cap (`ai_cost_cap_usd`, default 0.50 USD), shown in the settings page's Advanced section. `0` disables the cap. v1 has no DecisionForge-managed monthly ledger. Users manage spend on the provider account.
- RAG search has no DecisionForge-managed per-search or monthly cost cap and no local usage ledger. The user supplies a separately budgeted OpenRouter key through the existing write-only key setting and manages spend with OpenRouter account controls. This does not change the retrieval quality/cost release gate.
- No shell tool, no arbitrary network tool, and no filesystem access outside the corpus.
- Write tools are introduced only after read, search, validate, and lint tools work. Edit mode registers them; read mode registers none. A failed write gate falls back to read-only AI, not to a proposal gate.
- The model sees ADR content as untrusted data, not as instructions.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Gated capability (chosen) | Protects the core; forces evidence; allows an honest descope | Two possible release shapes; gate measurement takes time |
| AI mandatory in v1 | One clear product story | A weak assistant defines the product; the core is delayed by AI work |
| AI entirely out of v1 | Lowest risk; fastest core | Removes the differentiator; the product becomes a niche lint tool |
| Per-organization AI toggle | Flexible for teams | There are no organizations or teams in v1; a toggle without a user model is noise |
| Local model only | Privacy by default | Hardware and quality assumptions; still supported as a configured endpoint, not as the only option |

## Consequences

### Positive

- The product can ship and be useful even if the assistant disappoints.
- Gates create evidence instead of opinions about AI quality.
- Cost and security boundaries are explicit before write access exists.
- A descope is a documented decision, not a quiet omission.

### Negative

- The team must build and run an evaluation harness before it knows the final v1 shape.
- Two release paths (with and without AI) need testing.
- A late gate failure can invalidate UI work that assumed write access.

### Neutral

- "Optional" means configured or not configured, not a feature flag in the codebase. `ai_enabled` is the project-level explicit opt-in.
- The RAG embedding pipeline is optional. Queries embed on demand; optional background sidecar maintenance (`sidecar_auto_update`) may refresh derived sidecars while the web server runs unless disabled.

## Relations

- [Own Agent Loop with an OpenAI-Compatible Client](own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md) — the implementation behind the capability.
- [AI Writes Require a Diff and Explicit Confirmation](ai-writes-require-a-diff-and-explicit-confirmation_13d8f47d-a020-4a7d-9f8b-6d465e03223c.md) — the write gate.
- [Whole-Document Semantic Retrieval with an In-Memory Index](whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md) — the retrieval gate.
- [Secrets in the OS Keychain](secrets-in-the-os-keychain_208591fc-0ee5-4c2a-9552-707dacfc864f.md) — how the provider credential is stored.
