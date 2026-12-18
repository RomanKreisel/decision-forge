---
id: 8a81ae74-fa0d-459b-a5cb-c000db91cf21
status: accepted
supersededBy: ""
date: 2026-11-14
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |-
  Introduced with the web session lifecycle work. The CLI keeps its existing surface and platform-independence; the Windows-only differentiation lives in a companion launcher and build-time resources, not in the CLI.
labels:
  - Technology
  - UX
  - Product
---

# Ephemeral Web UI Sessions and Windows Desktop Launch

## Context

`dfcli web` started the local service and blocked until interrupted. For the terminal-and-scripting use case that is right, but the common flow is different: the user starts the server, works in the browser, and forgets to stop the process. The leftover server holds a port, keeps a console window around, and dies only when the machine does. Meanwhile on Windows the binary carries no icon or version metadata, and a console window flashes for what is really a double-click launch.

Three forces shape the decision:

* **The browser is the primary surface.** The session outlives individual tabs: the user stops the server deliberately, not by closing a tab.
* **The CLI must stay platform-independent.** Headless runs over SSH, air's live-reload server, and the E2E harness all need the blocking behavior.
* **Windows packaging must not fork the product.** Icon, version information, and a tray launch are distribution concerns, not CLI behavior.

## Decision

### `dfcli web` serves until stopped

* **Ephemeral port.** `--port 0` is the default: the OS assigns a free port and the chosen port is printed. An explicitly passed port that is occupied is a startup error — no silent retry on a random port, because a fixed port expresses intent.
* **Lifetime.** The server runs until `Q` on stdin, Ctrl+C/SIGTERM, a lifecycle shutdown request, or a fatal error. It does **not** stop when the last browser tab closes and it has no startup window: a server that shuts itself down while a tab is open — or before the user has opened one — is a defect, not a feature. There is no auto-close grace timer, no last-activity fallback, and no startup timeout; `--keep-alive`, `--auto-close-grace`, and `--auto-close-startup-timeout` do not exist.
* Successful authenticated session probes are still logged with the current SSE subscriber count, so the SPA fallback probe's cadence and the event stream's health are visible in the per-session launcher log; rejected protected requests are logged (rate-limited to one line per 10s) so a browser whose session cookie never arrives leaves a trace instead of silence.
* **No stale SPA bootstrapping.** The embedded UI is served with explicit cache headers: `index.html` (and any unhashed asset, e.g. `favicon.ico`) is `Cache-Control: no-store`, while content-hashed assets are `public, max-age=31536000, immutable`, and `/assets/settings.json` is `no-store`. Without this, a browser could reuse a cached app shell from an earlier session: Chromium-based browsers share one HTTP-cache partition across all per-session `127.0.0.1` origins (the cache key ignores the port), so a new session served by a **newer** binary could still boot the **old** bundle — silently defeating SPA-side fixes.
* **`--no-browser` and `--open-docs` are independent choices.** `--open-docs` opens the Swagger UI in an additional browser tab and then the web UI, so the UI keeps focus. `--no-browser` suppresses both browser launches and does not change the server's lifetime.
* **No keepalive events.** The lifecycle SSE stream sends only the initial `session-count`, later `session-count` changes, and `shutdown`. A periodic write per open tab would exist only so that a failed write could detect a crashed browser, which nothing needs: a closed tab already ends the handler through its request context, and the deferred unsubscribe updates the subscriber count. `session-count` means authenticated sessions, not connected tabs.
* **Lifecycle diagnostics.** The manager logs SSE subscriber connect/disconnect counts and rejected bootstrap tokens to stderr, which the launcher captures in the per-session log file, so event-stream problems are diagnosable from the log alone.

Shutdown goes through the graceful path regardless of whether it came from `Q`, a signal, or a lifecycle request.

### Windows: resources and a GUI-subsystem launcher

* **Resources.** The Windows launcher carries an embedded multi-size icon, a version-information block, and an application manifest. `dfcli.exe` carries the version block and manifest but deliberately no icon: it is a console tool with no window to represent, and identical icons on both binaries would make them indistinguishable in Explorer. The single version source is the repository-root `version.json`. The resource `.syso` files are generated during `npm run build` from committed winres templates plus per-size PNGs derived from the SPA logo, cached under `.cache/winres` keyed by a hash of icon, version, and templates. They are never committed.
* **Launcher.** A second binary, `DecisionForge.exe`, is built with `-H=windowsgui` (no console window). It lives in the tray with a context menu: running sessions, "Close all sessions" (only while sessions run), recent projects, "Open project…", "Init new project…", "Quit". It starts the hidden child `dfcli.exe web --stdio=jsonl --no-browser` (port 0/ephemeral is the dfcli default) with the chosen directory as the working directory, pipes the child's stdout/stderr into `%LOCALAPPDATA%\DecisionForge\logs\desktop-<timestamp>-<id>.log` (one file per session, since sessions run concurrently), and shows a message box when a child exits non-zero within two seconds without a shutdown request. A single-instance named mutex (`Local\DecisionForge.Launcher`) makes a second double-click open the existing tray menu instead of starting a second icon. Because Windows hides new tray icons in the overflow area by default and provides no API to pin them, an explicit first-instance launch shows a `Shell_NotifyIconW` balloon (`NIF_INFO`): it says the launcher is running in the system tray and that clicking opens a project. `NIN_BALLOONUSERCLICK` opens the tray menu, and the balloon outcome is recorded in `launcher.log`. When no recent projects exist the launcher also opens the tray menu immediately on launch, so there is visible feedback even if notifications are disabled or suppressed; a second launch already opens the menu and does not show the balloon.

