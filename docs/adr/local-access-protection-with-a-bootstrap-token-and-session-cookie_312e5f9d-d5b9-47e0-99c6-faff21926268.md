---
id: 312e5f9d-d5b9-47e0-99c6-faff21926268
status: accepted
supersededBy: ""
date: 2026-10-29
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: This record replaces the legacy authentication strategy and the OIDC/BFF record. v1 has no user directory and no login. The threat is a local process or a browser tab, not an anonymous internet user.
labels:
  - Security
  - Technology
  - Product
---

# Local Access Protection with a Bootstrap Token and Session Cookie

## Context

The service binds to loopback, but "localhost" is not a security boundary. Any local process can connect. A malicious web page can also try to send requests to a predictable local port. The real requirement is this: only browser sessions that the operator explicitly invites while running `dfcli web` may use the local API. The operator must also be able to observe and control the local web UI lifecycle from the CLI.

## Decision

The local service uses a **one-time bootstrap token delivered in the URL fragment** and exchanged for an **authenticated session cookie**.

### Startup and bootstrap

1. `dfcli web` generates a cryptographically secure bootstrap token (at least 256 bits of entropy) at startup and keeps it only in memory.
2. It prints and may open `http://127.0.0.1:<port>/#bootstrap=<token>`. The fragment is not sent to the server by the browser.
3. The SPA reads the fragment, calls `POST /api/auth/bootstrap` with the token, and clears the fragment from the address bar with `history.replaceState`.
4. The backend validates the token, atomically invalidates it on first successful use, creates an authenticated session, and sets a session cookie.
5. A successful bootstrap automatically generates a fresh bootstrap token and the CLI prints a new invitation link together with the active session count.

```mermaid
sequenceDiagram
    participant Operator
    participant CLI
    participant Browser
    participant API

    Operator->>CLI: Start web server
    CLI->>CLI: Generate one-time bootstrap token
    CLI-->>Operator: Print invitation link with bootstrap token
    CLI->>Browser: Optionally open invitation link
    Browser->>Browser: Read token from fragment and clear fragment
    Browser->>API: POST bootstrap request with token
    API->>API: Validate and invalidate token
    API->>API: Create authenticated session
    API-->>Browser: Set session cookie
    API->>CLI: Generate fresh invitation token
    CLI-->>Operator: Print new link and active session count
    Browser->>API: Send session cookie with later API requests
```

### Session cookie

- Later API access uses cookie-based authentication.
- The session cookie is `HttpOnly` and `SameSite=Strict`.
- The cookie gets `Secure` only when a caller explicitly enables secure cookies (a future HTTPS path). The loopback HTTP service in v1 never sets it, because the browser would then refuse to send the cookie over plain HTTP.
- After bootstrap, the SPA does not need access to the session secret.

### Sessions and SSE

- Multiple browser tabs/windows may be connected concurrently.
- The server tracks active sessions in memory and reports the active session count in the CLI.
- A lifecycle SSE endpoint provides real-time events, including `{"type":"session-count","count":N}` and `{"type":"shutdown"}`.

### CLI controls

- The CLI remains active while the web server runs.
- `ENTER` generates and prints a new bootstrap invitation link.
- `Q` is the only shutdown control: it notifies SSE clients, allows in-flight requests to complete, shuts the HTTP server down gracefully, and exits.
- Bootstrap tokens are single-use, never reused, and invalidated when the process exits.

### Enforcement

- The listener binds to loopback (`127.0.0.1`), never `0.0.0.0`.
- Protected API routes require an authenticated session.
- The server validates the `Host` header against an allowlist of loopback authorities and rejects state-changing requests whose `Origin` does not match an allowed origin (or which are flagged `Sec-Fetch-Site: cross-site`).
- Browser security headers (`X-Content-Type-Options`, `Referrer-Policy`, `X-Frame-Options`, `Content-Security-Policy` with `frame-ancestors 'none'`, and `Cache-Control: no-store` on `/api` responses) are set on every response.
- Bootstrap attempts are rate-limited per remote address.
- Bootstrap/session secrets are never written to disk. The bootstrap token is displayed once in the CLI invitation URL and is not written to application logs or error messages. CI or shared-terminal captures of stdout will contain a valid invitation URL, so operators should create a fresh link (`ENTER`) if a transcript may have been exposed.

### Cookie scope

- The session cookie uses `Path=/api`. Loopback cookies are shared across ports on the same host. So `HttpOnly` is not a cross-port boundary. Users must not run untrusted local services while an authenticated `dfcli web` session is open.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Bootstrap token exchanged for session cookie (chosen) | Automatic browser auth after exchange; supports multiple sessions and SSE; no token left in SPA storage after bootstrap | Needs cookie/CSRF care and session tracking |
| Fragment key exchanged for bearer token | Simple header-based auth | Token handling in SPA storage; less suitable for the requested cookie/session lifecycle |
| No authentication on loopback | Simplest | Any local process or page can access the API |
| Static API key | Predictable for scripts | Long-lived secret; does not fit the invitation lifecycle well |

## Consequences

### Positive

- Only explicitly invited browser sessions can obtain access.
- Bootstrap tokens are short-lived, single-use, and memory-only.
- Operators can invite additional sessions and observe active session count from the CLI.
- The SPA can react to server shutdown through lifecycle SSE.

### Negative

- The server must maintain in-memory session and token state.
- Session lifecycle behavior requires coordination between CLI, API, and SPA.

### Neutral

- This is local access protection for a loopback-only tool, not user identity management.

## Relations

- [Single-Project, Local-First Workspace](single-project-local-first-workspace_115e5844-3282-4851-b646-b0697c0786c2.md) — the loopback-only deployment.
- [CLI Offers the Local Service](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) — where invitation links and lifecycle controls live.
- [SSE for AI Streaming](sse-for-ai-streaming_ce31ca8f-d881-439c-8c27-8a7565469af4.md) — separate streaming concern; lifecycle SSE coexists with it.
