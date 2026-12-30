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
  This record came with the web session lifecycle work. The CLI keeps its existing surface and platform independence. The Windows-only parts live in a companion launcher and build-time resources, not in the CLI.
labels:
  - Technology
  - UX
  - Product
---

# Temporary Web UI Sessions and Windows Desktop Launch

## Context

`dfcli web` started the local service and blocked until interrupted. That is right for terminal use and scripting. The common flow is different, though. The user starts the server, works in the browser, and forgets to stop the process. The leftover server holds a port and keeps a console window open. It stops only when the machine does. On Windows, the binary also had no icon or version metadata. A console window flashed for what is really a double-click launch.

Three needs shape the decision:

* **The browser is the primary surface.** The session outlives individual tabs. The user stops the server on purpose, not by closing a tab.
* **The CLI must stay platform-independent.** Headless runs over SSH, air's live-reload server, and the E2E harness all need the blocking behavior.
* **Windows packaging must not fork the product.** Icon, version information, and a tray launch are distribution concerns, not CLI behavior.

## Decision

### `dfcli web` serves until stopped

* **Ephemeral port.** `--port 0` is the default. The OS assigns a free port, and the chosen port is printed. If an explicitly passed port is occupied, startup fails with an error. There is no silent retry on a random port, because a fixed port shows intent.
* **Lifetime.** The server runs until `Q` on stdin, Ctrl+C/SIGTERM, a lifecycle shutdown request, or a fatal error. It does **not** stop when the last browser tab closes. It also has no startup window. A server that shuts itself down while a tab is open, or before the user opens one, is a defect, not a feature. There is no auto-close grace timer, no last-activity fallback, and no startup timeout. `--keep-alive`, `--auto-close-grace`, and `--auto-close-startup-timeout` do not exist.
* Successful authenticated session probes are still logged with the current SSE subscriber count. This shows the cadence of the SPA fallback probe and the health of the event stream in the per-session launcher log. Rejected protected requests are also logged, at most one line per 10s. A browser whose session cookie never arrives then leaves a trace instead of silence.
* **No stale SPA bootstrapping.** The embedded UI is served with explicit cache headers. `index.html` and any unhashed asset (e.g. `favicon.ico`) use `Cache-Control: no-store`. Content-hashed assets use `public, max-age=31536000, immutable`. `/assets/settings.json` uses `no-store`. Without these headers, a browser could reuse a cached app shell from an earlier session. Chromium-based browsers share one HTTP-cache partition across all per-session `127.0.0.1` origins, because the cache key ignores the port. So a new session served by a **newer** binary could still boot the **old** bundle. That would silently defeat SPA-side fixes.
* **`--no-browser` and `--open-docs` are independent choices.** `--open-docs` opens the API docs page in an additional browser tab, then opens the web UI, so the UI keeps focus. `--no-browser` suppresses both browser launches and does not change the server's lifetime. Release builds serve a minimal docs page linking `/api/openapi.json`; the interactive Swagger UI is embedded only in debug builds (`-tags dfdebug`).
* **No keepalive events.** The lifecycle SSE stream sends only the initial `session-count`, later `session-count` changes, and `shutdown`. A periodic write per open tab would exist only to let a failed write detect a crashed browser. Nothing needs that. A closed tab already ends the handler through its request context, and the deferred unsubscribe updates the subscriber count. `session-count` means authenticated sessions, not connected tabs.
* **Lifecycle diagnostics.** The manager logs SSE subscriber connect/disconnect counts and rejected bootstrap tokens to stderr. The launcher captures stderr in the per-session log file, so event-stream problems can be diagnosed from the log alone.

Shutdown goes through the graceful path regardless of whether it came from `Q`, a signal, or a lifecycle request.

### Windows: resources and a GUI-subsystem launcher

