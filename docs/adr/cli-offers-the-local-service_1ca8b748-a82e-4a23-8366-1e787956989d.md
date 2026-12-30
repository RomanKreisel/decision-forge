---
id: 1ca8b748-a82e-4a23-8366-1e787956989d
status: accepted
supersededBy: ""
date: 2026-06-12
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Technology
  - Data
  - Security
---

# CLI Offers the Local Service

## Context

The first CLI had create, edit, and lint commands next to a web UI. The docs described the local server as one of several possible front ends. The browser is the better editing surface. It renders Markdown, resolves `adr://` links, previews attachments, and shows an AI diff. A terminal editor cannot do those things.

The CLI is also the entry point that makes the product installable and scriptable, and usable over SSH. Its create and edit commands are a thin wrapper around the same domain operations the service calls. `adr create` reuses the project's ADR templates. Keeping these commands costs one command layer, not a second implementation.

## Decision

The CLI is a **bootstrap, service, and thin authoring surface**.

### Commands

| Command | Behavior |
|----------|----------|
| `dfcli init` | Creates `.decision-forge/config.yml`, the ADR directory with an `attachments/` subdirectory, a starter ADR, and the ignore entries for `.decision-forge/cache/`. Refuses to overwrite an existing workspace. |
| `dfcli web` | Starts the local service on loopback and opens the SPA at a URL containing the one-time bootstrap token in the fragment. The port is ephemeral by default; the server runs until `Q`, Ctrl+C/SIGTERM, or an error (no tab-based shutdown). `--stdio=jsonl` turns stdout into the versioned launcher protocol while stderr stays diagnostic. |
| `dfcli adr create` | Creates an ADR from a configured template and opens `$EDITOR`. The rendered result is validated before it is written. |
| `dfcli adr edit <uuid-prefix>` | Opens an existing ADR in `$EDITOR`, validates the result, and writes it through the same domain operations. It writes content in place and normalizes `adr://` links in that ADR to their stored relative form. It never renames the file or rewrites references in other ADRs; `adr lint --fix` owns filename renames and corpus-wide reference repair. |
| `dfcli adr list` | Lists ADRs with status, date, and title. Supports `--json` for scripts. Stable column order and exit codes. |
| `dfcli adr lint` | Runs the domain invariants and prints findings. Exits non-zero on errors and diagnostics; warnings fail only with `--strict`. `--fix` renames stale filenames and rewrites references before linting. Supports `--json`. |
| `dfcli adr view <uuid-prefix>` | Renders one ADR in the terminal, optionally with its AI preview. Read-only; `--raw` and `--format json` support scripting. |
| `dfcli adr search <query>` | Keyword search by default; `--semantic` uses the same retrieval, rerank, and answer pipeline as the SPA search answer card. |
| `dfcli ai status` | Prints provider, plan, key scope, key presence, and effective models without a network call. |
| `dfcli ai ask <question>` | Prints the SPA's grounded semantic answer followed by the ranked source ADRs. Every input is treated as a question. |
| `dfcli ai refresh` | Rebuilds disposable summary and embedding sidecars for headless and scripted workflows. |

- `adr create` and `adr edit` call the same domain operations as the API. They are a wrapper, not a second implementation.
- CLI AI is read-only. It registers no write tools, no diff/apply step, no undo journal, and no interview. `adr search --semantic` and `ai ask` reuse the SPA's semantic-search pipeline and its `ai_search_prompt` / `ai_search_answer_prompt`. They add no CLI agent and no new prompt text. `ai ask` always runs the answer stage for every input. `adr search --semantic` keeps the SPA's question-shaped gate.
- `adr view` is a read-only preview. The browser remains the only surface with rendered diagrams, attachments, inline `adr://` navigation, and AI diffs.
- The repository gate runs `adr lint --strict`. Warnings fail CI there, but a developer's plain `adr lint` stays advisory.
- `adr create` requires a template. The template list lives in the project configuration, and `--template` selects one non-interactively.
- The browser remains the primary authoring surface. Only it renders the preview, resolves `adr://` links, and shows lint findings and AI diffs live.
- CLI output, messages, and help text are **English only**. The CLI has no i18n layer.
- `web` prints the URL including the fragment key. In headless environments it prints the URL without attempting to open a browser.
- `--port 0` selects a free port and prints the chosen one.
- `--stdio=human` is the interactive default. `--stdio=jsonl` (web-only) makes stdout newline-delimited JSON events and stdin JSON commands for the Windows launcher. Human diagnostics stay on stderr. The protocol is versioned by its `ready` event. See [JSONL Stdio Protocol for `dfcli web`](jsonl-stdio-protocol-for-dfcli-web_0aa42a33-57cd-4dc5-9c8f-1aad56642e43.md).
- Errors go to stderr, data goes to stdout, and the exit code is meaningful.

### Request flow

The sequence diagram shows the browser displaying the SPA served by `dfcli web`. An action in the SPA reaches the local service, then shared domain operations, which read or write ADR files. The CLI authoring path is shown as a separate thread: it calls those same operations directly.

