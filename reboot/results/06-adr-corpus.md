# New ADR Corpus

> **Step:** 6 of `reboot/steps.md` — set up a new ADR corpus from zero
> **Date:** 2026-10-29
> **Depends on:** `02-scope.md`, `05-open-decisions.md`, `thoughts.md` §7
> **Status:** Done — 18 new ADRs written; old-corpus supersession follows in step 7.
> **Feeds into:** steps 7 (cleanup), 8 (review), 9 (workflow), 10–15 (architecture and tests)

## Table of contents

1. [Purpose and interpretation of "from zero"](#1-purpose-and-interpretation-of-from-zero)
2. [What was created](#2-what-was-created)
3. [The new corpus](#3-the-new-corpus)
4. [Decisions deliberately not re-issued](#4-decisions-deliberately-not-re-issued)
5. [Old corpus disposition](#5-old-corpus-disposition)
6. [Consistency checks](#6-consistency-checks)
7. [What this corpus deliberately does not decide](#7-what-this-corpus-deliberately-does-not-decide)
8. [Inputs for steps 7 and 8](#8-inputs-for-steps-7-and-8)
9. [Change log](#9-change-log)

---

## 1. Purpose and interpretation of "from zero"

The reboot replaces the first system's architecture rather than patching it.
The old ADR corpus still describes organizations, sync modes, a backend, a
database, a different authentication model, and an AI integration that no
longer exists. Keeping those records as the active description of the product
would make the corpus lie.

Step 6 therefore writes a **new series of decisions** that describe the
rebooted product. The old records are not copied, paraphrased, or bulk-edited;
they stay untouched until step 7, where obsolete ones are marked superseded and
the remaining ones are migrated to the new structure.

### What "ab 0" means here

The corpus restarts at **zero decisions carried over as active records**. The
new series has 18 records, labeled **N-01 … N-18** in this document for
readability. Those labels are an index, not an identity:

- The durable identifier is the **UUID v4** in `id` and in the filename.
- There is **no numeric prefix** in the filename. The confirmed convention is
  `<kebab-title>_<uuid>.md`; a prefix such as `ADR-0001-` would contradict the
  structure ADR and would have to be added to the parser, the linter, and the
  AI tools.
- Ordering is expressed by `date` and by the relations between records, not by
  a number that has to be coordinated across branches.

If a human-readable sequence is wanted later, it belongs in the SPA list view
or in this index, not in the file identity.

## 2. What was created

- **18 new ADR files** in `docs/adr/`, all in American English, all with the
  new schema: frontmatter without `title`, exactly one H1 in the body, UUID in
  the filename, `adr://` for machine references, relative paths for body links.
- **Date:** 2026-10-29 for all records. **Status:** `accepted` for all records.
  **Participant:** Roman Kreisel (`agree`).
- **Relations:** every new record links to its nearest neighbours with relative
  paths, so the corpus is navigable on disk, on GitHub, and in the SPA.
- **No old file was modified** in this step. Supersession is step 7's job; doing
  it here would mix "write the new decision" with "retire the old one" and make
  both harder to review.
- **No template change** was made. The template is an implementation of the
  structure ADR and is updated with the workflow in step 9.

### Coverage of the step-5 candidates

| Step-5 candidate | New ADR |
|------------------|---------|
| AI integration: own loop + OpenAI-compatible client | N-12 |
| Editor: Markdown source + live preview, no WYSIWYG | N-15 |
| Semantic search: section chunks, in-memory index, cache, gated | N-16 |
| Attachments: storage, ownership, limits, serving | N-09 |
| Secrets: OS keychain with env fallback | N-17 |
| AI transport: SSE with proposal/confirm split | N-14 (transport) and N-13 (confirmation) |

## 3. The new corpus

| # | ADR | File | Core decision | Supersedes (old corpus) |
|---|-----|------|---------------|--------------------------|
| N-01 | [ADR Structure Definition](../../docs/adr/adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) | `adr-structure-definition_d61e771e-…md` | Frontmatter without `title`; one H1; filename = slug + UUID; `adr://` references; attachments | `adr-structure-definition`, `adr-api-representation-format` (format part), `cross-adr-reference-linking` (reference part) |
| N-02 | [Single-Project, Local-First Workspace](../../docs/adr/single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md) | `single-project-local-first-workspace_115e5844-…md` | One project, loopback only, no orgs, no backend, no sync, one writer | `organization-based-isolation-for-adr-workspaces`, `operational-modes-and-sync-architecture`, `serverless-first-backend-architecture`, `backend-sync-api`, `per-org-configuration-schema` |
| N-03 | [Filesystem as the Only Storage and Configuration Source](../../docs/adr/filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) | `filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-…md` | Markdown + `.decisionforge/config.yml`; no DB; atomic writes; one project file | `bbolt-embedded-key-value-store-as-database-provider`, `database-abstraction-layer-for-provider-flexibility`, `filesystem-configuration-layout`, `global-configuration-schema` |
| N-04 | [Go for the CLI and Local Service](../../docs/adr/go-for-the-cli-and-local-service_9db7baa7-cbda-4f53-901d-f869ae7fa0b0.md) | `go-for-the-cli-and-local-service_9db7baa7-…md` | Go, one module, one binary, embedded SPA, no cgo | `go-for-backend-and-cli`, `shared-go-packages-between-cli-and-backend` |
| N-05 | [CLI Offers the Local Service](../../docs/adr/cli-offers-the-local-service_464b92fa-4525-44a9-bc64-c1639e8bbee3.md) | `cli-offers-the-local-service_464b92fa-…md` | `init`, `serve`, `adr list`, `adr lint`; no create/edit | `cli-scope-and-local-server-pattern`, `web-ui-as-an-editing-surface` (CLI part) |
| N-06 | [One OpenAPI Contract with a Generated TypeScript Client](../../docs/adr/one-openapi-contract-with-a-generated-typescript-client_9881906d-7432-40f8-9bc3-ecbd3bac5a2f.md) | `one-openapi-contract-with-a-generated-typescript-client_9881906d-…md` | One unversioned `/api` spec; hey-api client; contract tests; SSE exception | `api-versioning-date-based-per-endpoint`, `api-versioning-code-first-openapi-with-multi-spec-publishing-and-client-generation`, `openapi-client-codegen-with-hey-api`, `adr-api-representation-format` (routes) |
| N-07 | [ETag-Based Optimistic Locking](../../docs/adr/etag-based-optimistic-locking_4b5490ac-9a68-4634-a0d8-0386c53971d8.md) | `etag-based-optimistic-locking_4b5490ac-…md` | SHA-256 over bytes; `If-Match`; 412; whole-resource writes | `optimistic-locking-with-etags`, `adr-api-representation-format` (write part) |
| N-08 | [Canonical adr:// References](../../docs/adr/canonical-adr-references_c291c775-a909-4239-9e95-55e3950d69ba.md) | `canonical-adr-references_c291c775-…md` | `adr://<uuid>/<slug>.md`; relative paths on disk; rename rewrites links | `cross-adr-reference-linking` |
| N-09 | [Attachments Owned by Their ADR](../../docs/adr/attachments-owned-by-their-adr_0913570f-9085-4d86-90e2-68b7566a6008.md) | `attachments-owned-by-their-adr_0913570f-…md` | Owner = ADR UUID; 10 MB; magic bytes; no inline SVG; service fetch → object URL | `adr-structure-definition` (attachment section) |
| N-10 | [Local Access Protection with a Bootstrap Token and Session Cookie](../../docs/adr/local-access-protection-with-a-bootstrap-token-and-session-cookie_312e5f9d-d5b9-47e0-99c6-faff21926268.md) | `local-access-protection-with-a-bootstrap-token-and-session-cookie_312e5f9d-…md` | Bootstrap token → session cookie; lifecycle SSE; Host/Origin checks | `api-authentication-strategy`, `openid-connect-authentication-with-bff-pattern` |
| N-11 | [AI as a Gated Capability](../../docs/adr/ai-as-a-gated-capability_9ebfc48d-1fae-4811-b773-a9f681bc5cfa.md) | `ai-as-a-gated-capability_9ebfc48d-…md` | AI optional at runtime; write and RAG gated by measured outcomes | `ai-as-optional-feature` |
| N-12 | [Own Agent Loop with an OpenAI-Compatible Client](../../docs/adr/own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md) | `own-agent-loop-with-an-openai-compatible-client_e64270c4-…md` | Own loop; OpenRouter default; no OpenCode runtime; tool allowlist | `llm-integration-for-ai-assisted-adr-workflows` |
| N-13 | [AI Writes Require a Diff and Explicit Confirmation](../../docs/adr/ai-writes-require-a-diff-and-explicit-confirmation_13d8f47d-a020-4a7d-9f8b-6d465e03223c.md) | `ai-writes-require-a-diff-and-explicit-confirmation_13d8f47d-…md` | Proposal + diff + ETag-guarded apply; path confinement; no auto-apply | `llm-integration-for-ai-assisted-adr-workflows` (write part) |
| N-14 | [SSE for AI Streaming](../../docs/adr/sse-for-ai-streaming_ce31ca8f-d881-439c-8c27-8a7565469af4.md) | `sse-for-ai-streaming_ce31ca8f-…md` | POST + fetch streaming; event contract; `write.proposed` terminal; JSON fallback | — |
| N-15 | [Markdown Source with Live Preview](../../docs/adr/markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md) | `markdown-source-with-live-preview_def41877-…md` | Source + live preview; no WYSIWYG; textarea baseline; CodeMirror optional | `toast-ui-editor-for-markdown-view-and-edit`, `web-ui-as-an-editing-surface` (editing part) |
| N-16 | [Whole-Document Semantic Retrieval with an In-Memory Index](../../docs/adr/whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md) | `whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-…md` | H2 chunks; cosine in memory; embedding cache; BM25 baseline; gated | — |
| N-17 | [Secrets in the OS Keychain](../../docs/adr/secrets-in-the-os-keychain_208591fc-0ee5-4c2a-9552-707dacfc864f.md) | `secrets-in-the-os-keychain_208591fc-…md` | go-keyring; OS login; `env:` fallback; never plaintext | — |
| N-18 | [Transloco for UI Localization](../../docs/adr/transloco-for-ui-localization_f24a29c0-0ec8-4e50-93c2-5e58ab16ebdc.md) | `transloco-for-ui-localization_f24a29c0-…md` | de/en SPA; runtime switch; English-only CLI and corpus | `transloco-for-web-ui-translations` |

### Shape of the corpus

- **Foundation (N-01 … N-04):** file format, workspace model, storage, runtime.
- **Surfaces (N-05, N-06, N-15, N-18):** CLI, API contract, editing, language.
- **Trust (N-07, N-09, N-10, N-17):** conflict handling, attachments, local
  access, secrets.
- **AI (N-11 … N-14, N-16):** gating, loop, confirmation, transport, retrieval.

The ordering is a reading aid. No ADR depends on a lower number; relations are
explicit links.

## 4. Decisions deliberately not re-issued

Four old records are still true and were not rewritten:

| Old ADR | Why it stays | What step 7 must do |
|---------|--------------|---------------------|
| `document-architecture-decisions-as-adrs` | The practice itself is unchanged. | Migrate `title` frontmatter to an H1; keep status `accepted`. |
| `domain-boundary-for-this-project-are-architectural-decision-records` | The product is still about ADRs; the boundary is unchanged. | Same format migration. |
| `angular-with-signals-for-frontend` | The reboot keeps a browser SPA and Angular is the established stack. The framework was not re-decided in the reboot interview. | Same format migration. Framework choice is re-confirmed at bootstrap (step 16); if it changes, write a new ADR. |
| `angular-material-as-ui-component-library` | The component library was not re-decided. The SPA is smaller, not framework-free. | Same format migration. |

These four are the reason step 6 is not a total rewrite: re-issuing a decision
that nobody questioned would add volume without adding information (the
governance-theater failure mode in the pre-mortem).

`primeng-as-ui-component-library` is already superseded by Angular Material and
stays as history. It must not be reactivated.

## 5. Old corpus disposition

This is the input list for step 7. It is deliberately explicit so that step 7
does not have to rediscover which old record maps to which new one.

| Old ADR | Disposition | Target |
|---------|-------------|--------|
| `adr-structure-definition` | Supersede | N-01 |
| `adr-api-representation-format` | Supersede | N-06, N-07 |
| `cross-adr-reference-linking` | Supersede | N-08 |
| `organization-based-isolation-for-adr-workspaces` | Supersede | N-02 |
| `operational-modes-and-sync-architecture` | Supersede | N-02 |
| `serverless-first-backend-architecture` | Supersede | N-02 |
| `backend-sync-api` | Supersede | N-02 |
| `per-org-configuration-schema` | Supersede | N-02, N-03 |
| `global-configuration-schema` | Supersede | N-03 |
| `filesystem-configuration-layout` | Supersede | N-03 |
| `bbolt-embedded-key-value-store-as-database-provider` | Supersede | N-03 |
| `database-abstraction-layer-for-provider-flexibility` | Supersede | N-03 |
| `go-for-backend-and-cli` | Supersede | N-04 |
| `shared-go-packages-between-cli-and-backend` | Supersede | N-04 |
| `cli-scope-and-local-server-pattern` | Supersede | N-05 |
| `api-versioning-date-based-per-endpoint` | Supersede | N-06 |
| `api-versioning-code-first-openapi-with-multi-spec-publishing-and-client-generation` | Already superseded; keep chain, point terminal record at N-06 | N-06 |
| `openapi-client-codegen-with-hey-api` | Supersede | N-06 |
| `optimistic-locking-with-etags` | Supersede | N-07 |
| `api-authentication-strategy` | Supersede | N-10 |
| `openid-connect-authentication-with-bff-pattern` | Supersede | N-10 |
| `ai-as-optional-feature` | Supersede | N-11 |
| `llm-integration-for-ai-assisted-adr-workflows` | Supersede | N-12, N-13 |
| `toast-ui-editor-for-markdown-view-and-edit` | Supersede | N-15 |
| `web-ui-as-an-editing-surface` | Supersede | N-05, N-15 |
| `transloco-for-web-ui-translations` | Supersede | N-18 |
| `primeng-as-ui-component-library` | Keep as superseded history | Angular Material |
| `angular-material-as-ui-component-library` | Keep; migrate format | — |
| `angular-with-signals-for-frontend` | Keep; migrate format | — |
| `document-architecture-decisions-as-adrs` | Keep; migrate format | — |
| `domain-boundary-for-this-project-are-architectural-decision-records` | Keep; migrate format | — |

`docs/adr/organization-config.yml` is not an ADR. It belongs to the abandoned
organization model and should be removed in step 7 after checking that nothing
reads it.

## 6. Consistency checks

The new files were checked mechanically before this document was written:

| Check | Result |
|-------|--------|
| Unique `id` across all 49 ADR files | pass |
| Filename `<kebab-title>_<uuid>.md` matches the H1 and the `id` | pass for all 18 new files |
| Exactly one H1 per new file | pass |
| No `title` field in new frontmatter | pass |
| Required frontmatter fields present | pass |
| `supersededBy` empty for `accepted` records | pass |
| All relative relations resolve to existing files | pass |
| All new records are in English | pass |
| Step-5 candidates covered | 6 of 6 |

The four retained old files still use the old schema (title in frontmatter, no
H1). That is expected; step 7 migrates them. It is recorded here so the review
pass in step 8 does not treat the mismatch as an unnoticed defect.

The pre-reboot linter (`npm run lint:adr`) still expects the old schema and will
report the new files until step 17 replaces it. It is **not** a gate for this
step; running it now would only confirm that the old tool implements the old
ADR.

## 7. What this corpus deliberately does not decide

These are not gaps in step 6; they belong to later steps and would be premature
here:

| Topic | Owner | Why not now |
|-------|-------|-------------|
| Angular version and build tooling | Step 16 | The framework is retained; the exact version is a bootstrap detail. |
| Component library scope | Step 16/20 | Angular Material is retained, but the v1 component set is a UI decision. |
| OpenAPI generation mechanism | Step 11 | N-06 decides the contract and the client; the generator is an implementation detail. |
| HTTP status/error catalog | Step 11 | Contract detail. |
| Lint rule catalog | Step 12 | N-01 defines the invariants; the catalog is step 12. |
| Default chat model | Step 22 | Chosen against the golden tasks. |
| Embedding provider/model | Step 23 | Chosen against the K-5 query set. |
| Exact SSE JSON schema | Step 11 | N-14 defines the events and terminal behavior. |
| Attachment delete vs. trash | Step 21 | N-09 requires confirmation and deletion; the UX may add a recovery folder. |
| Numeric ADR labels | Not planned | The UUID is the identity; a display index can be derived. |

## 8. Inputs for steps 7 and 8

### Step 7 — cleanup

1. Mark the old records in §5 as `superseded`, with `supersededBy` pointing at
   the new `adr://` reference.
2. Migrate the four retained records to the new schema: remove `title` from
   frontmatter, add the H1, convert `supersededBy` to `adr://`.
3. Update relations in old records so they point at the new records instead of
   at retired ones.
4. Remove `organization-config.yml` if nothing reads it.
5. Do not rewrite history: bodies stay intact, including their original
   context. Only frontmatter and explicit relation links change.

### Step 8 — review

Check at least:

- **Plain Markdown vs. `adr://`:** body links are relative, frontmatter and API
  are canonical. No new body contains `adr://`.
- **Title/H1 vs. slug:** every migrated file matches.
- **`supersededBy`:** every superseded record points at an existing target, and
  every target is `accepted`.
- **Attachment ownership:** every attachment reference has an owner UUID; no
  new ADR introduces a shared-pool assumption.
- **One provider vs. seam:** N-12 keeps the wire format as the seam; no second
  provider abstraction was introduced.
- **Old vs. new contradictions:** the four retained records must not contradict
  N-01 … N-18. In particular, Angular Material must not imply a rich-text
  editor, and the ADR-practice record must not imply `title` frontmatter.

## 9. Change log

| Date | Change |
|------|--------|
| 2026-10-29 | Initial new corpus: 18 ADRs (N-01 … N-18), old-corpus mapping, consistency checks |