* **Resources.** The Windows launcher carries an embedded multi-size icon, a version-information block, and an application manifest. `dfcli.exe` carries the version block and manifest but deliberately no icon. It is a console tool with no window to represent. Identical icons on both binaries would also make them hard to tell apart in Explorer. The single version source is the repository-root `version.json`. The resource `.syso` files are generated during `npm run build`. They come from committed winres templates plus per-size PNGs derived from the SPA logo. They are cached under `.cache/winres`, keyed by a hash of icon, version, and templates. They are never committed.
* **Launcher.** A second binary, `DecisionForge.exe`, is built with `-H=windowsgui` (no console window). It lives in the tray with a context menu. The menu has running sessions, "Close all sessions" (only while sessions run), recent projects, "Open project…", "Init new project…", the UI-mode toggle when Edge is installed, and "Quit". The launcher starts the hidden child `dfcli.exe web --stdio=jsonl --no-browser`. Port 0, an ephemeral port, is the dfcli default. The chosen directory is the working directory. The launcher pipes the child's stdout/stderr into `%LOCALAPPDATA%\DecisionForge\logs\desktop-<timestamp>-<id>.log`. There is one file per session, since sessions run at the same time. The launcher shows a message box when a child exits non-zero within two seconds without a shutdown request. A single-instance named mutex (`Local\DecisionForge.Launcher`) makes a second double-click open the existing tray menu instead of starting a second icon. Windows hides new tray icons in the overflow area by default and provides no API to pin them. So the first launch shows a `Shell_NotifyIconW` balloon (`NIF_INFO`). It says the launcher is running in the system tray and that clicking opens a project. `NIN_BALLOONUSERCLICK` opens the tray menu. The balloon outcome is recorded in `launcher.log`. When no recent projects exist, the launcher also opens the tray menu immediately on launch. That gives visible feedback even if notifications are disabled or suppressed. A second launch already opens the menu and does not show the balloon.
* **UI mode.** The launcher stores per-user state in `%APPDATA%\DecisionForge\launcher.yml` (`recents` and `ui_mode`). `ui_mode` is `browser` or `edge-app`; when omitted or invalid it defaults to the Edge app window when Chromium Edge (`msedge.exe`, found through App Paths or the standard install paths) is installed, and to the default browser otherwise. An explicit `edge-app` preference also falls back to the browser when Edge is missing. The tray menu shows one checkable item, "Open UI in Edge app window", only while Edge is detected; toggling it persists the preference for the next open. Edge app windows run `msedge.exe --app=<link>` (with first-run and default-browser prompts suppressed) using the user's normal Edge profile, without a separate profile directory. They behave like browser tabs: closing one does not stop the session, and a launch error falls back to the default browser. Older launchers stored recents alone in `launcher.json`; that file is read once when `launcher.yml` does not exist and is not written again.

The launcher owns session lifetimes. Each project directory (canonicalized and case-folded on Windows) gets at most one instance. Clicking a project that already runs opens a UI window (Edge app window or browser tab) on that instance instead of spawning a duplicate. The launcher starts the child with `--stdio=jsonl --no-browser`. From the `ready` event it learns the ephemeral port, both URLs, the startup link, and the session count. It is the only UI opener. The first UI window opens from `ready`, while the startup token is still live. Each later click sends `{"t":"open"}` and opens the `token.minted` link. After two seconds it falls back to the plain URL. `token.consumed` stores the replacement link but does not offer it to a waiting click. The protocol is the contract, not the banner text. See [JSONL Stdio Protocol for `dfcli web`](jsonl-stdio-protocol-for-dfcli-web_0aa42a33-57cd-4dc5-9c8f-1aad56642e43.md). `dfcli web` does not stop itself, so UI windows and browser tabs come and go without touching the session. "Close all sessions" and Quit are the only shutdown paths. They send `{"t":"shutdown","reason":"launcher"}`, wait up to three seconds, then kill any leftover child. A Job Object with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` is the crash safeguard: if the launcher is killed, Windows terminates the orphaned children. The launcher stays in the tray after the last session ends and exits only via Quit.

* **Tray responsiveness is part of the launcher contract.** A tray icon that ignores clicks is worse than no icon, because the user cannot reach Quit. Windows delivers tray notifications to the thread that owns the window. So the launcher pins its STA apartment, window, tray icon, and message loop to one OS thread (`runtime.LockOSThread`). It keeps blocking shell work (`ShellExecuteW`, a bounded `dfcli init`) off that thread. A background watchdog probes the loop and records a goroutine dump in the launcher log. A second launch probes the running instance first. A responsive instance opens its tray menu. An unresponsive one is reported to the user, who may restart it. A restart also stops its sessions. The new process then takes over the single-instance mutex.
* **No fork.** The launcher is packaging only. It has no server logic, no cgo, and no UI framework. The tray and dialogs are plain Win32 calls via `golang.org/x/sys`. The bootstrap token appears only in the child's own stdout (the log file). The launcher never displays it. The launcher does not exist on Linux and macOS. The CLI commands behave the same everywhere.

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
* With Chromium Edge installed, Windows users get a standalone app window without bundling a webview or an extra runtime; the default browser remains the fallback.
* The CLI stays identical in behavior across platforms.

### Negative

* A forgotten terminal server keeps its port until the user stops it. The launcher's "Close all sessions" covers the tray workflow.
* The launcher duplicates a small amount of Win32 plumbing. It must stay buildable, but unit tests cannot exercise it.
* The resource generation adds a cache-aware build step to `npm run build`.

### Neutral

* The SPA still keeps the lifecycle event stream and its fallback probe. They now only report session count and keep the session from expiring.
* The launcher state file (`%APPDATA%\DecisionForge\launcher.yml`) is best-effort. Write failures are ignored rather than fatal; the old `launcher.json` is read only for a one-time recents migration.

## Relations

* [CLI Offers the Local Service](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) — the command surface this builds on.
* [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md) — the one-binary model the launcher extends for Windows packaging.
* [Local Access Protection with a Bootstrap Token and Session Cookie](local-access-protection-with-a-bootstrap-token-and-session-cookie_312e5f9d-d5b9-47e0-99c6-faff21926268.md) — the bootstrap link the session reopens.
* [JSONL Stdio Protocol for `dfcli web`](jsonl-stdio-protocol-for-dfcli-web_0aa42a33-57cd-4dc5-9c8f-1aad56642e43.md) — the launcher's versioned control channel.
* [Single-Project, Local-First Workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md) — the directory the launcher selects.
