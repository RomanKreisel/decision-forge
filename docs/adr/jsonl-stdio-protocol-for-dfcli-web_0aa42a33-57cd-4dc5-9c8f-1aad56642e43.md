---
id: 0aa42a33-57cd-4dc5-9c8f-1aad56642e43
status: accepted
supersededBy: ""
date: 2026-11-15
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |
  Introduced with the launcher protocol work. The Windows launcher previously parsed human stdout text; this record makes the session control channel a versioned integration contract between the CLI, the launcher, and the SPA's shutdown lifecycle.
labels:
  - Technology
  - UX
  - Security
---

# JSONL Stdio Protocol for `dfcli web`

## Context

The Windows tray launcher starts a hidden `dfcli.exe web` child and needs three things from it: the ephemeral URL, a fresh single-use bootstrap link per click, and a way to stop the session gracefully. It originally learned the URL by scanning stdout for the `Web UI at …` banner, minted a link by writing a blank line and parsing the `New access link:` pair, and stopped the child with `Q`.

That text contract is brittle. Any banner wording change, an extra blank line, or a lifecycle diagnostic interleaved with the banner can break the launcher without breaking the CLI's human users, so the failure is silent and delayed. The text channel also cannot carry structured state that the launcher already needs: the bound port, the session count, the replacement token after a bootstrap exchange, or the reason a session is stopping. The SPA already receives a structured `shutdown` event over SSE; the launcher had no equivalent.

Two constraints shape the replacement. First, the launcher and `dfcli` ship as siblings in the same directory, so a shared protocol version is acceptable. Second, `dfcli web` remains a human-facing terminal command: its banner and `Q`/ENTER contract must keep working unchanged for terminal and E2E use.

## Decision

`dfcli web` gains a web-only `--stdio=human|jsonl` flag, default `human`. `human` is byte-for-byte today's behavior. `jsonl` turns the session control channel into newline-delimited, compact JSON:

- **stdout is the machine channel.** It carries only protocol events, one compact JSON object per line. The human banner is not printed. A consumer must read stdout only; merging stderr (`2>&1`) or reading the child through a pty combines the diagnostic stream and breaks the protocol parser.
- **stderr stays the diagnostic channel.** Lifecycle logs, browser warnings, and graceful-shutdown messages remain human-readable there, in both modes.
- **Events.** `ready` (`v`, `port`, `url`, `docs`, `token`, `link`, `sessions`), `token.minted`, `token.consumed`, `shutdown` (`reason`), `exit` (`code`), and `log` (`lvl`, `msg`). `ready` is the startup log event and the version handshake. `shutdown` is written before the SSE broadcast and the HTTP drain; `exit` is written after the drain.
- **Commands.** `{"t":"open"}` mints a fresh single-use link and answers with `token.minted`; `{"t":"shutdown","reason":"…"}` requests a graceful stop. Unknown and malformed lines produce a `log` warning and the server keeps serving. EOF keeps serving.
- **One shared package.** `pkg/webprotocol` owns the event and command types, the protocol version, the compact writer, and the command parser. The CLI and the launcher import it; neither duplicates the schema.
- **Launcher.** It always spawns `dfcli.exe web --stdio=jsonl --no-browser`, decodes stdout as JSONL, and becomes the sole browser opener. The first tab opens from `ready` (the startup token is still live because the CLI did not open it); later clicks send `open` and use the minted link. `token.consumed` stores the replacement link without offering it to a waiting click. A `ready.v` other than `1` is logged and kills the child so the existing early-exit log tail surfaces the mismatch.
- **Frontend.** The SPA keeps the passive `shutdown` banner it already shows from the SSE event. If the stream drops without that event and a short session-probe retry cannot reach the server, the SPA treats it as the same stopped-server condition and shows the same banner. While the banner is shown, the app shell is `inert` so no control remains actionable; the banner stays outside that subtree and remains visible and announced. This decision adds no dialog, no `window.close()`, and no new i18n key.

The protocol version is `1`. It is a local, loopback-only channel; tokens are short-lived local secrets that already appear in the human banner and the per-session launcher log.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Versioned JSONL on stdin/stdout (chosen) | Structured, testable, no new transport; reuses the process pipes the launcher already owns | Both binaries must ship together; stdout can no longer be read as text in jsonl mode |
| Keep parsing the human banner | No CLI change | Brittle to wording and interleaved diagnostics; no session count, replacement token, or shutdown reason |
| Local Unix socket or Windows named pipe | A separate channel that cannot be confused with logs | Per-platform plumbing; another lifetime and permission surface to secure |
| gRPC or HTTP control endpoint | Strong schema and tooling | Heavy dependency for three commands; needs its own auth decision on loopback |
| Environment file or temp file with port/token | Trivial | Polling, staleness, and cleanup; no event stream; secrets written to disk |
| A `status` query command | Reconnect support | The launcher owns the child and sees every event; unused surface today |

## Consequences

### Positive

- The launcher no longer depends on human wording; banner changes cannot break it, and protocol changes are caught by the `v` handshake.
- The launcher sees the port, session count, token lifecycle, shutdown reason, and exit code as data instead of parsing around them.
- `pkg/webprotocol` gives the CLI and launcher one schema and one set of unit tests for exact compact JSON, command parsing, and concurrent writes.
- Terminal users, headless scripts, air, and the E2E harness keep the exact human behavior they had.
- Starting a session now opens one browser tab from `ready`, removing the double-tab and token-rotation race of the old blank-line flow.

### Negative

- The launcher and `dfcli` must be upgraded together. A mixed install fails loudly (unknown flag, or a protocol-version log line and a dead child) rather than silently falling back to text parsing.
- In jsonl mode stdout is no longer human-readable; a person who passes the flag deliberately sees JSONL and must read stderr for diagnostics.
- Bootstrap tokens appear in the protocol stream, as they already did in the human banner and the per-session log. Access still requires the local pipe.

### Neutral

- The laundry list of events and commands is deliberately small; `status`, streaming chat events, and JSON output for other CLI commands are out of scope.
- The SSE `shutdown` event and the SPA banner are unchanged; only a stable `data-testid` was added for the E2E assertion.

## Relations

- [CLI Offers the Local Service](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) — the `web` command surface this extends with `--stdio`.
- [Ephemeral Web UI Sessions and Windows Desktop Launch](ephemeral-web-ui-sessions-and-windows-desktop-launch_8a81ae74-fa0d-459b-a5cb-c000db91cf21.md) — the launcher ownership model this protocol serves.
- [Local Access Protection with a Bootstrap Token and Session Cookie](local-access-protection-with-a-bootstrap-token-and-session-cookie_312e5f9d-d5b9-47e0-99c6-faff21926268.md) — the token model the protocol reports without changing.
- [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md) — why the protocol types live in one shared package.