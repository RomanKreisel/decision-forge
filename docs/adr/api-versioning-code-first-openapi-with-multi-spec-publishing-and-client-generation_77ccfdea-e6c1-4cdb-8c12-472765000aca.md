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

> **Erratum (2026-08-02):** This ADR is superseded by [OpenAPI Client Codegen with @hey-api/openapi-ts](openapi-client-codegen-with-hey-api-openapi-ts_ad74362d-6375-436b-bd26-5dd3daee0560.md), which pins the codegen tool to `@hey-api/openapi-ts` (replacing the "openapi-typescript-codegen or equivalent" row below, which is unmaintained and OpenAPI 3.1-incompatible). The SPOT principle, the multi-spec layout, and the served-URL contract remain in force and are reaffirmed by the new ADR.

## Context

The DecisionForge API uses date-based, per-endpoint versioning ([ADR: Date-Based, Per-Endpoint API Versioning](api-versioning-date-based-per-endpoint_69a24e2c-0d73-49c1-b3de-90c6efd38148.md)). The Go backend uses the Huma framework, which generates an OpenAPI specification directly from Go handler code (code-first). This eliminates drift between implementation and documentation, and provides a machine-readable contract that can be consumed by clients and tooling.

The generated OpenAPI spec serves as the contract for generating typed client code for the Angular frontend and any other consumers.

## Decision

Go code (Huma handlers and types) is the **Single Point of Truth (SPOT)** for the API contract. The OpenAPI spec is generated from it. Client code is generated from the published OpenAPI spec.

### Multi-Spec Document Structure

We use a **multi-spec** approach with two OpenAPI documents stored at `dist/`:

1. **`latest.json` (active spec)** – Contains all **current** endpoint versions. Generated from the latest set of Go handler registrations. This is the default spec for new clients.

2. **`legacy.json` (legacy spec)** – Contains only **superseded** endpoint versions. An endpoint version moves here once it has been superseded by a newer version. Each path is annotated with a `sunset` extension field indicating the planned removal date. This spec is read-only and served for legacy compatibility.

The backend publishes both specs at well-known URLs:

- `GET /api/openapi/latest.json` – active spec
- `GET /api/openapi/legacy.json` – legacy spec

### Code Generation Pipeline

- Huma generates the OpenAPI spec in-memory from Go handler registrations at startup. The spec is marshaled to JSON and served at the well-known URLs.
- The generated spec is the contract for TypeScript (Angular) client code generation (via tools like `openapi-typescript-codegen` or equivalent).
- Code generation for the Angular client runs as part of the build pipeline. Generated files are checked into version control.
- Any API change starts with implementing the Go handler and types. Huma produces the spec automatically. The Angular client is regenerated from the updated spec.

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
| Single monolithic `openapi.json` with all versions              | One file; simple discovery                          | Becomes large and noisy; consumers must filter actively                     |
| One `openapi.json` per date-version                             | Clean separation per date                           | Consumers must know which date they need; no single source of truth         |
| gRPC / protobuf as contract-first alternative                   | Strongly typed; polyglot codegen                    | Overkill for REST-first API; adds HTTP/2 requirement; ecosystem complexity |

## Consequences

### Positive

- **No contract drift** — Go code is the SPOT; the spec is always an accurate reflection of the implementation
- **Typed client SDKs** — Angular and other consumers get strongly typed clients generated from the published spec
- **No extra codegen step for server** — Huma handles routing and types directly from Go code
- Consumers get a clean default spec with only current endpoints
- Legacy consumers can still find their superseded versions in a dedicated spec

### Negative

- Client code generation adds build-time dependency and initial setup cost for Angular
- Generated client files in version control increase commit noise
- Spec content is determined implicitly by Huma's serialization — unexpected output changes must be caught in review

### Neutral

- Huma's OpenAPI spec version string uses the tag name passed to `huma.DefaultConfig`, consistent with the per-endpoint versioning scheme
- Spec is served dynamically (JSON marshaled on startup) rather than read from static files

## Relations

- [Date-Based, Per-Endpoint API Versioning](api-versioning-date-based-per-endpoint_69a24e2c-0d73-49c1-b3de-90c6efd38148.md) – this ADR builds on the per-endpoint versioning decision
