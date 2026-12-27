---
id: 77ccfdea-e6c1-4cdb-8c12-472765000aca
status: superseded
supersededBy: openapi-client-codegen-with-hey-api-openapi-ts_ad74362d-6375-436b-bd26-5dd3daee0560.md
date: 2026-06-14
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Technology
  - Operations
  - Quality
---

# API Versioning – Code-First OpenAPI with Multi-Spec Publishing and Client Generation

> **Erratum (2026-08-02):** This ADR is superseded by [OpenAPI Client Codegen with @hey-api/openapi-ts](openapi-client-codegen-with-hey-api-openapi-ts_ad74362d-6375-436b-bd26-5dd3daee0560.md), which fixes the codegen tool to `@hey-api/openapi-ts`. It replaces the "openapi-typescript-codegen or equivalent" row below, which is unmaintained and incompatible with OpenAPI 3.1. The SPOT principle, the multi-spec layout, and the served-URL contract still apply; the new ADR reaffirms them.

## Context

The DecisionForge API uses date-based, per-endpoint versioning ([ADR: Date-Based, Per-Endpoint API Versioning](api-versioning-date-based-per-endpoint_69a24e2c-0d73-49c1-b3de-90c6efd38148.md)). The Go backend uses the Huma framework. Huma generates an OpenAPI spec directly from Go handler code (code-first). This stops the implementation and the documentation from drifting apart. It also gives a machine-readable contract for clients and tools.

The generated OpenAPI spec is the contract for generating typed client code for the Angular frontend and other consumers.

## Decision

Go code (Huma handlers and types) is the **Single Point of Truth (SPOT)** for the API contract. The OpenAPI spec is generated from that code. Client code is generated from the published OpenAPI spec.

### Multi-Spec Document Structure

We use two OpenAPI documents stored at `dist/`:

1. **`latest.json` (active spec)** – Contains all **current** endpoint versions. It is generated from the latest set of Go handler registrations. This is the default spec for new clients.

2. **`legacy.json` (legacy spec)** – Contains only **superseded** endpoint versions. An endpoint version moves here after a newer version replaces it. Each path carries a `sunset` extension field with the planned removal date. This spec is read-only and is served for legacy compatibility.

The backend publishes both specs at well-known URLs:

- `GET /api/openapi/latest.json` – active spec
- `GET /api/openapi/legacy.json` – legacy spec

### Code Generation Pipeline

- Huma generates the OpenAPI spec in memory from Go handler registrations at startup. The spec is marshaled to JSON and served at the well-known URLs.
- The generated spec is the contract for TypeScript (Angular) client code generation (via tools like `openapi-typescript-codegen` or equivalent).
- Angular client code generation runs as part of the build pipeline. Generated files are checked into version control.
- Any API change starts with the Go handler and types. Huma produces the spec automatically. The Angular client is regenerated from the updated spec.

### Validation

CI/CD validates that:

- the Huma spec generation completes without errors (`go build`)
- every current endpoint version appears in `latest.json`
- a superseded endpoint version appears in `legacy.json` but not in `latest.json`
- no endpoint appears in both specs
- generated client SDKs produce valid TypeScript typings

## Alternatives Considered

| Alternative                                                     | Pros                                                | Cons                                                                        |
| --------------------------------------------------------------- | --------------------------------------------------- | --------------------------------------------------------------------------- |
| Hand-written Go server, separate OpenAPI spec (previous model)  | No codegen setup cost                               | Constant drift; manual sync; no typed clients                               |
| Single monolithic `openapi.json` with all versions              | One file; simple discovery                          | Becomes large and noisy; consumers must filter it themselves                |
| One `openapi.json` per date-version                             | Clean separation per date                           | Consumers must know which date they need; no single source of truth         |
| gRPC / protobuf as contract-first alternative                   | Strongly typed; polyglot codegen                    | Too much for a REST-first API; adds an HTTP/2 requirement; ecosystem complexity |

## Consequences

### Positive

- **No contract drift** — Go code is the SPOT; the spec always reflects the implementation accurately
- **Typed client SDKs** — Angular and other consumers get strongly typed clients generated from the published spec
- **No extra codegen step for the server** — Huma handles routing and types directly from Go code
- Consumers get a clean default spec with only current endpoints
- Legacy consumers can still find their superseded versions in a dedicated spec

### Negative

- Client code generation adds a build-time dependency and initial setup cost for Angular
- Generated client files in version control add commit noise
- Huma's serialization sets the spec content implicitly — review must catch unexpected output changes

### Neutral

- The Huma OpenAPI spec version string uses the tag name passed to `huma.DefaultConfig`, consistent with the per-endpoint versioning scheme
- The spec is served dynamically (JSON marshaled on startup) instead of being read from static files

## Relations

- [Date-Based, Per-Endpoint API Versioning](api-versioning-date-based-per-endpoint_69a24e2c-0d73-49c1-b3de-90c6efd38148.md) – this ADR builds on the per-endpoint versioning decision
