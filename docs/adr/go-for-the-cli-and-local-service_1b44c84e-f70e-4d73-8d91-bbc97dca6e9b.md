---
id: 1b44c84e-f70e-4d73-8d91-bbc97dca6e9b
status: accepted
supersededBy: ""
date: 2026-05-16
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Technology
  - Operations
  - Product
---

# Go for the CLI and Local Service

## Context

The product is a single binary. It serves a CLI, a loopback HTTP API, and an embedded browser application. It must start quickly, cross-compile for Windows, macOS, and Linux, and install without a runtime.

Go already proved suitable in the first system. That system, however, grew into a multi-service layout with shared packages and a separate backend. This design does not inherit that structure. The only question here is which language the new code uses and how its runtime is shaped.

## Decision

Use **Go** (current stable) for the CLI and the local service.

- **One Go module** for the product. The CLI, the HTTP service, the domain, and the AI client are packages in that module, not separate services.
- **One binary** is the primary artifact. The built SPA is embedded with `go:embed`. On Windows, a second GUI-subsystem binary ships next to the CLI as a packaging artifact. This is a tray launcher built from the same module with `-H=windowsgui`. It holds no server logic. It only starts the CLI's `web` command as a hidden child process.
- The process model is simple. The CLI starts the service in the same process, or it exits after a command. There is no daemon, no supervisor, and no inter-process API between CLI and server.
- The build uses the standard toolchain. Node is required only at build time, for the SPA and the generated API client. It is not a runtime dependency.
- Cross-compilation targets `windows/amd64`, `darwin/arm64`, `darwin/amd64`, and `linux/amd64`. CI builds all of them from the start.
- Formatting uses `gofmt`, and tests use standard `go test`. No build tool is needed beyond the Go toolchain and npm for the SPA.

### What is not adopted

- No shared-package split between a CLI module and a backend module. There is one module and one service.
- No plugin architecture, no dynamic loading, and no embedded scripting runtime.
- No cgo requirement. If a dependency needs cgo, it needs a written decision first. Such a dependency would break the simple cross-compile setup.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Go, one module, one binary (chosen) | Fast startup; trivial cross-compilation; static binary; strong standard library for HTTP and files | Less expressive than Rust for some parsing; GC pauses (irrelevant at this scale) |
| Rust | Maximum control and performance | Slower iteration for a solo builder; packaging is more work; ecosystem for this domain is smaller |
| Node/Electron | Reuses the SPA stack; fast UI work | Large runtime; per-OS packaging pain; a second runtime for the same product |
| Python | Fast to prototype | Runtime and dependency management for end users; weaker single-binary story |
| Separate Go backend and CLI | Independent deployment | No independent deployment exists; it recreates the complexity this design removes |

## Consequences

### Positive

- A clean machine needs one downloaded file, not a runtime installation.
- CI can build every release artifact from one command.
- The CLI and the service share the domain code directly. There is no serialization boundary between them.
- The build can be reproduced with the standard toolchain.

### Negative

- The SPA build is still a Node step in CI and in the developer workflow.
- Go's error handling is verbose. The code must stay small to stay readable.
- The pure-Go rule excludes some libraries.

### Neutral

- The binary embeds the SPA, so a release is tied to a frontend build. The release pipeline makes that order explicit.
- Windows path handling is a main test concern from the start.

## Relations

- [Single-Project, Local-First Workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md) — why one service is enough.
- [CLI Offers the Local Service](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) — the command surface built on this.
- [One OpenAPI Contract with a Generated TypeScript Client](one-openapi-contract-with-a-generated-typescript-client_9881906d-7432-40f8-9bc3-ecbd3bac5a2f.md) — the boundary between Go and the SPA.
- [Temporary Web UI Sessions and Windows Desktop Launch](temporary-web-ui-sessions-and-windows-desktop-launch_8a81ae74-fa0d-459b-a5cb-c000db91cf21.md) — the Windows companion binary and its constraints.
