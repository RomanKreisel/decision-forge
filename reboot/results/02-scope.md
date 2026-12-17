# v1 Scope, Success Criteria, and Non-Goals

> **Step:** 2 of `reboot/steps.md` — v1 scope, success criteria, non-goals
> **Date:** 2026-10-29
> **Depends on:** `01-pre-mortem.md`, `thoughts.md` §7 (decisions from 2026-10-28)
> **Status:** Draft for review — items marked *(confirm)* need an explicit sign-off.
> **Feeds into:** steps 5, 10–15 (decisions, architecture, contract, UX, NFRs, tests)

## Table of contents

1. [Purpose](#1-purpose)
2. [The v1 thesis](#2-the-v1-thesis)
3. [Target user and context](#3-target-user-and-context)
4. [v1 scope](#4-v1-scope)
5. [Success criteria](#5-success-criteria)
6. [Non-goals and deliberately deferred work](#6-non-goals-and-deliberately-deferred-work)
7. [Seam and YAGNI policy](#7-seam-and-yagni-policy)
8. [Release shape and milestones](#8-release-shape-and-milestones)
9. [Assumptions and dependencies](#9-assumptions-and-dependencies)
10. [Scope change control](#10-scope-change-control)
11. [Traceability](#11-traceability)
12. [Open points to confirm](#12-open-points-to-confirm)
- [Appendix A — v1 definition of done](#appendix-a--v1-definition-of-done)
- [Appendix B — Change log](#appendix-b--change-log)

---

## 1. Purpose

This document defines what **v1** of the rebooted DecisionForge is, what it is measured
against, and what it explicitly is not. It is the contract that later steps may refine but
not silently widen.

Three rules apply to everything below:

1. **Scope is a budget, not a wish list.** Adding something means removing something or
   moving the release date; there is no third option.
2. **Deferred means closed.** The non-goals in §6 are not "backlog items we will get to";
   they are decisions that require a new, written decision to reopen.
3. **The pre-mortem wins ties.** If a feature competes with trust, a vertical slice, or
   installability, the feature loses.

## 2. The v1 thesis

**DecisionForge v1 is a local workspace for the architecture decisions of exactly one
project, stored as plain Markdown in that project's repository, with an AI assistant that
can read, search, validate, and — under review — edit those records.**

The job it does:

> When I join a project, return to it after months, or need to change a decision, I can
> find out **why the system is built this way** and **safely change the record** — without
> leaving my repository and without trusting a black box.

What makes it different is not the feature list; it is the combination of four properties:

| Property | Consequence |
|----------|-------------|
| **File-native** | ADRs remain ordinary Markdown + YAML frontmatter, readable and editable in any tool, versioned by Git. The tool never becomes the owner of the data. |
| **Local-only** | No account, no deployment, no remote service. One binary serves the CLI, the API, and the SPA on loopback. |
| **AI that works on the record** | The assistant uses tools against the real corpus (read, search, validate, lint, edit) instead of producing text to copy around. |
| **Consistency built in** | IDs, references, supersessions, and attachments are validated continuously, so the corpus stays usable over time. |

The ordering matters. **File-native and local-only are the product's promise; AI is its
differentiator.** If the AI underperforms, v1 can still ship as a trustworthy read/lint/
search/edit tool (see §4.3). If the file layer is untrustworthy, there is no product.

## 3. Target user and context

**Primary user.** A software architect or senior developer who already keeps (or wants to
keep) decision records in the repository, works on a desktop OS, uses Git, and has an AI
provider key available.

**Secondary user.** A team member who clones the same repository and runs the same local
tool to read decisions and — occasionally — propose changes.

**Explicit non-users for v1.** Enterprise architecture boards, non-technical stakeholders,
remote readers without the repository, and anyone expecting a hosted service. They are not
served badly by accident; they are simply not served yet.

**Usage assumptions.**

| Assumption | Value | Why it matters |
|------------|-------|----------------|
| Corpus size | 10–200 ADRs | Bounds search, indexing, and UI choices |
| Concurrent writers | 1 per working copy | Makes ETag/If-Match sufficient; no merge protocol needed |
| Project count | exactly 1 per setup | Removes org/workspace concepts from the core |
| Repository | Git (or any VCS) | Provides history, recovery, and review |
| Network | required only for AI | Everything else works offline |
| OS | Windows, macOS, Linux | Packaging and path semantics are in scope |

## 4. v1 scope

v1 is split into **core** (must ship), **gated** (ships only if its success criterion is
met), and **out** (see §6). Gating is the mechanism that keeps the ambitious features from
holding the trustworthy ones hostage.

### 4.1 Core capabilities

| ID | Capability | In v1 | Acceptance signal |
|----|------------|-------|-------------------|
| C1 | **Project init and local service** | `init` creates the workspace/config; `serve` starts the loopback service and opens the SPA | From an empty directory to a running SPA in one command, no manual config |
| C2 | **Corpus read model** | Parse frontmatter + single-line H1, list, detail, sort/filter by status | A 100-ADR corpus renders completely; malformed files are surfaced, not hidden |
| C3 | **Authoring and editing** | Create, edit, rename (slug), change status, delete (with confirmation) in the SPA; live validation; conflict handling | Create an ADR, edit it, rename it, delete it, and see consistent files + links on disk |
| C4 | **Stable references** | `adr://` canonical form, resolution to SPA routes, relative paths on disk, `supersededBy` | Links survive a tool-driven rename; broken links are reported |
| C5 | **Attachments** | Upload via paste/drop, preview via object URLs, canonical `adr://attachment/...` refs | Image pasted into an ADR renders immediately, survives reload, and is tracked as owned by that ADR |
| C6 | **Validation and lint** | Domain invariants (one H1, unique ID, filename slug, `supersededBy` target, attachments) exposed in UI and CLI | A deliberately broken corpus produces actionable findings; a clean corpus produces none |
| C7 | **CLI surface** | `init`, `serve`, `adr list`, `adr lint` | Scriptable output, exit codes, no create/edit commands |
| C8 | **API contract** | One OpenAPI spec, stable `/api` routes, generated TS client, ETag/If-Match, 412 flow | SPA uses only the generated client; contract tests pass |
| C9 | **SPA shell** | List, detail, editor, chat, settings; i18n (de/en); empty/error/loading states | Usable at 1280 px and 768 px; no dead ends |
| C10 | **Packaging** | Single binary per OS with embedded SPA, sample project, install/upgrade docs | Clean machine → first ADR in under 10 minutes |

**Deliberately *not* part of core, though often assumed:** AI and semantic search. They are
the differentiator, but they are gated — see below.

### 4.2 Gated capabilities

| ID | Capability | Gate | If the gate fails |
|----|------------|------|-------------------|
| G1 | **Write-capable AI** (tools: read, search, edit, validate, lint, attachments) with diff/confirm | ≥ 40% of proposed edits accepted with at most minor changes over 20 real tasks; zero path-confinement violations (pre-mortem K-4) | Ship **read-only AI**: explain, summarize, answer corpus questions, propose a diff as text; no writes |
| G2 | **RAG / semantic search** | Beats the keyword baseline by a clear margin (top-3 hit rate on a 20-query set), cost within budget (K-5, K-8) | Ship keyword search only; keep the embedding client as an unshipped seam |
| G3 | **Source-editor upgrade** (CodeMirror 6 instead of a plain textarea) | Integration inside a one-day timebox; no paste/sanitizer/IME data-loss bugs | Plain textarea + live preview (the required baseline) |

Gating is reviewed at the milestone in §8, not at the end of the project. A gate that fails
is a **scope decision**, not a failure of the project.

### 4.3 The "useful without AI" baseline

This is a hard requirement, derived from FM-01/FM-03: v1 must be worth installing even if
every gated feature is dropped. The baseline is:

- find decisions by list, status, keyword, and reference navigation;
- read a decision with resolved links and attachments;
- create, edit, rename, and supersede decisions safely;
- validate the corpus and see exactly what is wrong;
- run all of it offline on a local repository.

If a feature is not needed for that sentence, it is not core.

### 4.4 Fixed decisions that constrain the scope

These are already decided in `thoughts.md` §7 and are restated here as scope boundaries:

- Single project per setup; filesystem is the only storage; no database.
- ADR files: `<kebab-title>_<uuid-v4>.md`; frontmatter `id`, `status`, `supersededBy`,
  `date`, `participants[]`, `notes`; title is exactly one H1 line in the body.
- Canonical references: `adr://<uuid>/<kebab-title>.md`, attachments
  `adr://attachment/<name>_<adr-uuid>.<ext>`; relative paths on disk.
- One AI provider via an OpenAI-compatible client; no provider registry.
- CLI: `init`, `serve`, `adr list`, `adr lint`. Authoring happens in the SPA.
- One OpenAPI spec, no date-versioned paths; hey-api codegen for the SPA.
- ETag (SHA-256) + `If-Match` + 412 for write conflicts.
- Local access protection via a key in the URL fragment exchanged for a short-lived token.
- Editor library remains open until the editing slice (step 21), within the criteria in
  `thoughts.md` §7.13.
- AI provider choice remains open until step 5/22 (see step 5).

## 5. Success criteria

### 5.1 Definition of v1 done

v1 is done when **all** of the following hold:

1. Every core capability C1–C10 passes its acceptance signal on Windows, macOS, and Linux.
2. Each gated capability either passes its gate or has a written decision dropping it from
   v1 (no silent absence).
3. Zero open K-6 (data integrity) and K-7 (security) incidents.
4. A clean machine can go from download to first ADR in under ten minutes.
5. The sample project demonstrates links, supersession, attachments, lint findings, and
   (if shipped) AI and search.
6. The corpus produced during dogfooding contains at least 20 real reboot ADRs written with
   the tool.

### 5.2 Outcome metrics

| Metric | Target | How measured | When | Source |
|--------|--------|--------------|------|--------|
| Walking skeleton exists | `init` → `serve` → ADR via SPA → file on disk | Manual demo | 2026-12-19 | K-1 |
| Author self-use | ≥ 10 of 14 days using it for own ADR work | Friction log | 2027-01-31 | K-2 |
| External first-run | ≥ 3 outsiders create an ADR unaided; ≥ 1 returns within 7 days | Tester log | 2027-02-28 | K-3 |
| AI edit acceptance | ≥ 40% accepted with ≤ minor changes over 20 tasks | Golden-task log | 2027-02-28 | K-4 |
| Search quality | Semantic top-3 beats keyword by a clear margin on 20 queries | Query set | 2027-03-15 | K-5 |
| Data integrity | 0 unrecoverable losses or silent corruptions | Incident log | continuous | K-6 |
| Security | 0 page-driven or prompt-driven escapes | Threat tests | continuous | K-7 |
| AI cost | ≤ 5 USD per active user per month *(confirm)* | Usage log | 2027-03-31 | K-8 |
| Install time | < 10 min from clean machine to first ADR | Release smoke test | 2027-03-31 | K-9 |
| Time to answer a corpus question | < 2 min for a realistic question | Dogfooding log | 2027-03-31 | FM-09 |

### 5.3 Anti-metrics

These are explicitly **not** success, even though they are easy to measure and satisfying
to increase:

- number of ADRs in the corpus (volume without quality is FM-09);
- number of lint rules;
- lines of code or test count;
- number of shipped features or completed steps;
- green CI on an empty skeleton.

If a status report leads with any of these, it is hiding the outcome metrics.

## 6. Non-goals and deliberately deferred work

### 6.1 Deferred capabilities

| Item | Why deferred | What "not walling off" means here | Revisit when |
|------|--------------|-----------------------------------|--------------|
| **Multi-org / workspaces** | No current user; dominates v1's architecture (v1 failure) | File layout is one project root; config is one file; nothing assumes a global org ID in the ADR format or link grammar. Adding a workspace layer later must not require rewriting files or references. | A real multi-team deployment asks for it |
| **User management / OIDC** | No server, no accounts, single local user | Access control is a token gate, not an identity system; endpoints do not bake in a user model | Hosted or shared deployment exists |
| **Deployed backend / cloud** | Contradicts local-only promise and adds operations | The service is a normal HTTP API; it could run remotely later without changing the domain | There is demand for remote reading |
| **Database / alternative storage** | Filesystem is the source of truth and the promise | Domain logic reads through a small set of file operations; no storage abstraction is built now | Corpus size or concurrency breaks the filesystem model |
| **Sync engine** | Needs a backend and a second source of truth | No conflict-free replication assumptions; ETag handles single-writer conflicts | A backend exists |
| **Approval workflows** | Governance feature for organizations, not for one architect | Status model stays simple; no approval state machine is invented | Multi-user organizations are in scope |
| **Provider plurality** | One provider, thin client, decided in step 5 | The seam is the OpenAI-compatible wire format, not a provider registry | A second provider has a concrete, funded need |
| **Template system** | The AI prompt (or a default body) defines the shape | New-ADR body is a constant/prompt, not a template engine | Users ask for organizational templates |
| **CLI create/edit** | Authoring belongs in the SPA; CLI focuses on serving | CLI and API share the same domain operations, so adding commands later is cheap | A scripted workflow requires it |
| **Versioned API paths** | One consumer (the SPA), one spec | Routes are stable and versioned by contract, not by date in the URL | External clients exist |
| **Backlinks / "referenced by"** | Nice for navigation, not required for the core job *(confirm)* | Links are resolved and indexed, so the data for backlinks already exists | Link navigation is used heavily |
| **Real-time collaboration** | Single-writer assumption; ETag covers conflicts | Edits are individually consistent; no CRDT/OT design | Multi-user editing is required |
| **Template gallery, plugins, themes** | No current need; platform thinking | SPA is a normal app with a build step | Concrete requests |

### 6.2 Non-goals of the product

DecisionForge v1 is **not**:

- a general wiki or knowledge base for arbitrary documents;
- a Git client or code review tool;
- a code assistant or IDE plugin;
- a static site generator for publishing ADRs;
- a decision-approval or compliance system;
- a replacement for the user's editor — it is the place where decisions are found,
  cross-checked, and deliberately changed.

## 7. Seam and YAGNI policy

The reboot's rule (`thoughts.md` §2.5) is restated as an actionable test.

**A seam is allowed only if it justifies itself today by at least one of:**

1. **Testability** — the boundary lets a test replace I/O (filesystem temp dirs, fake LLM
   responses) without which the behavior cannot be tested.
2. **A known second consumer** — not a hypothetical one; a second caller exists in the
   current code.
3. **Materially clearer structure** — the boundary removes real coupling in the current
   design, not a future one.

**Explicitly not allowed in v1:**

- a storage/repository interface with one implementation;
- a provider registry or model abstraction beyond the wire format;
- a plugin system, event bus, or generic middleware pipeline;
- feature flags for deferred capabilities;
- configuration keys that nothing reads;
- abstractions introduced "so multi-org is easier later".

**Review question for every PR:** *What current need does this serve?* If the answer is a
future scenario, it belongs in §6, not in the code.

## 8. Release shape and milestones

Milestones are vertical slices, not layer completions. Dates are targets to be confirmed
against the pre-mortem kill criteria.

| Milestone | Content | Steps | Exit criterion | Target |
|-----------|---------|-------|----------------|--------|
| **M0 — Walking skeleton** | Bootstrap, minimal domain (parse/serialize/list), `serve`, one ADR created via SPA, file visible on disk | 16–18 (minimal) | Demo passes; CI builds artifact on 3 OS | 2026-12-19 |
| **M1 — Read-only SPA** | Corpus list/detail, link resolution, attachments rendering, i18n shell | 19–20 | Read a 100-ADR sample corpus, navigate links, see attachments | 2027-01-15 |
| **M2 — Editing** | Editor decision + integration, live validation, ETag/412 UX, rename with reference rewrite, attachments upload | 21 | Rename an ADR and see all references consistent; conflict flow works | 2027-01-31 |
| **M3 — AI** | Provider client, tool loop, read/validate/search tools, diff/confirm, chat UI; write tools gated | 22 | K-4 measured; gate decision recorded | 2027-02-28 |
| **M4 — RAG** | Embedding pipeline, in-memory index, semantic search tool/UI; gated | 23 | K-5 measured; gate decision recorded | 2027-03-15 |
| **M5 — Hardening** | Full lint catalog, error/empty states, accessibility, performance, cleanup tooling, docs | 24 | Release checklist green except packaging | 2027-03-31 |
| **M6 — Release** | Embedded SPA binary, install/upgrade docs, sample project, release checklist | 25 | Clean-machine test passes; v1 shipped or explicitly descoped | 2027-04-15 |

**Dogfooding (step 26) is not a milestone at the end.** It starts at M2 and runs
continuously; M6 closes with the friction log reviewed, not with the log started.

## 9. Assumptions and dependencies

| Dependency | Needed for | Risk if wrong |
|------------|------------|---------------|
| Go toolchain (current stable) | CLI, service, binary | Build/CI drift |
| Node + package manager | SPA build, OpenAPI codegen | Reproducibility of generated client |
| One AI provider with an OpenAI-compatible API | G1, G2 | Provider choice and cost (step 5) |
| Git | User's workflow, recovery | No issue; the tool works on plain files |
| Network access for AI only | G1, G2 | Core stays functional offline |
| Three-OS CI runners | Packaging and path semantics | Install failures (FM-07) |
| 3–5 external testers | K-3 | Feedback loop collapses (FM-03/FM-08) |

## 10. Scope change control

A scope change is any addition to §4.1 or §4.2, any removal from §6, or any capability that
requires touching a deferred item.

**Required for a change:**

1. A written proposal naming the capability and the user problem it solves **now**.
2. The cost: which milestone slips, or what is removed to pay for it.
3. The effect on the success criteria in §5 — does it serve one, or only look good?
4. A decision record (ADR once the corpus exists; a note in this document before that).
5. Explicit sign-off.

**Default answer: no.** "It's small" is not a scope argument; small additions are how the
first system grew. If an idea survives this process, it is probably worth building.

## 11. Traceability

| Scope area | Detailed in | Verified by |
|------------|-------------|-------------|
| AI provider and tool set | step 5, step 22 | K-4, golden tasks |
| Editor library | step 5, step 21 | G3 gate |
| RAG details | step 5, step 23 | K-5 |
| Attachment limits and handling | step 5, steps 11/21 | Attachment acceptance in C5 |
| API key storage, local access | step 5, step 14 | K-7 threat tests |
| Streaming vs. polling | step 5, step 11 | Chat UX acceptance |
| Module boundaries and data flow | step 10 | Architecture review |
| API surface and ETag flow | step 11 | Contract tests |
| Invariants and lint rules | step 12 | Fixture corpus |
| UX flows and states | step 13 | M1–M2 demos |
| Access protection, performance, logging, i18n | step 14 | K-7, K-9 |
| Test strategy (golden files, contracts, E2E) | step 15 | CI |

## 12. Open points to confirm

1. **Backlinks** — proposal: out of v1; navigation via links and `supersededBy` is enough.
2. **Gating** — is the core/gated split acceptable, or must AI be an unconditional v1
   feature? (Pre-mortem argues for gating.)
3. **Windows** — first-class with CI, or best-effort? Affects M0 and packaging budget.
4. **AI cost ceiling** — confirm 5 USD per active user per month or set another number.
5. **External testers** — who are the 3–5 people, and when are they recruited (by M1 at the
   latest)?
6. **Corpus upper bound** — is 200 ADRs the right assumption for search/index design?
7. **v1 release date** — is 2027-04-15 the target, or is the milestone chain date-driven?

## Appendix A — v1 definition of done

Use as the release checklist; each line is a yes/no.

**Product**

- [ ] `decisionforge init` works in an empty directory
- [ ] `decisionforge serve` opens a usable SPA
- [ ] Create, edit, rename, supersede, and delete an ADR
- [ ] Links resolve and survive renames
- [ ] Attachments upload via paste/drop and render after reload
- [ ] Lint reports real problems and no false positives on the sample corpus
- [ ] CLI `adr list` / `adr lint` are scriptable (stable output, exit codes)
- [ ] AI: gated feature shipped or explicitly dropped, decision recorded
- [ ] Search: semantic shipped or keyword-only, decision recorded
- [ ] SPA available in German and English

**Trust**

- [ ] Zero known data-loss or corruption paths
- [ ] Path confinement enforced in the tool layer and tested
- [ ] Origin/Host checks and token TTL verified
- [ ] Every ADR content write goes through ETag/If-Match
- [ ] Golden-file tests for Markdown ↔ `adr://` round-trips
- [ ] Recovery path documented (Git + tool behavior)

**Operations**

- [ ] Single binary on Windows, macOS, Linux
- [ ] Clean-machine install under 10 minutes
- [ ] Sample project included
- [ ] Install, upgrade, and troubleshooting docs written
- [ ] CI builds, tests, and smoke-tests the artifact on all three OS

## Appendix B — Change log

| Date | Change |
|------|--------|
| 2026-10-29 | Initial draft (step 2) |
