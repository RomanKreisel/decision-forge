# DecisionForge

**Architecture decisions, documented where they belong — and kept usable.**

[![Watch the DecisionForge demo on YouTube](https://img.youtube.com/vi/n3R9uOvf2kI/maxresdefault.jpg)](https://youtu.be/n3R9uOvf2kI)

**Watch the 90-second demo** — plain Markdown records, semantic answers, a guided ADR
interview, reviewable AI edits, print/static export, and the CLI.

DecisionForge is a workspace for Architecture Decision Records (ADRs) that stay in your
repository as plain Markdown files, versioned by Git like everything else you build.
Around that corpus it adds the things teams actually miss: a way to find past decisions,
tooling that keeps records consistent, and AI assistance that helps you write and revise
them in place instead of producing text you have to copy around.

## The problem it solves

Decisions get made every day, but they rarely get documented. When they do, the record
ends up in a wiki nobody reads, in a chat thread from six months ago, or in a design
document that was never updated. New team members reverse-engineer the reasoning;
seasoned ones repeat it in every onboarding; and AI coding assistants guess at
conventions because nobody can point them to the decisions behind them.

ADRs fix the writing part. DecisionForge fixes the part that usually breaks afterwards.

![The DecisionForge ADR list in the local web UI](docs/assets/adr-list.png)

## What you get

**Records that last.** Every decision is a normal Markdown file with structured
metadata, living next to the code it describes. Readable in any editor, diffable in any
review, versioned by the repository you already have. Nothing is locked into a
proprietary format or platform.

**References that don't break.** Records keep stable identities, so renaming or
reorganizing them doesn't leave dangling references. Cross-references between decisions
stay intact, and seeing which decisions build on or replace each other is part of the
workflow rather than a manual chore.

**A corpus you can actually query.** Full-text search is the baseline; semantic search
lets you ask in your own words and still surface the right decision — including the ones
whose exact wording you've forgotten.

**AI that works on the record.** Rather than generating a draft for you to paste
elsewhere, the assistant can read your existing decisions, check them for consistency,
resolve references, and edit the Markdown directly. Every change is recorded so you can
review and undo it. It understands the conventions of your corpus because it works
within the same files you do. Creating a new ADR can be a guided interview: the assistant asks the
selected template's questions in the chat, offers choices plus a free-text answer, and
writes the record from your answers.

**Consistency without policing.** Statuses, supersessions, and links are validated
automatically. Problems surface while you're writing, not in a review two weeks later.

**Labels you control.** Each project defines its own small label set — up to 100
high-level categories — in `.decision-forge/config.yml`. An ADR can carry any subset,
the AI proposes matching labels from your list (never inventing new ones), and lint
rejects labels that are not defined. Labels appear in the list, the editor, the detail
view, and the published site.

**Zero infrastructure.** Everything runs on your machine, in your project. No server to
operate, no account to create, no separate service holding your records. With nothing to
deploy and nothing to sign up for, getting started is a single command and the exit is
just your files.

## How you work with it

Use the terminal for the everyday work — creating a record, listing what's there,
checking the corpus for problems:

```bash
dfcli init                    # create the workspace and its configuration
dfcli init --demo=list        # list the demo ADR packs and exit
dfcli init --demo=livescores  # seed a realistic 50-ADR demo corpus
dfcli adr create              # create an ADR from a template in $EDITOR
dfcli adr list                # list ADRs with status, date, and title
dfcli adr view <id>           # render one ADR, with its AI summary when available
dfcli adr search "agent loop" # keyword search; add --semantic for the AI search answer
dfcli ai ask "why an agent loop?"  # the web UI's semantic answer, in the terminal
dfcli adr lint                # check the corpus for broken links and schema issues
dfcli adr label apply --all   # assign labels from the project taxonomy (add --heuristic without AI)
dfcli ai refresh --dry-run    # report summary/embedding cache refreshes
dfcli cleanup                 # show derived local state; add --cache, --orphans, or --all
dfcli export site --out public/adr  # publish a static, frontend-only ADR site
```

`adr view` prints the ADR body and, when AI is enabled, its AI preview.
`--raw` emits Markdown, `--summary=never` skips the preview, and
`--format json` is the script shape. `adr search` is keyword-only unless
`--semantic` is passed; semantic search and `ai ask` use the same retrieval,
rerank, and answer pipeline as the web search answer card. `ai ask` always
treats its input as a question and lists the ranked source ADRs after the
answer. These commands are read-only: AI writes, diffs, and undo stay in
`dfcli web`. `adr label` is the one AI-assisted CLI write: it only changes the
frontmatter label selection and supports `--dry-run` for review.

Demo packs are static, embedded Markdown corpora for fictional products. They
exist to show links, supersessions, filters, lint, search, and export on a real
corpus instead of an empty directory. Seeding refuses an initialized project
and an ADR directory that already contains records.

Every seeded ADR carries a `DEMO CONTENT` marker, the role members are
science-fiction characters with addresses under the reserved `.example` TLD,
and the seeded ADR directory gets a `README.md` warning. Treat a seeded corpus
as a showcase, never as your project's decision log.

| Pack | Product | Stack | ADRs |
| --- | --- | --- | --- |
| `recipe-box` | Recipe and meal-planning web app | PHP / Laravel | 8 |
| `expenses` | Employee expense and travel reimbursement, Android only | Java 21 / Spring Boot, Kotlin Android | 18 |
| `livescores` | Live sports scores and push alerts | Go | 50 |
| `marketplace` | E-commerce marketplace | .NET 10, Python for ranking | 160 |

See [`docs/static-site-export.md`](docs/static-site-export.md) for the output
layout, selection rules, AI summaries, and the publishing-risk warning. The
web UI also offers a **Print** format on `/export` and a **Print** action on
each ADR; both produce a browser-printed document from the same renderer (no
CLI command and no server-side PDF). Saving as PDF is available only where the
browser's Print dialog offers it.

When a visual overview, the live preview, or the AI workflow fits better, open the local
web interface:

```bash
dfcli web
```

`dfcli web` picks a free port, opens the UI in your browser, and serves until you
stop it — press `Q` in the terminal, use Ctrl+C, or close it from the launcher.
Closing browser tabs does not end the server.

`--stdio=human` is the default terminal experience. `--stdio=jsonl` (web-only) is
the machine channel used by the Windows launcher and by scripts: stdout is
newline-delimited JSON events versioned by the `ready` event, stdin accepts JSON
commands such as `{"t":"open"}` and `{"t":"shutdown"}`, and human diagnostics
stay on stderr. A protocol consumer must read **stdout only** and must not merge
stderr (`2>&1`) or read the child through a pty that combines both streams. See
[JSONL Stdio Protocol for `dfcli web`](docs/adr/jsonl-stdio-protocol-for-dfcli-web_0aa42a33-57cd-4dc5-9c8f-1aad56642e43.md).

On Windows, the `DecisionForge.exe` tray launcher (built alongside the CLI) opens
projects from the tray with no console window.

Both operate on the same files in the same repository; you can switch freely at any
point. The CLI and the local service call the same domain operations, so validation,
reference rewriting, and status handling behave identically.

## Status

DecisionForge is in early development, and the interfaces are still taking shape. It is
built for international teams from day one: documentation and terminal output in English,
a multilingual web interface.

The current focus is the file-based foundation: the ADR schema and corpus, a
single-project workspace, and the AI assistant. The roadmap and the decisions behind it
live in [`reboot/realignment.md`](reboot/realignment.md).

## Technology stack

| Area | Choice | ADR |
|------|--------|-----|
| CLI and local service | Go | [Go for the CLI and Local Service](docs/adr/go-for-the-cli-and-local-service_9db7baa7-cbda-4f53-901d-f869ae7fa0b0.md) |
| Web UI | Angular with signals and Angular Material | [Angular with Signals for Frontend](docs/adr/angular-with-signals-for-frontend_8a0de2ea-df9c-42b1-9d8f-a018989b425f.md), [Angular Material as UI Component Library](docs/adr/angular-material-as-ui-component-library_a4b8c2d0-1e3f-4a5b-9c7d-8e9f0a1b2c3d.md) |
| Localization | Transloco | [Transloco for UI Localization](docs/adr/transloco-for-ui-localization_f24a29c0-0ec8-4e50-93c2-5e58ab16ebdc.md) |
| Storage | Filesystem plus Git; no database | [Filesystem as the Only Storage and Configuration Source](docs/adr/filesystem-as-the-only-storage-and-configuration-source_5c8fcb7a-17bb-4aae-9ea2-7152e636a28f.md) |
| Record format | Markdown with YAML frontmatter and an H1 title | [ADR Structure Definition](docs/adr/adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md) |
| References | Stable `adr://<uuid>/<slug>.md` identifiers | [Canonical adr:// References](docs/adr/canonical-adr-references_c291c775-a909-4239-9e95-55e3950d69ba.md) |
| Editing | Structured frontmatter form, Markdown body, live preview | [Markdown Source with Live Preview](docs/adr/markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md) |
| API | Local JSON API with ETag-based optimistic locking | [ETag-Based Optimistic Locking](docs/adr/etag-based-optimistic-locking_4b5490ac-9a68-4634-a0d8-0386c53971d8.md) |
| AI | Own agent loop over an OpenAI-compatible API with named provider presets; local AI settings in a gitignored file | [Own Agent Loop with an OpenAI-Compatible Client](docs/adr/own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md), [OpenCode as a Second AI Provider](docs/adr/opencode-as-a-second-ai-provider_4550a629-9c25-4e8f-b10a-a248861c210f.md), [Local AI Settings in a Separate File](docs/adr/local-ai-settings-in-a-separate-file_46ed74ca-3ea0-43b1-b299-9d7f98392258.md) |
| Search | Keyword search by default; optional, gated whole-document semantic search | [Whole-Document Semantic Retrieval with an In-Memory Index](docs/adr/whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md) |

Every architectural decision in this project is recorded as an ADR in
[`docs/adr/`](docs/adr/). The authoritative definition of the format is the
[ADR Structure Definition](docs/adr/adr-structure-definition_d61e771e-9924-47ba-b70a-a373923631bd.md);
the template lives at [`docs/adr/templates/adr-template.md`](docs/adr/templates/adr-template.md).
Open **Settings** from the header gear icon to edit the project configuration
without touching `.decision-forge/config.yml` by hand. The page edits `adr_dir`
and the template registry in `config.yml`, and the AI provider
(`ai_provider`: `openrouter` or `opencode`), models, prompts, and run limits in
the local, gitignored `.decision-forge/ai-settings.yml`. A fresh project has
**no default provider**: enable AI and choose one in the picker, or select it
from the provider dropdown. OpenCode uses `ai_opencode_plan` (`go` by default,
or `payg`). Template rows can be reordered; the first row is the implicit
default used by the web create form. Each configured template row also has an
edit action that opens the template editor in a dialog; the editor reads and
writes that template's content (or use
`/api/adr-template?name=<template name>` directly). When more than one template
is configured, the web create form shows a template dropdown; if the ADR already
has changes, switching templates asks before replacing the body. The dropdown is
hidden when only one template exists and is not shown when editing an existing
ADR. Changing `adr_dir` does not move existing ADR files. Saved config changes
are written atomically with ETag optimistic locking and apply immediately:
the server re-reads the configuration files for each request, so `adr_dir`,
template add/remove/reorder/rename, and the AI provider take effect without
restarting `dfcli web`.
The AI settings file is created automatically with defaults by `dfcli init` and
by any CLI load when it is missing; existing `ai_*` keys in `config.yml` are
migrated into it and removed from the shared file. It can be edited in the web
UI, through `PUT /api/config`, or by hand, and is ignored by git.
`dfcli init` writes a stable `project_id` UUID to `config.yml` and prints it.
Existing projects receive one on their next config or AI-settings write after
upgrade; a malformed stored UUID is rejected rather than replaced, because a new
UUID would orphan a project-scoped key. The UUID is not a secret and is shown
read-only in Settings.

The page also stores the provider's API key in the operating system keychain
(service `decisionforge`). The default **global** scope uses the provider name
as the account (`openrouter`, `opencode`), so the existing per-user keys coexist
and need no migration. The optional **project** scope
(`ai_key_scope: project` in the local `ai-settings.yml`) uses
`project:<project_id>:<provider>`, which lets each project appear separately in
the provider's billing and statistics. Project scope never falls back to the
global key: if the project key is missing, AI stays unavailable with an
actionable message. Switching providers never deletes another provider's key.
The key is write-only: it is never shown again, never stored in the config file,
and the API reports only whether a key is configured. The key panel follows the
provider and scope selected in the form, so a key for a newly selected pair can
be stored before the config change is saved. Cloning a project copies its
`project_id`; on the same OS user the clone shares the same project keychain
account.
OpenCode chat-completion requests carry a stable `x-opencode-session`: the
persisted conversation ID for chat/compaction, the ADR UUID for a single-ADR
preview, a hash of the sorted ADR IDs for a summary batch, and a hash of the
candidate IDs for semantic-search rerank/answer. Embedding requests omit it.

Settings also controls the project-wide AI switch (`ai_enabled`, off by
default), the provider (`ai_provider`), the OpenCode plan
(`ai_opencode_plan`), the per-provider model fields, and the editable prompts.
Model fields may stay empty; runtime resolves the selected provider's defaults:
OpenRouter uses `openai/gpt-6-luna` and `openai/text-embedding-3-small`,
OpenCode uses `gpt-6-luna` and `text-embedding-3-small`. Switching providers
rewrites only fields that are empty or still equal to the previous provider's
default; custom model IDs are preserved. The model pickers search the selected
provider's public catalog and mark OpenCode free-tier chat models as
unavailable; those models are never selectable or used as defaults. Saving is
blocked while a selected chat, summary, search, or embedding model is missing
from a successfully loaded provider catalog or is marked unavailable; the
Settings form expands **Advanced**, scrolls to the first affected box, and
shows the error there. When the catalog itself cannot be reached the save stays
possible, because the provider's reachability is reported separately by the
connection tests. If the saved chat model disappears later, opening the chat
blocks sending until an available model is chosen; the model picker opens
automatically and the composer stays disabled. The AI
section's **Advanced** panel also sets
the per-run cost cap (`ai_cost_cap_usd`, default 0.50 USD) and the per-run
timeout (`ai_run_timeout_seconds`, default 1800 seconds); `0` disables either
limit, and negative values are rejected. Reset restores the built-in ordering
prompt.
The ADR list search stays keyword-only over the loaded corpus; the list never
calls a model and never switches modes. Retrieval-augmented answering happens
only in the chat: when a chat run needs project context, DecisionForge embeds
the eligible ADRs, orders the candidate documents for the current question, and
sends the selected context to the selected provider. Search settings tell users
that chat content and eligible ADR text are sent to that provider. DecisionForge
does not enforce search or monthly spend caps; use a separately budgeted key and
the provider's account controls. The per-run cost cap uses estimated catalog
list prices and is a safety limit, not the OpenCode Go allowance. If AI or the
provider is unavailable, chat says so and the keyword list search keeps working.

Settings has two saved-value connection tests: **Check credentials** performs an
authenticated catalog read without token spend, and **Test chat completion**
sends a tiny non-streaming completion with the effective chat model. A 2xx with
at least one choice counts as success even when a reasoning model returns no
text. Both are disabled while the form is dirty or the provider change is
unsaved, so the keychain stays the single source of truth; a details dialog
shows the sanitized HTTP status and provider reason without the key. `dfcli ai
status` prints the enabled state, provider, plan, key scope, key presence,
effective models, sidecar coverage (`up-to-date/total` with a percentage), and a
ready flag without a network call or the key; use `dfcli ai status --format json`
for scripts. It exits 0 when AI is unconfigured. Add `--check-credentials` for
the saved-value catalog check (no token spend) or `--test-completion` to send a
tiny chat completion with the selected model; with either flag the command
exits non-zero when the requested test fails. `dfcli ai ask` and
`dfcli adr search --semantic` reuse the same semantic-search prompts and answer
pipeline as the web UI; `dfcli ai refresh` keeps the disposable summary and
embedding caches current in headless workflows, refreshes both scopes
concurrently when both are selected, uses up to four concurrent provider calls
by default (`--threads`), and prints progress to stderr.

The retrieval release gate is reproducible with `go run ./pkg/rag/eval`:
`-keyword-only` measures the offline keyword baseline, and the default mode
measures semantic retrieval against the selected provider (`-provider openrouter`
or `-provider opencode`) using the provider's environment variable or
`-keychain`. Results are recorded in the retrieval ADR.

## Project structure

```
decision-forge/
├── apps/
│   ├── cli/                  # Go CLI and local service (embeds the built web UI)
│   └── web-ui/               # Angular web UI
├── pkg/
│   ├── adr/                  # Domain model, parser, lint rules, references
│   ├── adrtemplate/          # Embedded ADR template
│   ├── api/                  # API types and spec generation
│   ├── config/               # Project configuration
│   └── version/              # Build version
├── docs/adr/                 # The ADR corpus, including this project's own records
├── plans/                    # Implementation plans
├── reboot/                   # Reboot decisions, roadmap, and step results
├── tools/                    # Repository tooling
└── tools.go                  # Pinned tool dependencies
```

See [`docs/go-packages.md`](docs/go-packages.md) for the full list of Go packages
and what each one is responsible for.

## Development

Prerequisites: Go (see [`go.mod`](go.mod)) and Node.js with npm.

```bash
npm run init          # install dependencies and build everything
npm run dev           # backend watcher + Angular dev server with HMR
npm run build         # spec generation → web UI build → CLI build (./dfcli)
npm run lint          # web UI and E2E lint plus go vet, gofmt, revive, and ADR lint
npm run test          # web UI, Go, and E2E tests
npm run check         # full gate: spec generation, all lint, ADR lint, all tests
npm run run:cli:web   # build and start the local service with the web UI
```

`npm run build` is ordered explicitly: `build:specgen` (Go types → OpenAPI specs via
`go generate ./pkg/...`), then `build:web-ui` (whose `prebuild` generates the typed
Angular client and runs `ng build`), then `build:cli` (which regenerates the
Windows resource files, embeds the built web UI, and on Windows additionally
builds the GUI-subsystem tray launcher `DecisionForge.exe`). The
codegen config lives in
[`apps/web-ui/openapi-ts.config.ts`](apps/web-ui/openapi-ts.config.ts); running the
web-UI scripts standalone requires the specs to exist first (`npm run build:specgen`).

### Development loop

`npm run dev` runs two processes side by side:

| Process | Command | URL |
| --- | --- | --- |
| Backend | `air` rebuilds and restarts `dfcli web` on Go changes | `http://127.0.0.1:4300` |
| Frontend | `ng serve` with HMR on TypeScript/HTML/SCSS changes | `http://localhost:4200` |

Open `http://localhost:4200` (not `127.0.0.1`, which is a different browser
origin). The Angular dev server proxies `/api` and `/docs` to
`http://127.0.0.1:4300` (`apps/web-ui/proxy.conf.json`), so browser requests
stay same-origin and the API needs no CORS headers. `air` is pinned in the
script (`go run github.com/air-verse/air@v1.67.4`) and deliberately not added to
`go.mod`; its configuration lives in [`.air.toml`](.air.toml). The first start
downloads and compiles air once, after which it runs from the module cache.

Ports are wired into three files: `.air.toml` (`-p 4300`),
`apps/web-ui/proxy.conf.json` (target `4300`), and `settings.json` (origin
`http://localhost:4200`). Change them together.

`apps/web-ui/src/assets/settings.json` points at `http://localhost:4200`, the
Angular dev server, whose proxy forwards `/api` to the backend. The value must
not be empty (the UI treats an empty base URL as "settings not loaded" and never
requests anything) and must not be the API origin (the service sends no CORS
headers by design). The single-binary path is unaffected: `dfcli web` overrides
`/assets/settings.json` at runtime with the absolute URL of its own listener, so
the embedded UI keeps working.

The Go package embeds `apps/cli/web-ui/dist`, so the directory must exist before
any Go build runs. The first `npm run dev` builds it once (via
[`tools/ensure-web-ui-dist.mjs`](tools/ensure-web-ui-dist.mjs)) if it is missing.
To run only one side, use `npm run dev:api` or `npm run dev:web`.

Changing the API surface still needs the codegen steps: `npm run build:specgen`
and `npm --prefix apps/web-ui run openapi:gen` (the generated client is
gitignored and not rebuilt by the watcher).

Generated artifacts — `dist/openapi.json` and
`apps/web-ui/src/app/core/api/generated/` — are gitignored and recreated by the build.
