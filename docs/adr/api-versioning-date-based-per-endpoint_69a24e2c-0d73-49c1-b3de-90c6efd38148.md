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

The DecisionForge RESTful API will evolve over time. Backwards-incompatible changes to individual endpoints are sometimes unavoidable. Classic approaches like `/api/v1/` force a global version bump, where every endpoint — even unchanged ones — needs a new version. This creates unnecessary migration overhead for all clients and makes it hard to use old and new versions of different endpoints in parallel.

Abstract version numbers (`v1`, `v2`, …) also give no direct indication of how recent a version is or when it was released.

## Decision

We introduce **date-based, per-endpoint versioning**.

1. **Path scheme**: Each API endpoint carries its version in the URL path, encoded as a date in `YYYYMMDD` format:
   - Example: `POST /api/20260517/adrs`
   - Example: `GET /api/20260517/adrs/{id}`

2. **Per-endpoint scope**: Every endpoint has its own version. When an endpoint is changed in a backwards-incompatible way, only that endpoint receives a new version (with the date of the change). Other endpoints remain unchanged.

3. **Coexistence**: An endpoint may exist in multiple versions simultaneously. The backend serves requests to different versions of an endpoint correctly.

4. **Documentation and lifecycle**: The version of each endpoint is documented in the API specification. Sunset dates can be added when needed to help clients plan migrations.

## Alternatives Considered

| Alternative | Pros | Cons |
|-------------|------|------|
| Global URL prefix (`/api/v1/`, `/api/v2/`) | Simple to understand; simple to implement | Forces a major version bump across all endpoints; high client migration cost; poor granularity |
| Header-based versioning (`Accept: application/vnd.decisionforge.v1+json`) | Clean separation of concerns; URL stays clean | Harder to debug and document; not all HTTP clients handle custom Accept headers equally; invisible in logs and metrics |
| Query parameter (`?version=20260517`) | Easy to retrofit | Easily overlooked; not RESTful; caching and proxies struggle with query parameters |
| Semver in path (`/api/v1.2.3/`) | Fine-grained | Overly complex for API versioning; API version ≠ software version |

## Consequences

### Positive

- Changes to one endpoint do **not** affect other endpoints
- Clients can migrate endpoints independently
- The date makes the recency of a version immediately visible
- No forced global major-release cycle

### Negative

- Higher backend routing complexity (multiple versions of an endpoint must be served in parallel)
- API documentation must specify the version per endpoint
- Clients must track versions per endpoint — no global "switch" possible

### Neutral

- Standard URL structure (`/api/…`) is preserved
- Developers encode the date in the path when introducing a new version of an endpoint

## Relations

- [API Authentication Strategy](api-authentication-strategy_e1dfae11-aeec-44ce-94cf-18f732866c45.md) – the BFF pattern is not affected by per-endpoint versioning
