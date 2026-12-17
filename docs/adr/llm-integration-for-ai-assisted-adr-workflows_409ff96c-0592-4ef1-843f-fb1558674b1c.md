---
id: 409ff96c-0592-4ef1-843f-fb1558674b1c
status: superseded
supersededBy: own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md
date: 2026-05-16
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - AI
  - Process
  - Technology
---

# LLM Integration for AI-Assisted ADR Workflows

## Context

ADR authoring is often skipped because it feels burdensome. LLM assistance can lower the barrier by conducting an interactive "interview" to gather context and rationale, then generating a draft ADR. Additionally, natural-language search over existing ADRs (via RAG) helps users find relevant decisions without knowing exact keywords or IDs.

Beyond creation and search, LLMs can assist in reviewing existing ADRs for completeness and consistency, generating summaries that can be stored in ADR frontmatter, and answering questions about documented decisions through a conversational interface.

## Decision

Integrate LLMs via **REST API** (OpenAI-compatible endpoint). Two provider roles are required:

- **LLM Provider** (chat/completion) — for interactive features: creation interview, AI review, AI summary, ADR Chat.
- **Embedding Provider** (vector embeddings) — for RAG-based semantic search across the ADR corpus.

The same OpenAI-compatible API format is used for both roles, allowing a single provider to serve both (e.g. OpenAI) or separate providers (e.g. OpenRouter for chat, HuggingFace for embeddings).

All AI-assisted features are available through the **Web UI** only — the CLI is scoped to create, list, and lint ADRs without LLM interaction. AI is **optional and opt-in per organization**; it is never enabled by default, and no operational mode guarantees it (see [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md)).

Key use cases:

1. **ADR Creation Interview** — The Web UI conducts a structured conversation with the user, guided by LLM prompts, to collect context, options, trade-offs, and consequences, then renders the result into an ADR template. The interview asks one question at a time, answers in the user's language but writes ADRs in English, and offers suggestions while leaving final decisions to the user.
2. **AI Review** — An existing ADR is sent to the LLM for review, checking for completeness, consistency, and potential gaps.
3. **AI Summary** — The LLM generates a summary of an ADR, which can be stored in its frontmatter.
4. **RAG-based Search** — ADR content is embedded and stored in a vector database. User queries are embedded and matched against stored vectors; the LLM summarizes the results with citations to source ADRs.
5. **ADR Chat** — A conversational interface that answers questions about documented decisions based on actual ADR content, using RAG to retrieve relevant context.

## Alternatives Considered

| Alternative                              | Pros                                             | Cons                                                                                                             |
| ---------------------------------------- | ------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------- |
| LLM via SDK (LangChain Go, LangChain TS) | Higher-level abstractions; pre-built chains      | Additional dependency; abstraction layer can obscure API behavior; overkill for simple completion/instruct calls |
| Local-only LLM (no cloud API)            | Data never leaves the network; no recurring cost | Requires GPU or powerful CPU; model quality varies; harder to set up for users                                   |
| No LLM support                           | Simplest; no cost                                | Misses key differentiator; users must author ADRs manually, reducing adoption                                    |

## Consequences

### Positive

- Interactive ADR creation, review, and chat lower the barrier to documenting and maintaining decisions
- AI summaries make ADR frontmatter more useful for browsing and search
- RAG search and ADR Chat make the ADR corpus easily queryable in natural language
- OpenAI-compatible API makes both LLM and embedding providers exchangeable (cloud or local)
- Two-provider model allows separate specialization (chat vs. embeddings)

### Negative

- Cloud API calls have recurring cost and require network connectivity
- Prompt engineering is iterative and must be maintained across multiple use cases (creation, review, summary, search, chat)
- Embedding pipeline must be kept in sync with ADR changes (update/re-index)

### Neutral

- RAG quality depends on chunking strategy, embedding model, and vector database choice
- LLM-generated content must be reviewed by a human — the tool generates a draft, not a final ADR

## Relations

- [database-abstraction-layer-for-provider-flexibility](database-abstraction-layer-for-provider-flexibility_15e3e2e8-223d-485d-ba09-a3128442cc79.md) – Vector database integration required for RAG search and ADR Chat
- [serverless-first-backend-architecture](serverless-first-backend-architecture_d315dae6-64f2-4bc2-8792-3c59de480764.md) – LLM proxy runs alongside the backend
- [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) – These AI features are optional and opt-in; this ADR defines the integration pattern used only when an organization has enabled AI.
- [AI Writes Require a Diff and Explicit Confirmation](ai-writes-require-a-diff-and-explicit-confirmation_13d8f47d-a020-4a7d-9f8b-6d465e03223c.md) – This decision is also superseded by this record.