```mermaid
sequenceDiagram
    actor User
    participant CLI as dfcli
    participant Service as Local service
    participant Browser
    participant Domain as Domain ops
    participant Files as Project filesystem

    par
        Note over User,Files: WEB UI
        User->>CLI: Run dfcli web
        CLI->>Service: Start on loopback
        CLI->>Browser: Open invitation link
        Browser->>Service: GET /
        Service-->>Browser: Serve embedded SPA
        Browser-->>User: Display SPA
        Note over Browser,Service: SPA init
        Browser->>Service: POST /api/auth/bootstrap
        Service-->>Browser: Session cookie
        Browser->>Service: GET /api/auth/session, /api/ui-state, /api/config
        Service-->>Browser: Session status, preferences and config
        User->>Browser: Trigger ADR action
        Browser->>Service: HTTP request
        Service->>Domain: Call operation
        Domain->>Files: Read or write ADR files
        Files-->>Domain: File result
        Domain-->>Service: Operation result
        Service-->>Browser: HTTP response
        Browser-->>User: Show result
    and
        Note over User,Files: CLI AUTHORING
        User->>CLI: Run adr create or adr edit
        CLI->>Domain: Call same operation
        Domain->>Files: Read or write ADR files
        Files-->>Domain: File result
        Domain-->>CLI: Operation result
    end
```

### Why create and edit stay in the CLI

The template system exists and `adr create` uses it. Removing the command would leave the templates unused. `adr edit` opens the user's own editor. That is useful over SSH and for bulk edits, and it still runs the same validation and stored-form link normalization as the SPA. Neither command renders a preview or resolves `adr://` links inline, so the browser stays the better authoring surface. Still, the CLI path is complete enough to create a valid ADR without the browser.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Bootstrap, service, and thin authoring (chosen) | One domain path; template reuse; works over SSH and in scripts | Terminal path has no preview or inline link resolution |
| Bootstrap and serve only | Smaller surface; one authoring path | Drops a working workflow; templates become unused; terminal-only users cannot create an ADR |
| Full CLI CRUD | Complete without a browser | Duplicates validation, linking, attachments, and AI confirmation; two behaviors to keep consistent |
| TUI editor | No browser needed | Large UI effort; still cannot render attachments or diffs well |
| No CLI, desktop app only | Simpler distribution | Loses scriptability and the headless path; packaging per OS |
| Browser-only authoring | Best preview and lint experience | Unusable over SSH; the template system loses its consumer |

## Consequences

### Positive

- One set of domain operations means one set of invariants and one conflict model, whichever surface the user picks.
- The CLI stays small enough to test thoroughly.
- Scripts can use `adr list --json` and `adr lint --json` without scraping.
- `adr view`, `adr search`, and `ai ask` add quick inspection and semantic lookup without starting the browser. They reuse the SPA's search answer pipeline and prompts.
- `ai refresh` keeps the disposable summary and embedding caches maintainable in headless and scripted environments.
- `init` gives a deterministic, reviewable starting state.
- The template system has a real consumer again, so it is not speculative.

### Negative

- CLI authoring has no preview and no live lint. The user sees findings only after saving. The browser remains the recommended surface for substantial writing.
- The terminal preview cannot render Mermaid, attachments, or clickable `adr://` links, and it never shows an AI diff.
- `web` is a long-running process and needs signal handling.

### Neutral

- The CLI is English-only by decision. The SPA is localized.
- The URL fragment is printed to the terminal. It is a local, short-lived secret, not a durable credential.
- `adr edit` opens an external editor. The service does not coordinate with it beyond reading the file when the editor exits.

## Relations

- [Single-Project, Local-First Workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md) — the workspace `init` creates.
- [Local Access Protection with a Bootstrap Token and Session Cookie](local-access-protection-with-a-bootstrap-token-and-session-cookie_312e5f9d-d5b9-47e0-99c6-faff21926268.md) — the URL `web` prints.
- [Markdown Source with Live Preview](markdown-source-with-live-preview_def41877-6837-4d16-b345-efc909742307.md) — why the browser is the primary authoring surface.
- [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md) — the implementation shape.
- [Temporary Web UI Sessions and Windows Desktop Launch](temporary-web-ui-sessions-and-windows-desktop-launch_8a81ae74-fa0d-459b-a5cb-c000db91cf21.md) — the session lifecycle of `web`.
- [JSONL Stdio Protocol for `dfcli web`](jsonl-stdio-protocol-for-dfcli-web_0aa42a33-57cd-4dc5-9c8f-1aad56642e43.md) — the web-only machine channel selected by `--stdio=jsonl`.
- [AI as a Gated Capability](ai-as-a-gated-capability_a21aed8d-c67f-410e-b380-db6ef15442b1.md) — the CLI's read-only AI degrades to the non-AI baseline.
- [Own Agent Loop with an OpenAI-Compatible Client](own-agent-loop-with-an-openai-compatible-client_e64270c4-9dae-4fcd-a0a5-ce5ee816194d.md) — the web chat's agent; `ai ask` deliberately reuses the SPA semantic answer instead of adding a CLI loop.
- [Immediate Agent Writes with an App-Owned Undo Journal](immediate-agent-writes-with-an-app-owned-undo-journal_5211ac79-f8fc-40aa-8fdf-f81236d49dd4.md) — why the CLI registers no write tools.
- [Whole-Document Semantic Retrieval with an In-Memory Index](whole-document-semantic-retrieval-with-an-in-memory-index_7a8c8f45-d0e3-4ec0-bb6f-64aab5946658.md) — the retrieval shared by `adr search --semantic` and `ai ask`.
- [Secrets in the OS Keychain](secrets-in-the-os-keychain_208591fc-0ee5-4c2a-9552-707dacfc864f.md) — how CLI AI reads provider keys.
