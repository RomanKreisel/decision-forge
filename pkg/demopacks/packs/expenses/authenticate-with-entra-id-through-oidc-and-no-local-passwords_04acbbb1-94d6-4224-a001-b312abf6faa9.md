---
id: 04acbbb1-94d6-4224-a001-b312abf6faa9
status: accepted
supersededBy: ""
date: 2025-05-10
decision-makers:
  - name: Cliff Allister McLane
    email: cliff.mclane@schnelle-raumverbände.example
    stance: agree
  - name: Benjamin Sisko
    email: benjamin.sisko@united-federation-of-plants.example
    stance: agree
---

# Authenticate with Entra ID through OIDC and no local passwords

<!-- DEMO CONTENT (expenses): fictional project seeded by dfcli init --demo. Do not treat this as a real decision. -->

## Context

Every employee already has an `Entra ID` account, and the security team requires device compliance checks before access to financial data.

## Decision

Use the [authorization code flow with PKCE](https://learn.microsoft.com/entra/identity-platform/v2-oauth2-auth-code-flow) from the Android app and validate access tokens in the backend against `Entra ID`. **Store no passwords and no refresh tokens in the app**; the system browser owns the session.

## Alternatives Considered

| Alternative | Pros | Cons |
| --- | --- | --- |
| Local accounts with passwords | No identity provider dependency | Password policy, reset flow, and a second identity store |

## Consequences

### Positive

- MFA and device compliance are inherited
- Offboarding is handled by the identity provider

### Negative

- A tenant outage blocks expense capture
- Token lifetimes constrain long offline periods

## Relations

- [Distribute through Managed Google Play](distribute-through-managed-google-play_7069e726-e4f0-4dc8-b241-b8d2829a70f7.md) – Managed distribution is what makes device compliance enforceable.
- [Build the Android app with Kotlin and Jetpack Compose](build-the-android-app-with-kotlin-and-jetpack-compose_bbeed1f8-1221-4159-90d3-01e9445af474.md) – Defines the client stack.
