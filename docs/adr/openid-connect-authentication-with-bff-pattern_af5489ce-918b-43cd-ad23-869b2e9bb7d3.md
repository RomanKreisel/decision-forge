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

The application requires authentication and authorization for organizational use in **Cloud** and **Synced** modes. SSO is mandatory for enterprise adoption. The frontend (Angular) must communicate with the backend securely without exposing tokens to client-side JavaScript, preventing XSS-based token theft.

In **Standalone** mode, the CLI spawns a local web server that serves the Web UI and a local REST API on localhost only, with no authentication required — all requests originate from the local machine and are not externally accessible.

The BFF is implemented as auth endpoints within the main Go backend service — no separate proxy or API Gateway is required.

## Decision

Implement **OpenID Connect (OIDC)** for SSO, with a **Backend-for-Frontend (BFF)** pattern using HTTP-only cookies for session management.

The BFF acts as an OIDC client, handles the authorization code flow with PKCE, and stores session tokens in HTTP-only, SameSite=strict cookies. The Angular frontend never sees tokens — it authenticates via the cookie automatically. This pattern is well-documented for both cloud-native and serverless deployments.

The BFF endpoints (`/auth/*`) are served by the same Go binary as the REST API. A shared middleware validates the session cookie on all protected routes — no request forwarding or proxy layer is needed.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| OIDC with SPA implicit/PKCE flow directly from Angular | Simpler architecture; no BFF needed | Tokens exposed in browser; XSS risk; harder to refresh tokens securely |
| API Gateway-managed auth (Cognito, Azure AD proxy) | Managed service; minimal code | Vendor lock-in; less control over session handling; harder to test locally |
| Basic JWT in localStorage/cookie | Simplest to implement | No SSO; no MFA; enterprise-incompatible; token theft risk |

## Consequences

### Positive

- Tokens never reach the browser — immune to XSS-based token theft
- OIDC is a standard; any compatible IdP works (Azure AD, Okta, Keycloak, Auth0)
- HTTP-only cookies work naturally with same-origin API calls
- Refresh token handling is encapsulated in the BFF

### Negative

- Auth endpoints are coupled to the backend service; scaling auth independently is not possible
- Session invalidation requires BFF state (distributed Redis or similar) unless using opaque tokens validated at the BFF

### Neutral

- The BFF auth logic is written in Go as part of the main backend binary
- Local development requires a local IdP (e.g. Keycloak in Docker) or a mock OIDC provider
- In Standalone mode, the spawned local web server bypasses authentication entirely — the BFF/OIDC pattern applies only to Cloud and Synced modes

## Relations

- [serverless-first-backend-architecture](serverless-first-backend-architecture_d315dae6-64f2-4bc2-8792-3c59de480764.md) – Serverless backend the BFF runs alongside
- [api-authentication-strategy](api-authentication-strategy_e1dfae11-aeec-44ce-94cf-18f732866c45.md) – Dual auth middleware for web (cookie) and CLI (API token)
