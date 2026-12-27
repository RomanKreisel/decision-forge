---
id: 69a24e2c-0d73-49c1-b3de-90c6efd38148
status: superseded
supersededBy: one-openapi-contract-with-a-generated-typescript-client_9881906d-7432-40f8-9bc3-ecbd3bac5a2f.md
date: 2026-05-17
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Technology
---

# API Versioning – Date-Based, Per-Endpoint

## Context

The DecisionForge RESTful API will change over time. Backwards-incompatible changes to single endpoints are sometimes unavoidable. Common approaches like `/api/v1/` force a global version bump. Every endpoint — even unchanged ones — needs a new version. This adds migration work for all clients. It also makes it hard to use old and new versions of different endpoints at the same time.

Abstract version numbers (`v1`, `v2`, …) also do not show how recent a version is or when it was released.

## Decision

We introduce **date-based, per-endpoint versioning**.

1. **Path scheme**: Each API endpoint carries its version in the URL path. The version is a date in `YYYYMMDD` format:
   - Example: `POST /api/20260517/adrs`
   - Example: `GET /api/20260517/adrs/{id}`

2. **Per-endpoint scope**: Every endpoint has its own version. When a change is backwards-incompatible, only that endpoint gets a new version (with the date of the change). Other endpoints stay unchanged.

3. **Coexistence**: An endpoint may exist in several versions at the same time. The backend serves requests to different versions of an endpoint correctly.

4. **Documentation and lifecycle**: The API specification documents each endpoint's version. Sunset dates can be added when needed to help clients plan migrations.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Global URL prefix (`/api/v1/`, `/api/v2/`) | Easy to understand and implement | Forces a major version bump across all endpoints; high client migration cost; poor granularity |
| Header-based versioning (`Accept: application/vnd.decisionforge.v1+json`) | Clean separation; URL stays clean | Harder to debug and document; not all HTTP clients handle custom Accept headers the same way; invisible in logs and metrics |
| Query parameter (`?version=20260517`) | Easy to retrofit | Easy to miss; not RESTful; caching and proxies have trouble with query parameters |
| Semver in path (`/api/v1.2.3/`) | Fine-grained | Too complex for API versioning; API version ≠ software version |

## Consequences

### Positive

- Changes to one endpoint do **not** affect other endpoints
- Clients can migrate endpoints independently
- The date makes the age of a version easy to see
- No forced global major-release cycle

### Negative

- The backend routing is more complex (it must serve several versions of an endpoint in parallel)
- The API documentation must list the version of each endpoint
- Clients must track versions per endpoint — there is no global "switch"

### Neutral

- The standard URL structure (`/api/…`) stays
- Developers put the date in the path when they add a new version of an endpoint

## Relations

- [API Authentication Strategy](api-authentication-strategy_e1dfae11-aeec-44ce-94cf-18f732866c45.md) – the BFF pattern is not affected by per-endpoint versioning
