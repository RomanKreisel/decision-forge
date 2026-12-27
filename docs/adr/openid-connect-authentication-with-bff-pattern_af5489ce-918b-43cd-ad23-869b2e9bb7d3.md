---
id: af5489ce-918b-43cd-ad23-869b2e9bb7d3
status: superseded
supersededBy: local-access-protection-with-a-bootstrap-token-and-session-cookie_312e5f9d-d5b9-47e0-99c6-faff21926268.md
date: 2026-05-16
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Security
  - Technology
  - UX
---

# OpenID Connect Authentication with BFF Pattern

## Context

The application needs authentication and authorization for organizational use in **Cloud** and **Synced** modes. Enterprise adoption requires SSO. The frontend (Angular) must talk to the backend securely without exposing tokens to client-side JavaScript. This prevents XSS-based token theft.

In **Standalone** mode, the CLI starts a local web server. It serves the Web UI and a local REST API on localhost only. No authentication is required, because all requests come from the local machine and are not reachable from outside.

The BFF runs as auth endpoints inside the main Go backend service. No separate proxy or API Gateway is needed.

## Decision

Use **OpenID Connect (OIDC)** for SSO with a **Backend-for-Frontend (BFF)** pattern. The BFF uses HTTP-only cookies to manage sessions.

The BFF is an OIDC client. It handles the authorization code flow with PKCE and stores session tokens in HTTP-only, SameSite=strict cookies. The Angular frontend never sees tokens; it authenticates through the cookie automatically. This pattern is well documented for cloud-native and serverless deployments.

The same Go binary serves the BFF endpoints (`/auth/*`) and the REST API. A shared middleware checks the session cookie on all protected routes. No request forwarding or proxy layer is needed.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| OIDC with SPA implicit/PKCE flow directly from Angular | Simpler architecture; no BFF needed | Tokens exposed in browser; XSS risk; harder to refresh tokens securely |
| API Gateway-managed auth (Cognito, Azure AD proxy) | Managed service; little code | Vendor lock-in; less control over session handling; harder to test locally |
| Basic JWT in localStorage/cookie | Simplest to implement | No SSO; no MFA; does not fit enterprises; token theft risk |

## Consequences

### Positive

- Tokens never reach the browser, so XSS cannot steal them
- OIDC is a standard; any compatible IdP works (Azure AD, Okta, Keycloak, Auth0)
- HTTP-only cookies work naturally with same-origin API calls
- The BFF handles refresh tokens internally

### Negative

- Auth endpoints are coupled to the backend service, so auth cannot scale on its own
- Session invalidation needs BFF state (distributed Redis or similar), unless the BFF validates opaque tokens

### Neutral

- The BFF auth logic is written in Go as part of the main backend binary
- Local development needs a local IdP (e.g. Keycloak in Docker) or a mock OIDC provider
- In Standalone mode, the spawned local web server skips authentication entirely. The BFF/OIDC pattern applies only to Cloud and Synced modes.

## Relations

- [serverless-first-backend-architecture](serverless-first-backend-architecture_d315dae6-64f2-4bc2-8792-3c59de480764.md) – Serverless backend the BFF runs alongside
- [api-authentication-strategy](api-authentication-strategy_e1dfae11-aeec-44ce-94cf-18f732866c45.md) – Dual auth middleware for web (cookie) and CLI (API token)
