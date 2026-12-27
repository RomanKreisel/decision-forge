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
  The CLI token format (opaque vs. JWT) and the token storage mechanism are not yet decided.

  TODO (2026-07-30): validate a CLI -> local-server auth pattern. When the CLI launches the browser for `df web`, pass a one-time access token for the local backend in a URL segment. The Web UI uses this token for later requests to the local API. Reason: this keeps CLI auth simple (no separate login flow) and makes the localhost server safer than blanket localhost trust. Other local processes or bound ports are then not trusted by default. The Standalone no-auth baseline remains the fallback. If we adopt this pattern, it would gate access instead. Open details: token lifetime/rotation, refresh vs. re-mint on server restart, and whether the token is per-server-invocation or per-CLI-run.
labels:
  - Technology
  - Security
  - Operations
---

# API Authentication Strategy

## Context

The application serves several client types in **Cloud** and **Synced** modes. Each type has different login needs:

- **Angular web UI** — Interactive and runs in a browser. It works well with HTTP-only session cookies from the BFF flow.
- **CLI** — Runs automated jobs, including CI/CD pipelines. It also works offline after login. It needs a programmatic login method.
- **External API consumers** (future) — Possible third-party integrations.

In **Standalone** mode, the CLI starts a local web server. That server serves the Web UI and a REST API on localhost only. No login is required. All requests come from the local machine and are not reachable from outside.

Each client needs a secure, standard login method. We also want to avoid copying login logic across the codebase.

## Decision

Implement **two login methods** in the Go backend through one shared middleware:

1. **Session Cookie** (web clients): The BFF endpoints (`/auth/*`) handle the OIDC authorization code flow with PKCE. They issue HTTP-only, SameSite=strict session cookies. The API middleware checks the cookie directly — no separate proxy.

2. **API Token** (CLI): The CLI logs in with `df auth login` (OIDC Device Authorization Grant or a local callback server) and receives an API token. The token is sent as `Authorization: Bearer <token>` on each request. The same middleware checks the token against the user store.

The middleware checks both methods on every protected route. A request is authorized if either method gives a valid session.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| API tokens for all clients | Single auth path; simple middleware | Tokens exposed in browser; XSS risk; no HTTP-only cookie protection |
| Session cookies for all clients | Single auth path; simple middleware | CLI cannot use cookies natively in CI/CD; no programmatic auth |
| Separate auth microservice | Independent scaling; clear boundary | Too much for a solo/small-team project; extra deployment complexity |

## Consequences

### Positive

- Web clients get cookie security (tokens are not exposed to JS)
- The CLI works in unattended and CI/CD environments
- One middleware keeps login logic in one place
- New client types can be added by implementing a third method in the same middleware

### Negative

- Two login paths must be maintained and tested
- API token revocation and rotation must be implemented
- CLI token storage must be secure (local encrypted storage or OS keychain)

### Neutral

- The middleware pattern is straightforward in Go (`http.Handler` wrapping)
- The API token format (opaque vs. JWT) will be decided separately
- Rate limiting and audit logging apply to both login methods equally
- In Standalone mode, the local web server started by the CLI skips login entirely — the two login methods apply only to Cloud and Synced modes

## Relations

- [openid-connect-authentication-with-bff-pattern](openid-connect-authentication-with-bff-pattern_af5489ce-918b-43cd-ad23-869b2e9bb7d3.md) – OIDC flow and BFF endpoints for session cookies
- [Go for the CLI and Local Service](go-for-the-cli-and-local-service_1b44c84e-f70e-4d73-8d91-bbc97dca6e9b.md) – Auth middleware may live in the shared Go packages