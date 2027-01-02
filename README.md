# DecisionForge

**Architecture decisions, documented where they belong — and kept usable.**

**[Project page, screenshots & demo →](https://romankreisel.github.io/decision-forge/)**

DecisionForge is a local-first workspace for Architecture Decision Records (ADRs).
Records stay in your repository as plain Markdown files with YAML frontmatter,
versioned by Git. A single Go binary (`dfcli`) and an embedded Angular web UI add
search, validation, a reviewable AI assistant, and static/print export without a
database or hosted service.

<p align="center">
  <a href="https://romankreisel.github.io/decision-forge/">
    <img src="docs/assets/decision-forge-demo.png" width="1200" alt="DecisionForge in motion: the ADR list, an AI semantic search answer, dfcli in the terminal, the Markdown editor with live preview, an AI edit reviewed next to the chat, and a Mermaid diagram inside an ADR">
  </a>
</p>

## Status

Pre-1.0 and under active development. All project decisions are recorded in
[`docs/adr/`](docs/adr/).

## Install

Prebuilt binaries are published on [GitHub Releases](https://github.com/RomanKreisel/decision-forge/releases/latest).

### Windows x64

With WinGet:

```powershell
winget install --id RomanKreisel.DecisionForge -e
```

Alternatively, Windows 10/11 x64 builds are available from
[GitHub Releases](https://github.com/RomanKreisel/decision-forge/releases):

- `decision-forge-<version>-windows-x64-setup.exe` installs DecisionForge and
  `dfcli` for the current user (no administrator prompt), adds a Start Menu
  shortcut, and optionally adds `dfcli` to your `PATH`.
- `decision-forge-<version>-windows-x64.zip` is the portable archive
  (`dfcli.exe` and `DecisionForge.exe`).

### macOS

With Homebrew:

```bash
brew install RomanKreisel/tap/decision-forge
```

Without Homebrew, use the install script:

```bash
curl -fsSL https://raw.githubusercontent.com/RomanKreisel/decision-forge/main/install.sh | bash
```

Both install `dfcli` for Apple Silicon (`arm64`) and Intel (`x64`). The script
downloads the latest release, checks it against `SHA256SUMS`, and installs
`dfcli` into `/usr/local/bin` (using `sudo` only when that directory is not
writable). Run it again to upgrade, or keep using Homebrew and upgrade with
`brew upgrade decision-forge`.

### Linux and macOS archives

The install script above also works on Linux x64. If you prefer a manual
download, the release archives are:

| Platform | Archive |
| --- | --- |
| Linux x64 | `decision-forge-<version>-linux-x64.tar.gz` |
| macOS x64 | `decision-forge-<version>-macos-x64.tar.gz` |
| macOS arm64 | `decision-forge-<version>-macos-arm64.tar.gz` |

Extract the archive, put `dfcli` on your `PATH` (`chmod +x dfcli`), and verify the download against the release's `SHA256SUMS`. Then run `dfcli init` in your project and `dfcli web` to open the local UI.

The release binaries are currently unsigned: Windows SmartScreen may warn when the installer is downloaded directly from a browser, and macOS may require allowing a browser-downloaded binary in System Settings. Homebrew and the install script avoid the macOS prompt because they download with `curl`, which does not set the quarantine flag.

## Quickstart

Run `dfcli init` in your project directory to create `.decision-forge/config.yml`,
the default ADR template, and the ADR directory:

```bash
dfcli init
```

Shared project configuration lives in `.decision-forge/config.yml`. Personal
preferences and AI setup live in your OS user config directory, keyed by the
project's `project_id`, never inside the repository.

### Try it with a demo corpus

To explore DecisionForge without writing ADRs first, seed a bundled demo pack:

```bash
dfcli init --demo=list        # list the bundled packs and exit
dfcli init --demo=livescores  # seed a realistic 50-ADR demo corpus
```

Demo packs are static, embedded Markdown corpora for fictional products. They
exist to show links, supersessions, filters, lint, search, and export on a real
corpus instead of an empty directory. `--demo=list` writes nothing and works in
an initialized project; seeding refuses an initialized project and an ADR
directory that already contains records.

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

### Open the web UI

```bash
dfcli web
```

`dfcli web` picks a free port, opens the UI in your browser, and serves until you
stop it — press `Q` in the terminal, use Ctrl+C, or close it from the launcher.
Closing browser tabs does not end the server.

On Windows, the `DecisionForge` tray launcher opens projects without a console
window. When Chromium Edge is installed it opens the UI in an Edge app window by
default; toggle "Open UI in Edge app window" in the tray menu to switch between
the app window and the default browser. The launcher state, including recent
projects and this preference, is stored in `%APPDATA%\DecisionForge\launcher.yml`.

### Try AI with OpenRouter's free models

To test the AI features without a paid subscription, create an OpenRouter API
key and configure it in Settings → User: choose
**OpenRouter**, save the key, and enable AI for the project. No payment method
is required for the free models.

Expand **Advanced** and set the chat, ADR summary, and search models to
`openrouter/free`. This router selects an available free model that supports the
request's capabilities. Free models have low limits, can be unavailable, and
change frequently. See OpenRouter's [Free Models Router
documentation](https://openrouter.ai/docs/guides/routing/routers/free-router)
and [free-model rate limits](https://openrouter.ai/docs/api-reference/limits#rate-limits)
for the current rules and restrictions. Keep only free models configured; adding
a paid fallback can incur charges.

For embeddings, do not use `openrouter/free`. Embedding caches are keyed to the
model ID and vectors from different models are incompatible, so pick one fixed
embedding model and keep it. The stable default is
`openai/text-embedding-3-small` (requires OpenRouter credits). If you have no
credits, the catalog may offer free embedding variants, but they are not a
long-term stable choice and switching models requires rebuilding embeddings.

### Try AI locally with Ollama

For fully local, keyless AI, install [Ollama](https://ollama.com/) and pull a
small chat model plus an embedding model:

```bash
ollama pull llama3.2:1b
ollama pull nomic-embed-text
```

In Settings → AI, choose **Ollama**, enable AI, and save. The defaults match
those two models, and the model pickers come from the local catalog. No API key
is needed; connection tests check that the local server answers and that the
selected chat model completes a tiny prompt. The **Base URL** field overrides
`http://localhost:11434` when Ollama runs on another port or host; leaving it
empty uses `OLLAMA_HOST` or the local default. Chat requests use a 16384-token
Ollama context by default (`OLLAMA_CONTEXT_LENGTH` overrides it) because Ollama's
4096 default truncates the assistant prompt and tools. On a CPU-only machine the
first reply can take minutes while that prompt is processed; later turns reuse
the prompt cache.

For other local or hosted OpenAI-compatible servers (LM Studio, vLLM, llama.cpp,
gateways), choose **OpenAI-compatible API**, enter the API root including any
path prefix (for example `http://localhost:1234/v1`), optionally save an API key,
and pick models from the `/v1/models` catalog.

## CLI commands

The rest of the CLI covers the common local workflows:

```text
dfcli adr create              # create an ADR from a template in $EDITOR
dfcli adr list                # list ADRs with status, date, and title
dfcli adr view <id>           # render one ADR
dfcli adr search "query"      # keyword search; add --semantic for AI search
dfcli ai ask "question"       # semantic answer in the terminal
dfcli adr lint                # validate links, metadata, and schema
dfcli adr label apply --all   # assign labels from the project taxonomy
dfcli ai status               # inspect AI configuration and sidecar coverage
dfcli ai refresh              # refresh disposable summary/embedding caches
dfcli cleanup                 # inspect and remove derived local state
dfcli licenses                # print the embedded third-party license notices (also shown in the web UI About dialog)
dfcli llms generate           # write docs/adr/llms.txt for agent navigation
dfcli llms check              # verify the generated llms.txt is current
dfcli export site --out public/adr  # publish a static ADR site
```

Run `dfcli --help` or see the project page for the full feature overview.

## Development

Requirements: Go (see [`go.mod`](go.mod)), Node.js, and npm.

Build from source with:

```bash
npm run init          # install dependencies and build everything (produces ./dfcli)
```

See [`CONTRIBUTING.md`](CONTRIBUTING.md) for setup, checks, and release steps, and
[`AGENTS.md`](AGENTS.md) for repository conventions.

### Technology

- **CLI and local service:** Go, with a JSON API and ETag-based optimistic locking.
- **Web UI:** Angular with signals and Angular Material, embedded in `dfcli`.
- **Storage:** Markdown files in Git plus disposable local cache sidecars; no database.
- **AI:** Provider-agnostic agent loop with reviewable edits and an undo journal.
- **Search:** Keyword search plus optional whole-document semantic retrieval.

### Project layout

```text
decision-forge/
├── apps/
│   ├── cli/          # Go CLI and local HTTP service (embeds the built web UI)
│   ├── launcher/     # Windows tray launcher
│   ├── web-ui/       # Angular web UI
│   └── e2e/          # Playwright E2E suite and demo harness
├── pkg/              # Shared Go packages
│   ├── adr/          # Pure ADR domain: model, validation, lint, references, and change-set types
│   ├── adrstore/     # Filesystem storage: ADR repository, attachments, fixer, and diagnostics
│   ├── app/          # Application-layer ADR use cases shared by the HTTP API and AI tools
│   └── ...           # API contract, AI, RAG, export, config, and fsutil packages
├── docs/             # ADR corpus, assets, and demo docs
├── tools/            # Build, codegen, and release tooling
└── tools.go          # Pinned Go tool dependencies
```

### npm scripts

```bash
npm run init        # install dependencies and build everything
npm run dev         # backend watcher + Angular dev server with HMR
npm run build       # spec generation → web UI build → stripped CLI build
npm run build:debug # same, but ./dfcli-debug keeps symbols and Swagger UI
npm run lint        # web UI/E2E lint plus Go lint and ADR lint
npm run test        # web UI, Go, and E2E tests
npm run check       # full gate: codegen, lint, ADR lint, and all tests
```

## Links

- [Project page, screenshots & demo](https://romankreisel.github.io/decision-forge/)
- [Decision records](docs/adr/)
- [Published ADR site (static export)](https://romankreisel.github.io/decision-forge/adr/index.html)
- [Unit-test coverage](https://romankreisel.github.io/decision-forge/coverage/)
- [Contributing](CONTRIBUTING.md)
- [Security](SECURITY.md)
- [License (MIT)](LICENSE.txt)
