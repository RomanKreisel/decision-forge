---
id: e1dfae11-aeec-44ce-94cf-18f732866c45
status: superseded
supersededBy: local-access-protection-with-a-bootstrap-token-and-session-cookie_312e5f9d-d5b9-47e0-99c6-faff21926268.md
date: 2026-05-17
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: |
  The CLI token format (opaque vs. JWT) and token storage mechanism are not yet decided.

  TODO (2026-07-30): validate a CLI -> local-server auth pattern. When the CLI launches the browser for `df web`, pass a one-time access token for the local backend via a URL segment; the Web UI uses this token for subsequent requests to the local API. Rationale: keeps CLI auth trivial (no separate login flow) while hardening the localhost server beyond blanket localhost trust, so that other local processes / bound ports are not implicitly trusted. The Standalone no-auth baseline remains the fallback; if this pattern is adopted it would gate access instead. Open details: token lifetime/rotation, refresh vs. re-mint on server restart, and whether the token is per-server-invocation or per-CLI-run.
labels:
  - Technology
  - Security
  - Operations
---

# API Authentication Strategy

## Context

The application serves multiple client types in **Cloud** and **Synced** modes, each with different authentication requirements:

- **Angular web UI** — interactive, runs in a browser, benefits from HTTP-only session cookies via the BFF flow
- **CLI** — automated usage including CI/CD pipelines, offline operation after login; requires a programmatic authentication mechanism
- **External API consumers** (future) — potential third-party integrations

In **Standalone** mode, the CLI spawns a local web server serving both the Web UI and a REST API on localhost only, with no authentication required. All requests originate from the local machine and are not externally accessible.

Each client needs a secure, idiomatic auth mechanism without duplicating authentication logic across the codebase.

## Decision

Implement **dual authentication** in the Go backend via a unified middleware:

1. **Session Cookie** (web clients): The BFF endpoints (`/auth/*`) handle OIDC authorization code flow with PKCE and issue HTTP-only, SameSite=strict session cookies. The API middleware validates the cookie directly — no separate proxy.

2. **API Token** (CLI): The CLI authenticates via `df auth login` (OIDC Device Authorization Grant or local callback server) and receives an API token. The token is sent as `Authorization: Bearer <token>` on each request. The same middleware validates the token against the user store.

The middleware checks both strategies on every protected route. A request is authorized if either method yields a valid session.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| API tokens for all clients | Single auth path; simple middleware | Tokens exposed in browser; XSS risk; no HTTP-only cookie protection |
| Session cookies for all clients | Single auth path; simple middleware | CLI cannot use cookies natively in CI/CD; no programmatic auth |
| Separate auth microservice | Independent scaling; clear boundary | Overkill for solo/small-team project; extra deployment complexity |

## Consequences

### Positive

- Web clients benefit from cookie security (no token exposure in JS)
- CLI works in unattended and CI/CD environments
- Single middleware keeps auth logic in one place
- New client types can be added by implementing a third strategy in the same middleware

### Negative

- Two auth paths must be maintained and tested
- API token revocation and rotation must be implemented
- Token storage in the CLI must be secure (local encrypted storage or OS keychain)

### Neutral

- The middleware pattern is straightforward in Go (`http.Handler` wrapping)
- API token format (opaque vs. JWT) to be decided separately
- Rate-limiting and audit logging apply to both auth methods equally
- In Standalone mode, the spawned local web server bypasses authentication entirely — the dual-auth strategy applies to Cloud and Synced modes only

## Relations

- [openid-connect-authentication-with-bff-pattern](openid-connect-authentication-with-bff-pattern_af5489ce-918b-43cd-ad23-869b2e9bb7d3.md) – OIDC flow and BFF endpoints for session cookies
- [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md) – Auth middleware may live in the shared Go packages