---
id: ad74362d-6375-436b-bd26-5dd3daee0560
status: superseded
supersededBy: one-openapi-contract-with-a-generated-typescript-client_9881906d-7432-40f8-9bc3-ecbd3bac5a2f.md
date: 2026-08-02
decision-makers:
  - name: Roman Kreisel
    email: mail@romankreisel.de
    stance: agree
notes: ""
labels:
  - Technology
  - Operations
  - UX
---

# OpenAPI Client Codegen with @hey-api/openapi-ts

## Context

The DecisionForge API is versioned date-based, per endpoint ([ADR: Date-Based, Per-Endpoint API Versioning](api-versioning-date-based-per-endpoint_69a24e2c-0d73-49c1-b3de-90c6efd38148.md)). Go types are the **Single Point of Truth (SPOT)** for the API contract: Huma generates the OpenAPI documents in-memory from Go handler registrations, and `pkg/api` serves them at the well-known URLs `GET /api/openapi/latest.json` and `GET /api/openapi/legacy.json`. The typed Angular client is regenerated from the published spec as part of the build; the generated files are **gitignored** and never committed. (This deviates from the predecessor ADR, which committed the generated files; regenerating on build keeps them from being a review target.)

This supersedes the tooling decision row of [ADR: API Versioning – Code-First OpenAPI with Multi-Spec Publishing and Client Generation](api-versioning-code-first-openapi-with-multi-spec-publishing-and-client-generation_77ccfdea-e6c1-4cdb-8c12-472765000aca.md), which named `openapi-typescript-codegen or equivalent` as the code generator. That tool is unmaintained, supports only OpenAPI 3.0, and struggles with the 3.1 Downgrade JSON that `pkg/api` produces. The SPOT principle, the multi-spec layout, and the served-URL contract from the predecessor ADR stay in force and are reaffirmed by this ADR.

The codegen step was the missing part of the pipeline: `apps/web-ui` consumed the API through a hand-written `AdrService` (raw `fetch`) and hand-written model interfaces. The Go types in `pkg/api/adr_types.go` are the contract for the generated TypeScript client, including the requirement that plain Go `string` fields surface as non-nullable `string` (no `string | null` for fields not tagged `nullable: true`). This matters for `ADRBody.SupersededBy`, which must remain a non-nullable `string` in the generated client.

## Decision

`@hey-api/openapi-ts` is the Angular typed-client code generator, pinned to an exact version (`0.99.0`) in `apps/web-ui/package.json` devDependencies.

- The `openapi-ts` CLI reads `apps/web-ui/openapi-ts.config.ts`, which consumes `../../dist/latest.json` and `../../dist/legacy.json` and emits the typed client (types, SDK operations, and the fetch client runtime) into `apps/web-ui/src/app/core/api/generated/`. The npm script is `npm run openapi:gen`; it is invoked automatically by the web-ui `prebuild`, `pretest`, and `prelint` hooks.
- The specs on disk are written by a `//go:generate` directive in `pkg/api` (`go run specgen.go -out ../../dist`), re-using `api.NewRouter` with a noop handler. The root `npm run build` makes the pipeline order explicit: `build:specgen` (Go types → specs) runs first, then `build:web-ui` (whose `prebuild` runs `openapi:gen` → client → `ng build`), then `build:cli`. This ordering is required because the CLI embeds the built web UI (`apps/cli/web-ui` → `//go:embed dist/browser`), so the frontend must build before the CLI. The root `npm run check` likewise runs `build:specgen` first so lint and test can regenerate the client.
- `dist/*.json` and the generated TypeScript under `apps/web-ui/src/app/core/api/generated/` are both gitignored; the client is regenerated on every web-ui build/lint/test, and the generated files carry a header comment recording the `@hey-api/openapi-ts` version and the regeneration command.
- Since `@hey-api/openapi-ts` v0.73.0 the fetch client runtime is bundled inside the generator and emitted in-tree; the standalone `@hey-api/client-fetch` npm package is deprecated and is **not** a dependency. The generated runtime is self-contained (no runtime imports beyond the platform `fetch`).
- The `AdrService` stays as a Signals-friendly wrapper around the generated client; the hand-written models are replaced by a thin re-export of the generated types.

## Alternatives Considered

| Alternative                                             | Pros                                                         | Cons                                                                                                 |
| ------------------------------------------------------- | ------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------- |
| `openapi-typescript` + `openapi-fetch`                  | Lightweight; close to bare `fetch`                           | Two packages; smaller surface than hey-api's plugin ecosystem; no client SDK amenities                |
| `openapi-typescript-codegen` (predecessor)              | Previously named in the superseded ADR                       | Unmaintained; OpenAPI 3.0 only; struggles with the 3.1 Downgrade output                              |
| Hand-written models + `AdrService` (previous approach)  | No codegen dependency                                        | Constant drift with the Go SPOT; `supersededBy: string \| null` mismatch; manual type maintenance      |

## Consequences

### Positive

- Go types remain the SPOT; the generated TypeScript is always in sync with the API contract.
- `supersededBy` is a non-nullable `string` in the generated client, satisfying the TS contract required by the `supersededBy-as-adr-uuid` migration.
- Single maintained tool with a plugin ecosystem and OpenAPI 3.1 support.
- The multi-spec invariants are enforced by Go tests (`pkg/api`), keeping the existing "CI runs via Go tests" convention. The predecessor's rules "every current endpoint version appears in `latest.json`" and "a superseded endpoint version appears in `legacy.json`" are guaranteed by construction — Huma generates each spec from its `registerLatest`/`registerLegacy` registrations, so neither can omit a registered operation — and are therefore not asserted via hardcoded endpoint lists; the tests guard the disjointness of the legacy and latest specs and the on-disk/in-memory spec equality.

### Negative

- Generated output is larger than a types-only solution (the fetch client runtime is emitted in-tree).
- `apps/web-ui` disables `exactOptionalPropertyTypes` in `tsconfig.json`: the generated client runtime does not compile under it, so that strictness flag was relaxed to accommodate the generated code (all other strict flags stay on).
- The codegen config is pinned to a specific `@hey-api/openapi-ts` version; upgrades require re-confirming the config and regenerating.
- The generated client is gitignored, so a fresh clone must regenerate it before the app compiles; the web-ui npm scripts invoke `go generate` (via `openapi:gen`), coupling the frontend build/lint/test to the Go toolchain.

### Neutral

- `npm run openapi:gen` runs automatically from the web-ui `prebuild`, `pretest`, and `prelint` hooks, so the client is always regenerated before build, lint, or test; the on-disk spec freshness is maintained by the same step.
- The spec JSON in `dist/` is gitignored and rebuilt on every build; the on-disk-vs-in-memory equivalence is guarded by a Go test.

## Relations

- [API Versioning – Code-First OpenAPI with Multi-Spec Publishing and Client Generation](api-versioning-code-first-openapi-with-multi-spec-publishing-and-client-generation_77ccfdea-e6c1-4cdb-8c12-472765000aca.md) – **superseded by** this ADR for the codegen-tooling row; its SPOT principle, multi-spec layout, and served-URL contract are reaffirmed here and stay in force.
- [Date-Based, Per-Endpoint API Versioning](api-versioning-date-based-per-endpoint_69a24e2c-0d73-49c1-b3de-90c6efd38148.md) – unchanged; the generated client picks the dated paths from the spec.
- [CLI Scope and Local Server Pattern](cli-offers-the-local-service_1ca8b748-a82e-4a23-8366-1e787956989d.md) – unchanged; the CLI's local server serves the specs consumed by the codegen.