The launcher owns session lifetimes. Each project directory (canonicalized, case-folded on Windows) gets at most one instance; clicking a project that already runs opens a browser tab on that instance instead of spawning a duplicate. The launcher starts the child with `--stdio=jsonl --no-browser` and learns the ephemeral port, both URLs, the startup link, and the session count from the `ready` event. It is the sole browser opener: the first tab opens from `ready` (the startup token is still live), and each later click sends `{"t":"open"}` and opens the `token.minted` link, falling back to the plain URL after two seconds. `token.consumed` stores the replacement link without offering it to a waiting click. The protocol, not the banner text, is the contract; see [JSONL Stdio Protocol for `dfcli web`](jsonl-stdio-protocol-for-dfcli-web_0aa42a33-57cd-4dc5-9c8f-1aad56642e43.md). Because `dfcli web` does not self-terminate, browser tabs come and go without touching the session; "Close all sessions" and Quit are the only shutdown paths. They send `{"t":"shutdown","reason":"launcher"}`, wait up to three seconds, then kill any straggler. A Job Object with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` is the crash backstop: if the launcher is killed, Windows terminates the orphaned children. The launcher stays resident in the tray after the last session ends and exits only via Quit.

* **Tray responsiveness is part of the launcher contract.** A tray icon that ignores clicks is worse than no icon: the user cannot reach Quit. Windows delivers tray notifications to the thread that owns the window, so the launcher pins its STA apartment, window, tray icon, and message loop to one OS thread (`runtime.LockOSThread`) and keeps blocking shell work (`ShellExecuteW`, a bounded `dfcli init`) off that thread. A background watchdog probes the loop and records a goroutine dump in the launcher log. A second launch probes the running instance first: a responsive instance opens its tray menu, an unresponsive one is reported to the user, who may restart it (which also stops its sessions); the new process then takes over the single-instance mutex.
* **No fork.** The launcher is packaging only: no server logic, no cgo, no UI framework — the tray and dialogs are plain Win32 calls via `golang.org/x/sys`. The bootstrap token appears only in the child's own stdout (the log file); the launcher never displays it. On Linux and macOS the launcher does not exist, and the CLI commands behave identically everywhere.

## Alternatives Considered

| Alternative                                                | Pros                                                                                         | Cons                                                                                                   |
| ---------------------------------------------------------- | -------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------ |
| Serve until stopped (chosen)                               | Simple, predictable lifetime; open tabs are never killed; headless runs need no special flag | The user must stop a forgotten server                                                                  |
| Session mode by default, `--keep-alive` opt-out            | Zero orphans on tab close                                                                    | Killed open tabs whenever the stream lagged; headless scripts needed `--keep-alive`                    |
| Auto-close on browser `beforeunload` only                  | Immediate                                                                                    | Unreliable: tab crash, browser kill, and OS shutdown never fire it                                     |
| Second version file for Windows resources                  | Simple                                                                                       | Two sources of truth for the version                                                                   |
| Electron/Tauri shell for the tray launcher                 | Rich UI                                                                                      | Heavy runtime or toolchain; contradicts the single-static-binary story                                 |
| Tray logic inside `dfcli` behind a Windows flag            | One binary                                                                                   | Console subsystem and GUI subsystem cannot coexist in one binary; would fork CLI behavior per platform |

## Consequences

### Positive

* An open browser tab is never killed by a lifecycle timer, regardless of how its event stream behaves.
* Headless consumers (air, the E2E harness, SSH sessions) run without any shutdown-suppression flag.
* Windows users get a double-click launch with no console window, an Explorer icon, and version metadata in file properties.
* The CLI stays byte-for-byte identical across platforms in behavior.

### Negative

* A forgotten terminal server keeps its port until the user stops it; the launcher's "Close all sessions" covers the tray workflow.
* The launcher duplicates a small amount of Win32 plumbing that must be kept buildable but cannot be exercised by unit tests.
* The resource generation adds a cache-aware build step to `npm run build`.

### Neutral

* The SPA still keeps the lifecycle event stream and its fallback probe, which now only report session count and keep the session from expiring.
* The recents file (`%APPDATA%\DecisionForge\launcher.json`) is best-effort: write failures are ignored rather than fatal.

## Relations

* [CLI Offers the Local Service](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) — the command surface this builds on.
* [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md) — the one-binary model the launcher extends for Windows packaging.
* [Local Access Protection with a Bootstrap Token and Session Cookie](local-access-protection-with-a-bootstrap-token-and-session-cookie_312e5f9d-d5b9-47e0-99c6-faff21926268.md) — the bootstrap link the session reopens.
* [JSONL Stdio Protocol for `dfcli web`](jsonl-stdio-protocol-for-dfcli-web_0aa42a33-57cd-4dc5-9c8f-1aad56642e43.md) — the launcher's versioned control channel.
* [Single-Project, Local-First Workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md) — the directory the launcher selects.
