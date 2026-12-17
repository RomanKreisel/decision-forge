# Realignment: Reworking the Existing Project onto the Reboot Architecture

> **Date:** 2026-10-30
> **Status:** Accepted (2026-10-30) — `steps.md`/`thoughts.md` updated with this document;
> ADR amendments are tasks of slice 1 (§7).
> **Inputs:** `reboot/thoughts.md`, `reboot/steps.md`, `reboot/results/01–06`, codebase
> inventory of `pkg/` + `apps/` (2026-10-30), inventory of the AI PoC at
> `C:\source\adr-markdown-poc` (2026-10-30), decision session 2026-10-30.
> **Language:** English per the reboot convention (`thoughts.md`/`steps.md` may stay German).
>
> This document **supersedes parts of the reboot plan**: the "build fresh, carry over only
> ideas" approach (`thoughts.md` §7.1/§7.3, step 16) is replaced by **reworking the existing
> codebase**. The reboot's target architecture (ADRs N-01…N-18, `02-scope.md`, D1–D6) stays
> the goal; the path to it changes.

## Table of contents

1. [The direction change](#1-the-direction-change)
2. [What the existing code already delivers](#2-what-the-existing-code-already-delivers)
3. [Delta analysis: reboot target vs. current state](#3-delta-analysis-reboot-target-vs-current-state)
4. [Alignment notes per area](#4-alignment-notes-per-area)
5. [Decision log of this session](#5-decision-log-of-this-session)
6. [Deferred decisions and their deadlines](#6-deferred-decisions-and-their-deadlines)
7. [ADR and document amendments](#7-adr-and-document-amendments)
8. [Revised roadmap](#8-revised-roadmap)
9. [Implementation plan series](#9-implementation-plan-series)
10. [Housekeeping](#10-housekeeping)
11. [Open points](#11-open-points)
12. [Change log](#12-change-log)

---

## 1. The direction change

Three decisions redefine the reboot's execution. The target architecture is unchanged.

| ID | Decision | Consequence |
|----|----------|-------------|
| **RD-1** | **Rework the existing project** instead of building a fresh codebase. | Supersedes `thoughts.md` §7.1/§7.3 ("code not carried over") and step 16 ("fresh bootstrap"). The existing Go + Angular code becomes the base; reboot decisions define its target state. |
| **RD-2** | **Drop multi-org now, keep the doors open.** | Confirms N-02 for the architecture, and now also means *removing* the org plumbing that exists in code (config model, `/orgs/{uuid}` API paths, SPA org UI, `pkg/organization`). |
| **RD-3** | **AI/LLM is the development focus.** The PoC (`C:\source\adr-markdown-poc`) is the validated reference: own agent loop, OpenAI-compatible streaming client, tools that edit markdown, SSE, three-way merge of concurrent edits. | The AI slice is the first major feature after the foundation work. Its remaining design details (write model, network tools) are deliberately deferred — see §6. |

Why this is safe with respect to the pre-mortem: the reboot's core criticism was *breadth
without value* (multi-org, sync, DB, auth, provider plumbing). RD-1 does not bring any of
that back — it reuses the parts that already work (parsing, ETag, lint, CLI, SPA shell)
instead of rebuilding them. FM-02 ("rebuilds the platform, not the value") gets *weaker*,
not stronger: the walking skeleton exists today.

## 2. What the existing code already delivers

The reboot milestones were written against a from-scratch build. Measured against the
existing code, the picture changes:

| Reboot milestone / criterion | Existing coverage |
|------------------------------|-------------------|
| M0 walking skeleton, K-1 (`init` → serve → create ADR in SPA → file on disk) | **Already satisfied** by `dfcli init`, `dfcli web` (127.0.0.1:4300, embedded SPA), SPA create form, filesystem repository with atomic writes. |
| M1 read-only SPA (list, detail, link resolution) | Largely exists (list with filter/sort/search, detail form, status chips). Link resolution is filename-based, not `adr://`; attachments missing. |
| M2 editing (live validation, ETag/412 UX, rename + reference rewrite) | Largely exists (debounced validation, `If-Match`, conflict dialog, unsaved-changes guard, rename rewrites inline body links). |
| C6 lint, C7 CLI | Exists (`adr lint` corpus + file rules, table/verbose output, exit codes; 109 tests in `pkg/adr`). |
| C8 API contract with ETag | Exists, but date-versioned (`/api/20260730/...`), dual-spec (legacy/latest), org-scoped — needs consolidation to N-06. |
| N-07 ETag optimistic locking | Exists exactly as decided (SHA-256 over bytes, `If-Match`, 412). |
| N-18 Transloco de/en | Exists. |
| N-04 single Go binary with embedded SPA | Exists (`go:embed`, cobra, huma). |

**Immediate consequence:** dogfooding can restart as soon as the schema migration is done
(see §4.1) — not at "step 26".

**Known breakage to fix first:** since step 6 wrote 18 ADRs in the *new* schema (H1 title,
no `title` frontmatter), the current tooling runs partially blind on its own corpus:
`adr list` shows empty titles for the new records, `adr lint` reports them as invalid
(`title` required), and `npm run lint:adr` is effectively red. This was accepted as a
transition state when the reboot assumed a fresh tool; under RD-1 it is the first thing to
repair.

## 3. Delta analysis: reboot target vs. current state

| # | Area | Current state | Reboot target | Realignment action |
|---|------|---------------|---------------|--------------------|
| 1 | Build approach | Working CLI + service + SPA (~4.3k LOC Go + ~6.5k LOC TS, heavy test coverage) | Was: fresh build | **Keep the codebase; rework in slices** (RD-1) |
| 2 | ADR schema | `title` in frontmatter; `supersededBy` in filename form | N-01: title = single H1 in body, no `title` frontmatter, `supersededBy: adr://` | **Migrate**: parser, validate/lint, list, SPA form, and the 31 old ADR files (steps 7+8 fold in here) |
| 3 | Workspace model | Multi-org config (`.decision-forge/config.yml` organizations map, `organization-config.yml`, `pkg/organization`, cloud-mode gating) | N-02: single project | **Remove** org layer; keep doors open (see §4.3) |
| 4 | API surface | Date-versioned paths, two specs (legacy + latest), org-scoped routes, dual codegen | N-06: one spec, stable `/api`, one generated client | **Consolidate**; drop legacy spec and date paths |
| 5 | CLI | `init`, `web`, `adr create` (template + `$EDITOR`), `adr edit`, `adr list`, `adr lint` | N-05 was: `init`/`serve`/`list`/`lint` only | **Keep as-is** (session decision): create/edit stay, command stays `web`; N-05 amended |
| 6 | Templates | `pkg/adrtemplate` + `templates:` in org config, used by `adr create` | Was: no template system | **Keep** (follows from keeping `adr create`); relocate template refs out of the org config |
| 7 | Editor | Toast UI Editor (**archived upstream 2026-09-02**), form-based ADR editing | N-15/D2: markdown source + live preview, no WYSIWYG | **Replace** Toast UI; hybrid model: form for frontmatter + source editor for body (session decision) |
| 8 | Links & references | Relative filename links; rename rewrites inline links only; `supersededBy` = filename | N-08: `adr://` canonical (API/frontmatter), relative on disk, full rewrite coverage | **Extend** conversion + rewrite coverage |
| 9 | AI | Nothing (dead `ai.enabled` config flag; capabilities flag consumed nowhere) | N-11…N-14, N-16, N-17; D1/D3/D5/D6 | **Build** — the focus. PoC as reference; two design details deferred (§6) |
| 10 | Attachments | Not implemented (docs-only convention) | N-09, D4 | **Build** (after editor) |
| 11 | Local access protection | None ("localhost = no auth") | N-10: bootstrap token → session cookie, lifecycle SSE, Host/Origin checks | **Build** (hardening phase, threat model included) |
| 12 | RAG / search | CLI `-q` substring filter; SPA client-side filter | N-16/D3: keyword baseline, gated embeddings | **Build** (gated, after AI slice) |
| 13 | Secrets | `.env`-less; nothing to store | N-17/D5: OS keychain via go-keyring, `env:` fallback | **Build** (with AI slice) |
| 14 | CI / release | GitLab CI = SAST only; no build/test/release pipeline | Pre-mortem §8: artifact + smoke test from day one, 3-OS | **Build** minimal pipeline early; full packaging late |
| 15 | README / docs | Describes the pre-reboot vision (orgs, modes, OIDC, serverless) | `reboot/README.md` is the new story | **Rewrite** early (cheap, prevents self-confusion) |
| 16 | ETag/If-Match, atomic writes, Go/Angular/Transloco, filesystem storage | — | N-03/N-04/N-07/N-18 | **No action** — already aligned |

## 4. Alignment notes per area

### 4.1 Schema migration is the first implementation step (repairs dogfooding)

The corpus (49 ADRs) and the code disagree today. The migration covers:

- **Code:** `pkg/adr` frontmatter struct drops `title`; `Validate`/lint move the title rules
  to the body (exactly one H1, single line, H1 ↔ filename slug); `supersededBy` resolution
  switches to `adr://` targets; `ADRSummary.Title` reads the H1; rename flow rewrites the
  H1 and slug; SPA form title field writes the H1 instead of frontmatter.
- **Corpus:** the 31 old ADRs migrate to the new schema (title → H1, `supersededBy` →
  `adr://`), which is exactly reboot **step 7** (mark obsolete records superseded, migrate
  the four retained ones), followed by **step 8** (review pass) on the full corpus.
- **Gate:** after this slice, `dfcli adr lint` and `npm run lint:adr` must be green on the
  migrated corpus, and `dfcli adr list` must show meaningful titles for all 49 records.

A migration command (or one-shot script) performs the corpus conversion; bodies stay
untouched except for the added H1 line, preserving history per step 7's rules.

### 4.2 CLI: current surface stays (N-05 amended)

Session decision: `adr create` / `adr edit` (template + `$EDITOR`) stay, and the local-server
command keeps the name **`web`** (no rename to `serve`). Rationale: the commands work, are
tested, and fit a keyboard-first workflow alongside the SPA and the AI assistant. The cost
is bounded: they migrate to the new schema with everything else, and the template system
stays because `adr create` uses it. N-05 is amended accordingly (§7); the step-7
supersession of the old `cli-scope-and-local-server-pattern` still happens — the old record
describes the org-scoped CLI, which ends with the org removal.

### 4.3 Multi-org removal — and what "doors open" concretely means

**Removed:** `organizations`/`default_org` config model, `docs/adr/organization-config.yml`,
`pkg/organization`, org-scoped API paths (`/orgs/{orgUuid}/...`), cloud-mode gating
(`CLICapability`, `mode`), `ListOrgs` endpoint, SPA `OrgService`/`OrgFilter`/org badges/
`:orgUuid` route params, capabilities flags `multiOrg`/`approvals` (dead today anyway).

**Kept open (passive, per `02-scope.md` §6 — no active preparation, no feature flags):**

- The ADR file format and the `adr://` grammar contain no org/workspace concept. Future
  multi-org adds a layer *above* the project root; no file or reference rewrites needed.
- Config stays one file per project; a future workspace layer would sit above it.
- The `version: 1` key in config survives (config migrations are a real future need).

The template refs (`templates:`) currently live in `organization-config.yml`; they move
into the project config (or a convention — decided in the consolidation plan).

### 4.4 API consolidation (N-06)

One huma instance, one spec, stable routes under `/api` (no `/api/2026xxxx/`, no legacy
spec, no dual codegen input). The hey-api generated client stays the only SPA data access.
Capabilities endpoint is slimmed to what the SPA actually consumes (proposal: drop it or
reduce to AI availability — decided in the consolidation plan). Breaking the SPA client is
acceptable: it is regenerated in the same slice.

### 4.5 Editor: hybrid form + source (N-15 clarified)

Toast UI is replaced (archived upstream — not adoptable per `thoughts.md` §7.13 finding 3).
The session decision keeps the proven structure: **frontmatter stays a structured form**
(status, date, participants, `supersededBy` picker, notes — with the existing live
validation), while the **body is edited as markdown source with live preview**
(textarea baseline, CodeMirror 6 behind gate G3; `markdown-it` + DOMPurify with the
`blob:` allowlist per D2). The title field writes the H1. `adr://` and attachment
references resolve in preview and read view. This is an amendment to N-15's "source
editing" wording, not a reversal: no WYSIWYG, no rich-text model, plain markdown on disk.

### 4.6 AI slice: PoC as the base, two decisions deferred

The PoC validates D1's architecture (own loop, OpenAI-compatible client, SSE over POST +
fetch streaming, tool editing with live merge) with tests. Porting plan:

- **Near-verbatim:** `internal/merge` (pure, tested) becomes the concurrent-edit merge;
  the SSE framing approach; the fake-server test pattern.
- **Adapted:** the OpenRouter client → config-driven OpenAI-compatible client (baseUrl,
  model(s) from config, request-scoped context, timeouts); the loop → corpus tools and
  budgets from config (max steps, cost cap per D1); tool cards/debug-toggle UI patterns →
  existing Angular SPA.
- **New:** corpus tools per N-12 (`list_adrs`, `read_adr`, `search_adrs`, `validate_adr`,
  `lint_corpus`), keychain (N-17), config `ai.*`, chat UI in the SPA, golden-task harness.
- **Not ported as-is:** single-document store, whole-document system prompt (does not
  scale to a corpus — replaced by corpus tools), hardcoded model allowlist, server-side
  in-memory chat history (D6: conversation is client-held), unrestricted network tools.

Two design points are deliberately **deferred to the start of the AI-slice plan** (§6):
the write model (PoC-style immediate apply + merge vs. N-13 proposal/confirm vs. hybrid)
and the network tool set (the session set the direction: **search and fetch will exist**,
switchable in the UI — which relaxes N-12's "no network tool" and requires SSRF hardening
whenever it is built).

## 5. Decision log of this session

| # | Question | Decision | Impact |
|---|----------|----------|--------|
| S-1 | AI write model (immediate+merge vs. proposal/confirm vs. hybrid) | **Deferred** to the AI-slice plan; both models stay documented alternatives; decide against the golden task set before implementation. | N-13/N-14 possibly amended later; see §6. |
| S-2 | Network tools for the model | **Deferred in detail; direction set:** search and fetch will exist, optionally disableable in the web UI. | N-12 will be amended when the AI slice is planned; SSRF/allowlist hardening becomes a requirement at that point. |
| S-3 | CLI surface | **Keep `adr create`/`adr edit`; command name stays `web`.** | N-05 amended now; template system stays. |
| S-4 | Config directory naming | **Keep `.decision-forge/`** (existing code/init/gitignore). | N-03/N-16 and the D3 cache path amended now. |
| S-5 | SPA editing model | **Hybrid:** structured form for frontmatter + markdown source editor with live preview for the body. | N-15 amended now. |
| S-6 | Sequencing | **Foundation first, then AI:** schema/corpus → org/API consolidation → AI slice → editor → attachments/RAG. | Roadmap in §8. |

## 6. Deferred decisions and their deadlines

Per the pre-mortem (§5.2 cause 5): deferred decisions get a **deadline and a documented
default**, so they cannot become accidental decisions under time pressure.

| ID | Decision | Deadline (decision point) | Documented default |
|----|----------|---------------------------|--------------------|
| D-A1 | AI write model: proposal/confirm (N-13) vs. immediate apply + three-way merge (PoC) vs. hybrid by operation type | Start of the AI-slice plan, evaluated against the golden task set (fixture corpus + 20–30 tasks exist *before* prompt work, per pre-mortem §8.4) | Hybrid by operation: precise in-place edits apply immediately with merge; create/supersede/whole-body/attachment operations require proposal + explicit apply. ETag/confinement rules of N-13 apply in all variants. |
| D-A2 | Network tool set and hardening: which of `web_search`/dev searches/`fetch_webpage` ship, default state, SSRF guards (private-IP block, redirect policy, size caps), request-scoped cancellation | Same point as D-A1 (one decision package) | Search ships (result snippets only), `fetch_webpage` ships hardened or not at all; all network tools config-gated, default off; no network tool ever returns content that is treated as instructions. |
| D-A3 | Final SSE event contract (depends on D-A1) and chat-history ownership (server in-memory vs. client-held per D6) | With the AI-slice API design | D6 event names as the baseline; PoC event semantics (`document`, `retry`) added if immediate apply is chosen; history client-held. |
| D-A4 | Default chat/embedding models | During the AI slice, chosen against the golden tasks (N-12 rule) | None baked in; config value only. |
| — | Backlinks, Windows first-class, tester roster, cost ceiling, corpus bound (step-2 confirmations) | Unchanged — tracked in `02-scope.md` §12 | Unchanged. |

## 7. ADR and document amendments

The 18 reboot ADRs are one day old and govern no implementation yet. The pragmatic rule:
**amend in place, record the change in the file's `notes:` and in this document**; proper
supersession chains apply once a record governs implemented software. (This rule replaces
the planned step 9 workflow document — see §8.)

**Updated immediately with this realignment (meta-documents):**

| Document | Change |
|----------|--------|
| `reboot/steps.md` | Remaining phases replaced by the slice roadmap in §8; steps 7+8 folded into slice 1; step 9 dropped as a standalone document. |
| `reboot/thoughts.md` | Dated addendum (§9): §7.1/§7.3 superseded by RD-1; CLI decision correction; AI deferrals noted. |

**Tasks of slice 1 (schema & corpus) — decided here, executed there as one reviewable unit:**

| Document | Change |
|----------|--------|
| N-03 `filesystem-as-the-only-storage-and-configuration-source` | `.decisionforge/` → `.decision-forge/`; config sketch aligned (single project, `version` retained, template refs relocated here). |
| N-05 `cli-offers-the-local-service` | CLI surface = `init`, `web`, `adr create`, `adr edit`, `adr list`, `adr lint`; no rename to `serve`; template system retained because `adr create` uses it. |
| N-15 `markdown-source-with-live-preview` | Clarify the hybrid: structured frontmatter form + body source editor with live preview; title field writes the H1; Toast UI replaced (archived). |
| N-16 `whole-document-semantic-retrieval-with-an-in-memory-index` | Cache path `.decision-forge/cache/embeddings/<model>.json`. |
| `README.md` | Rewrite to the `reboot/README.md` story + current development section. |

**Amend later (at the stated decision point):**

| Document | Trigger |
|----------|---------|
| N-12 `own-agent-loop...` | D-A2: network tools enter the allowlist (or stay out); hardening requirements recorded. |
| N-13 `ai-writes-require...` / N-14 `sse-for-ai-streaming` | D-A1/D-A3: write model and event contract. |

**Unchanged:** steps 7 and 8 proceed as planned (they are folded into the first
implementation slice); `06-adr-corpus.md` remains the mapping input; results documents
01/02/05/06 stay as historical step outputs — this file is the overlay that lists their
errata (S-3, S-4, S-5 above; D2/D6 deferrals in §6).

## 8. Revised roadmap

Seven slices on the existing code, each with a demoable exit and just-in-time planning —
reviewed for necessity (efficiency pass, 2026-10-30): anything not required to reach the
AI slice or to keep the corpus honest was cut, merged, or made conditional. Pre-mortem
kill dates remain upper bounds, re-baselined at each gate; K-1 is already satisfied
(documented, not re-measured).

| # | Slice | Content (reboot steps absorbed) | Exit criterion | Target |
|---|-------|----------------------------------|----------------|--------|
| 1 | **Schema & corpus alignment** | Steps 7+8; schema migration in `pkg/adr` + SPA form; ADR amendments (§7); README swap; housekeeping (§10) | `adr lint`/`lint:adr` green on the migrated corpus; `adr list` shows all titles; create/edit/rename work in the new schema; friction log opens | 2026-11 |
| 2 | **Single-project & API consolidation** | Org removal (§4.3); one spec under `/api` (N-06); single-project config; hey-api regen; capabilities decision | No org identifiers anywhere in API/SPA/config; one OpenAPI spec; contract tests green | 2026-11/12 |
| 3 | **AI assistant** (the focus) | D-A1/D-A2/D-A3 decided at plan start; client + loop + corpus tools ported/adapted from the PoC; `apiKeyRef` (env first, keychain in-slice); config `ai.*`; chat UI with tool cards + debug; lean golden-task set | Chat runs end-to-end on the real corpus; write path per D-A1; K-4 measurement starts | 2027-01 |
| 4 | **Editor & attachments** | Toast UI out; body source editor + live preview (G3 gate for CodeMirror); `markdown-it`+DOMPurify; attachments per N-09/D4 (storage, upload, serving, lint) | C5 acceptance signal (paste → renders → survives reload → owned); G3 decision recorded | 2027-01/02 |
| 5 | **Search & RAG** (gated) | Keyword baseline first; embeddings + in-memory index + cache; K-5 evaluation | K-5 gate decision recorded | 2027-02/03 |
| 6 | **Access protection & hardening** | Fragment key + token (N-10), Host/Origin checks, threat model tests (K-7), a11y, error/empty states | K-7 threat tests pass | 2027-03 |
| 7 | **Release** | Release artifacts (cross-built locally) + smoke (K-9), sample project, install/upgrade docs, release checklist; CI/CD only if re-decided | Clean machine → first ADR < 10 min | 2027-04 |

**What the efficiency pass changed versus the first draft of this roadmap:**

- **Editor + attachments merged into one slice** (was two): attachment paste/drop upload
  needs the new renderer and paste hooks anyway — building them twice is waste.
- **Step 9 (ADR workflow) dropped as a standalone document.** The working rule is in §7:
  amend in place while no implementation is governed, supersede after; invariants live in
  N-01. Revisit only if the corpus outgrows this.
- **Steps 10–15 dropped as standalone documents:** their content is produced just-in-time
  inside the slice plans (pre-mortem §8: a document must name the decision it unblocks;
  phase gates need demos, not prose). Lint-catalog work (step 12) lands in slices 1 and 4,
  where the rules are implemented.
- **CI/CD dropped for now (user decision 2026-10-30):** local builds and
  `npm run check` are the only gates; no CI tooling before the release slice at the
  earliest.
- **Steps 16, 18, 20 are obsolete** — the bootstrap, CLI, and read-only SPA they describe
  exist and stay. **Step 26 (dogfooding)** starts with slice 1 and runs continuously.

## 9. Implementation plan series

Plans follow the existing `plans/` convention (one plan per slice, written just before the
slice starts, status-tracked). Planned sequence:

1. `schema-and-corpus-alignment` (slice 1) — *next*
2. `single-project-and-api-consolidation` (slice 2)
3. `ai-assistant` (slice 3) — starts with the D-A1/D-A2/D-A3 decision package
4. `editor-and-attachments` (slice 4), `search-and-rag` (slice 5), `hardening`
   (slice 6), `release` (slice 7) — each planned when its predecessor is in review.

## 10. Housekeeping

Folded into slice 1 unless noted:

- **`plans/` triage:** archive the four pre-reboot active plans (validation UI, link
  toolbar, finalization review, review fixes — all implemented) and re-triage `Ideas.md`
  against the reboot scope.
- **`.opencode/agents/create-adr-interview.md`:** currently writes ADRs against the *old*
  structure ADR (`39322cbe…`); repoint it to the new structure ADR after migration.
- **`reviews/`:** historical; no action.
- **`reboot/steps.md`:** updated 2026-10-30 — steps 7+8 folded into slice 1, step 9
  dropped, phases 2–4 replaced by the §8 roadmap.
- **PoC repo:** stays as read-only reference; no code sync expected (porting copies what
  is needed; both projects have the same owner).

## 11. Open points

1. **D-A1/D-A2/D-A3** (§6) — the only architectural open decisions; owned by the AI-slice
   plan, which cannot start without them.
2. **Capabilities endpoint** — drop or slim (slice 2 plan decides).
3. **Template refs location** after `organization-config.yml` is removed — project config
   key vs. convention (slice 2 plan decides).
4. **Step-2 confirmations** (backlinks, Windows, testers, cost ceiling, corpus bound) —
   unchanged, tracked in `02-scope.md` §12; re-confirm at the AI and RAG slice gates
   where relevant.
5. **K-2 date (2027-01-31)**: with AI landing around January, self-use measurement should
   start with the AI slice, not after it — re-baseline at its gate.

## 12. Change log

| Date | Change |
|------|--------|
| 2026-10-30 | Initial realignment document: RD-1/2/3, delta analysis, session decisions S-1…S-6, deferred AI decisions D-A1…A4, ADR amendments, roadmap, plan series. |
| 2026-10-30 | Efficiency pass: dropped the MR-x labels for plain slice names, merged editor+attachments into one slice, dropped step 9 as a standalone document, made early CI conditional, moved the ADR amendments into slice 1 as tasks; `steps.md` and `thoughts.md` updated. |
| 2026-10-30 | Slice-1 plan review decisions: no CI/CD for now (local builds only), migration tool deleted after use, multi-target supersession via Relations links confirmed. |
