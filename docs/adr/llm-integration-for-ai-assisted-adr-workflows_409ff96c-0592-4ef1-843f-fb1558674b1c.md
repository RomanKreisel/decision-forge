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

Teams often skip ADR authoring because it feels like a burden. An LLM can make it easier: it can run an interactive "interview" to gather context and rationale, then generate a draft ADR. Natural-language search over existing ADRs (via RAG) also helps users find relevant decisions without knowing exact keywords or IDs.

LLMs can do more than create and search. They can review existing ADRs for completeness and consistency. They can generate summaries that can be stored in ADR frontmatter. They can also answer questions about documented decisions through a conversational interface.

## Decision

Connect to LLMs through a **REST API** (OpenAI-compatible endpoint). Two provider roles are needed:

- **LLM Provider** (chat/completion) — for interactive features: creation interview, AI review, AI summary, ADR Chat.
- **Embedding Provider** (vector embeddings) — for RAG-based semantic search across the ADR corpus.

Both roles use the same OpenAI-compatible API format. One provider can serve both roles (e.g. OpenAI), or separate providers can (e.g. OpenRouter for chat, HuggingFace for embeddings).

All AI-assisted features are available through the **Web UI** only. The CLI only creates, lists and lints ADRs, with no LLM interaction. AI is **optional and opt-in per organization**. It is never enabled by default, and no operational mode guarantees it (see [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md)).

Key use cases:

1. **ADR Creation Interview** — The Web UI holds a structured conversation with the user, guided by LLM prompts. It collects context, options, trade-offs and consequences, then renders the result into an ADR template. The interview asks one question at a time. It answers in the user's language but writes ADRs in English. It offers suggestions and leaves the final decisions to the user.
2. **AI Review** — The LLM reviews an existing ADR for completeness, consistency and possible gaps.
3. **AI Summary** — The LLM generates a summary of an ADR, which can be stored in its frontmatter.
4. **RAG-based Search** — The system embeds ADR content and stores it in a vector database. It embeds user queries and matches them against the stored vectors. The LLM then summarizes the results and cites the source ADRs.
5. **ADR Chat** — A conversational interface that answers questions about documented decisions using real ADR content. It uses RAG to retrieve relevant context.

## Alternatives Considered

| Alternative                              | Pros                                             | Cons                                                                                                             |
| ---------------------------------------- | ------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------- |
| LLM via SDK (LangChain Go, LangChain TS) | Higher-level abstractions; ready-made chains     | An extra dependency; the abstraction can hide API behavior; too much for simple completion/instruct calls        |
| Local-only LLM (no cloud API)            | Data never leaves the network; no recurring cost | Needs a GPU or a powerful CPU; model quality varies; harder for users to set up                                  |
| No LLM support                           | Simplest; no cost                                | Loses a key differentiator; users must write ADRs by hand, which lowers adoption                                |

## Consequences

### Positive

- Interactive ADR creation, review and chat make it easier to document and maintain decisions
- AI summaries make ADR frontmatter more useful for browsing and search
- RAG search and ADR Chat make it easy to query the ADR corpus in natural language
- The OpenAI-compatible API lets users swap both LLM and embedding providers (cloud or local)
- The two-provider model allows separate specialization (chat vs. embeddings)

### Negative

- Cloud API calls have an ongoing cost and need a network connection
- Prompt engineering is iterative. It must be maintained for several use cases (creation, review, summary, search, chat).
- The embedding pipeline must stay in sync with ADR changes (update/re-index)

### Neutral

- RAG quality depends on chunking strategy, embedding model, and vector database choice
- LLM-generated content must be reviewed by a human — the tool generates a draft, not a final ADR

## Relations

- [database-abstraction-layer-to-allow-changing-providers](database-abstraction-layer-to-allow-changing-providers_15e3e2e8-223d-485d-ba09-a3128442cc79.md) – Vector database integration required for RAG search and ADR Chat
- [serverless-first-backend-architecture](serverless-first-backend-architecture_d315dae6-64f2-4bc2-8792-3c59de480764.md) – LLM proxy runs alongside the backend
- [ai-as-optional-feature](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) – These AI features are optional and opt-in; this ADR defines the integration pattern used only when an organization has enabled AI.
- [AI Writes Require a Diff and Explicit Confirmation](ai-writes-require-a-diff-and-explicit-confirmation_13d8f47d-a020-4a7d-9f8b-6d465e03223c.md) – This decision is also superseded by this record.
