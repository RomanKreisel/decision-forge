# DecisionForge

**Architecture decisions, documented where they belong — and kept usable.**

**[Project page, screenshots & demo →](https://romankreisel.github.io/decision-forge/)**

DecisionForge is a local-first workspace for Architecture Decision Records (ADRs).
Records stay in your repository as plain Markdown files with YAML frontmatter,
versioned by Git. A single Go binary (`dfcli`) and an embedded Angular web UI add
search, validation, a reviewable AI assistant, and static/print export without a
database or hosted service.

## Status

Pre-1.0 and under active development. All project decisions are recorded in
[`docs/adr/`](docs/adr/).

## Install

Prebuilt binaries are published on [GitHub Releases](https://github.com/RomanKreisel/decision-forge/releases/latest).

### Windows x64

Windows 10/11 x64 builds are available from
[GitHub Releases](https://github.com/RomanKreisel/decision-forge/releases):

- `decision-forge-<version>-windows-x64-setup.exe` installs DecisionForge and
  `dfcli` for the current user (no administrator prompt), adds a Start Menu
  shortcut, and optionally adds `dfcli` to your `PATH`.
- `decision-forge-<version>-windows-x64.zip` is the portable archive
  (`dfcli.exe` and `DecisionForge.exe`).

```powershell
winget install --id RomanKreisel.DecisionForge -e
```

### Linux and macOS

| Platform | Archive |
| --- | --- |
| Linux x64 | `decision-forge-<version>-linux-x64.tar.gz` |
| macOS x64 | `decision-forge-<version>-macos-x64.tar.gz` |
| macOS arm64 | `decision-forge-<version>-macos-arm64.tar.gz` |

Extract the archive, put `dfcli` on your `PATH` (`chmod +x dfcli`), and verify the download against the release's `SHA256SUMS`. Then run `dfcli init` in your project and `dfcli web` to open the local UI.

The release binaries are currently unsigned: Windows SmartScreen may warn when the installer is downloaded directly from a browser, and macOS may require allowing the downloaded binary in System Settings.

## Build from source

Requirements: Go (see [`go.mod`](go.mod)), Node.js, and npm.

```bash
npm run init          # install dependencies and build everything
./dfcli init          # create the project config, template, and ADR directory
./dfcli web           # open the local web UI
```

The CLI covers the common local workflows:

```bash
dfcli adr create              # create an ADR from a template in $EDITOR
dfcli adr list                # list ADRs with status, date, and title
dfcli adr view <id>           # render one ADR
dfcli adr search "query"      # keyword search; add --semantic for AI search
dfcli ai ask "question"       # semantic answer in the terminal
dfcli adr lint                # validate links, metadata, and schema
dfcli ai refresh              # refresh disposable summary/embedding caches
dfcli export site --out public/adr  # publish a static ADR site
```

Run `./dfcli --help` or see the project page for the full feature overview.

## Technology

- **CLI and local service:** Go, with a JSON API and ETag-based optimistic locking.
- **Web UI:** Angular with signals and Angular Material, embedded in `dfcli`.
- **Storage:** Markdown files in Git plus disposable local cache sidecars; no database.
- **AI:** Provider-agnostic agent loop with reviewable edits and an undo journal.
- **Search:** Keyword search plus optional whole-document semantic retrieval.

## Project layout

```text
decision-forge/
├── apps/
│   ├── cli/          # Go CLI and local HTTP service (embeds the built web UI)
│   ├── launcher/     # Windows tray launcher
│   ├── web-ui/       # Angular web UI
│   └── e2e/          # Playwright E2E suite and demo harness
├── pkg/              # Shared Go domain, API, AI, RAG, export, and config packages
├── docs/             # ADR corpus, assets, and demo docs
├── tools/            # Build, codegen, and release tooling
└── tools.go          # Pinned Go tool dependencies
```

## Development

```bash
npm run init        # install dependencies and build everything
npm run dev         # backend watcher + Angular dev server with HMR
npm run build       # spec generation → web UI build → CLI build
npm run lint        # web UI/E2E lint plus Go lint and ADR lint
npm run test        # web UI, Go, and E2E tests
npm run check       # full gate: codegen, lint, ADR lint, and all tests
```

See [`CONTRIBUTING.md`](CONTRIBUTING.md) for setup, checks, and release steps, and
[`AGENTS.md`](AGENTS.md) for repository conventions.

## Links

- [Project page, screenshots & demo](https://romankreisel.github.io/decision-forge/)
- [Decision records](docs/adr/)
- [Published ADR site (static export)](https://romankreisel.github.io/decision-forge/adr/index.html)
- [Contributing](CONTRIBUTING.md)
- [Security](SECURITY.md)
- [License (MIT)](LICENSE.txt)
